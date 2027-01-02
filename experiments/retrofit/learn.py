"""Learn an early exit for one greedy step in an exclusive frozen Qwen session."""

import ctypes
from dataclasses import asdict, dataclass
import statistics
import time
from contextlib import ExitStack

from evaluate import REVISION
from native import build

# The split precedes discovery. The gate never sees an operator ID or an answer.
DOMAIN = [(a, op, b) for a in range(5) for b in range(1, 6) for op in "+-"]
TRAIN = [(a, op, b) for a, op, b in DOMAIN if a in (0, 2, 4) and b in (1, 3, 5)]


@dataclass(frozen=True)
class Gate:
    channel: int
    direction: int
    threshold: float

    def accepts(self, row):
        value = self.direction * float(row[self.channel])
        return self.threshold < value < float("inf")


def fit(torch, features, labels):
    """Choose one channel with the largest separating margin in the training set."""
    x = torch.stack(features).float()
    mask = torch.tensor(labels, dtype=torch.bool)
    if not mask.any() or mask.all() or not torch.isfinite(x).all():
        raise ValueError("need finite examples from both classes")
    candidates = []
    for sign in (1, -1):
        above = (sign * x[mask]).amin(0)
        below = (sign * x[~mask]).amax(0)
        gap, index = (above - below).max(0)
        candidates.append((float(gap), Gate(int(index), sign, float((above[index]+below[index])/2))))
    gap, gate = max(candidates, key=lambda pair: pair[0])
    if gap <= 0 or [gate.accepts(row) for row in features] != labels:
        raise ValueError("no exact separating threshold")
    return gate


def adder(work):
    return build(work, "../../benchmarks/add_u32/axi/add_u32.axi", "axi_add", "u32", "add.wrap")


def native_sum(fn, a, b):
    left, right, result = ctypes.c_uint32(a), ctypes.c_uint32(b), ctypes.c_uint32()
    if fn(ctypes.byref(left), 1, ctypes.byref(right), 1, ctypes.byref(result), 1):
        raise RuntimeError("native addition failed")
    return result.value


def discover(torch, fn, examples, tokens):
    scores = {op: dict.fromkeys(("left", "right", "xor.bits", "add.wrap"), 0) for op in "+-"}
    features = []
    for (a, op, b), (row, predicted) in examples.items():
        total = native_sum(fn, a, b)
        if total != a+b:
            raise RuntimeError("native arithmetic mismatch")
        for key, value in {"left": a, "right": b, "xor.bits": a ^ b, "add.wrap": total}.items():
            scores[op][key] += int(tokens[str(value)] == predicted)
        features.append(row)
    winners = [(op, key) for op, group in scores.items() for key, hits in group.items()
               if hits == sum(k[1] == op for k in examples) > 0]
    if len(winners) != 1 or winners[0][1] != "add.wrap":
        raise ValueError("no unique supported winner")
    op = winners[0][0]
    labels = [k[1] == op for k in examples]
    return fit(torch, features, labels), scores, op


def operands(torch, ids, tokens):
    if (ids.shape != (1, 4) or ids.dtype != torch.long or ids.device.type != "cpu"
            or not torch.is_inference_mode_enabled()):
        return None
    left, operator, right, end = ids[0].tolist()
    if end != tokens["="] or operator not in (tokens["+"], tokens["-"]):
        return None
    a = left - tokens["0"]
    b = right - tokens["0"]
    if 0 <= a <= 4 and 1 <= b <= 5:
        return a, b
    return None


class Exit(Exception):
    """Unwind this one cache-free forward before the second block."""


def greedy(torch, pilot, ids, tokens, rule=None, capture=None):
    """Exactly one greedy token ID. No cache, scores or other outputs are exposed."""
    pair = operands(torch, ids, tokens) if rule else None

    def after_first(module, args, hidden):
        row = hidden[0, 1]
        if capture is not None:
            capture.append(row.clone())
        if pair is not None:
            gate, fn = rule
            if (hidden.shape == (1, 4, 1024) and hidden.dtype == torch.bfloat16
                    and hidden.device.type == "cpu" and gate.accepts(row)):
                raise Exit(tokens[str(native_sum(fn, *pair))])

    handle = None
    if pair is not None or capture is not None:
        handle = pilot.layers[0].register_forward_hook(after_first)
    try:
        logits = pilot.model(input_ids=ids, use_cache=False, logits_to_keep=1).logits
        return int(logits[0, -1].argmax()), False
    except Exit as result:
        return result.args[0], True
    finally:
        if handle is not None:
            handle.remove()


def vocabulary(pilot):
    tokens = {}
    for symbol in "0123456789+-=":
        [tokens[symbol]] = pilot.encode(symbol)["input_ids"][0].tolist()
    if (len(set(tokens.values())) != len(tokens)
            or any(tokens[str(i)] != tokens["0"] + i for i in range(10))):
        raise ValueError("unexpected vocabulary")
    return tokens


def timed(call, *args):
    start = time.perf_counter_ns()
    result = call(*args)
    return result, time.perf_counter_ns() - start


def timed_cases(op):
    return [key for key in DOMAIN if key not in TRAIN and key[1] == op][:10]


def run(torch, pilot, work):
    tokens = vocabulary(pilot)
    ids = {key: pilot.encode("%d%s%d=" % key)["input_ids"] for key in DOMAIN}
    for key, data in ids.items():
        if data.tolist() != [[tokens[c] for c in "%d%s%d=" % key]]:
            raise ValueError("tokenization outside contract")
    greedy(torch, pilot, pilot.encode("Warm up")["input_ids"], tokens)
    start = time.perf_counter_ns()
    fn, aim = adder(work)
    build_ns = time.perf_counter_ns() - start
    truth, examples = {}, {}
    start = time.perf_counter_ns()
    for key in TRAIN:
        rows = []
        truth[key], _ = greedy(torch, pilot, ids[key], tokens, capture=rows)
        examples[key] = (rows[0], truth[key])
    gate, scores, op = discover(torch, fn, examples, tokens)
    rule = (gate, fn)
    fit_ns = time.perf_counter_ns() - start
    print("Frozen", gate, scores, flush=True)
    del examples, rows
    # Eager shadow validation. Exhaustively check the frozen exit domain before timing.
    start = time.perf_counter_ns()
    calls = [0] * len(pilot.layers)

    def counter(i):
        def count(module, args):
            calls[i] += 1
        return count

    def check(data, expected, should_exit):
        calls[:] = [0] * len(calls)
        actual, applied = greedy(torch, pilot, data, tokens, rule)
        if (actual != expected or applied != should_exit or
                calls != [1] + [int(not applied)] * (len(calls)-1)):
            raise RuntimeError(f"reject gate: expected {expected}/{should_exit}, got {actual}/{applied}, {calls}")
        return applied

    with ExitStack() as stack:
        for i, layer in enumerate(pilot.layers):
            stack.callback(layer.register_forward_pre_hook(counter(i)).remove)
        exits = held_out = 0
        for i, (key, data) in enumerate(ids.items()):
            if key not in truth:
                truth[key], _ = greedy(torch, pilot, data, tokens)
            a, symbol, b = key
            if native_sum(fn, a, b) != a+b:
                raise RuntimeError("arithmetic mismatch")
            if check(data, truth[key], symbol == op):
                exits += 1
                held_out += int(key not in TRAIN)
            if (i+1) % 10 == 0:
                print(f"Validated {i+1} of {len(ids)}", flush=True)
        controls = ("5+1=", "1*2=", "Water freezes at")
        for text in controls:
            data = pilot.encode(text)["input_ids"]
            expected, _ = greedy(torch, pilot, data, tokens)
            check(data, expected, False)
    validation_ns = time.perf_counter_ns() - start

    # Ten distinct, unseen during fitting, paired by input with alternating order.
    batch = timed_cases(op)
    samples = {"original": [], "gate": []}
    for i, key in enumerate(batch):
        order = list(samples) if i % 2 == 0 else list(reversed(samples))
        for name in order:
            result, elapsed = timed(greedy, torch, pilot, ids[key], tokens, rule if name == "gate" else None)
            if result != (truth[key], name == "gate"):
                raise RuntimeError("timed route changed")
            samples[name].append(elapsed)
    report = {
        "checkpoint": REVISION, "threads": torch.get_num_threads(),
        "native_graph": aim["graph_id"], "native_implementation": aim["implementation"],
        "gate": asdict(gate), "discovery": scores, "operator": op,
        "train": len(TRAIN), "checked": len(ids), "exits": exits, "held_out_exits": held_out,
        "fallback_controls": len(controls), "skipped_layers_per_exit": len(calls)-1,
        "mismatches": 0, "build_ns": build_ns, "fit_ns": fit_ns, "validation_ns": validation_ns,
        "samples_ns": samples, "median_ns": {k: statistics.median(v) for k, v in samples.items()},
    }
    return report, fn, aim
