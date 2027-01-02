"""Compare a learned gate with a finite specialization of its validated decisions."""

import argparse
import json
import os
from pathlib import Path
import platform
import statistics
import subprocess
import sys
import tempfile
import time

from evaluate import REVISION, fingerprint, save, save_selection
from learn import DOMAIN, TRAIN, greedy, native_sum, operands, run, timed, timed_cases, vocabulary
from native import thread_options


def direct(torch, ids, tokens, op, fn):
    """Return None to delegate the entire request to the original greedy step."""
    pair = operands(torch, ids, tokens)
    if pair is None or int(ids[0, 1]) != tokens[op]:
        return None
    return tokens[str(native_sum(fn, *pair))]


def step(torch, pilot, ids, tokens, op, fn):
    token = direct(torch, ids, tokens, op, fn)
    if token is None:
        return greedy(torch, pilot, ids, tokens)
    return token, True


def specialize(torch, pilot, report, fn, aim):
    # The validation harness required both the same token and exactly this
    # class of exits on every case. Only trust a fresh local experiment.
    if (report["checkpoint"] != REVISION or report["threads"] != torch.get_num_threads()
            or report["native_graph"] != aim["graph_id"]
            or report["native_implementation"] != aim["implementation"]
            or report["checked"] != len(DOMAIN) or report["train"] != len(TRAIN)
            or report["mismatches"] or report["operator"] not in ("+", "-")
            or report["exits"] != len(DOMAIN)//2 or report["held_out_exits"] != (len(DOMAIN)-len(TRAIN))//2):
        raise ValueError("incomplete or incompatible validation")
    tokens = vocabulary(pilot)
    op = report["operator"]
    ids = {key: pilot.encode("%d%s%d=" % key)["input_ids"] for key in DOMAIN}
    start = time.perf_counter_ns()
    for (a, symbol, b), data in ids.items():
        expected = tokens[str(a+b)] if symbol == op else None
        if direct(torch, data, tokens, op, fn) != expected:
            raise ValueError("specialization changed a validated decision")
    extra_ns = time.perf_counter_ns() - start
    batch = timed_cases(op)
    samples = []
    for key in batch:
        result, elapsed = timed(step, torch, pilot, ids[key], tokens, op, fn)
        if result != (tokens[str(key[0]+key[2])], True):
            raise RuntimeError("incorrect specialization")
        samples.append(elapsed)
    report["specialize_ns"] = extra_ns
    report["samples_ns"]["direct"] = samples
    report["median_ns"]["direct"] = statistics.median(samples)
    return tokens, batch


def publish(dest, axic, report, tokens, batch, target):
    base = fingerprint(REVISION, target, tokens, "last-argmax/no-cache/v1")
    gate = fingerprint(base, report["native_graph"], report["native_implementation"],
                       report["gate"], Path(__file__).with_name("learn.py").read_text())
    impl = {"original": base, "gate": gate,
            "direct": fingerprint(gate, report["operator"], Path(__file__).read_text())}
    spec = save(dest, "greedy.region.json", {
        "symbol": "greedy_step", "target": target,
        "graph": {"contract": "text.greedy.one/v1", "element": "token_id", "length": "1",
                  "nodes": [{"op": "embedding", "inputs": [0, 1]},
                            {"op": "decoder.0", "inputs": [2, 1]},
                            {"op": "decoder.1..23", "inputs": [3, 1]},
                            {"op": "last_norm_and_vocab", "inputs": [4, 1]},
                            {"op": "argmax", "inputs": [5]}]},
        "boundary": {"reads": ["token_ids[1,n]", "Qwen3.5-0.8B@" + REVISION],
                     "writes": ["one greedy token ID"],
                     "assumes": ["exclusive frozen session", "no cache, sampling, scores or other consumers"],
                     "runtime": ["CPU int64[1,4]", "[0-4][+-][1-5]=", "validated exit decision"],
                     "on_failure": "original greedy step"},
        "fallback": "original", "implementations": impl,
    })

    def query(*args):
        return json.loads(subprocess.check_output([axic, "-emit", "query", *args, spec]))

    cpu = next(l.split(":", 1)[1].strip() for l in Path("/proc/cpuinfo").read_text().splitlines()
               if l.startswith("model name"))
    scope = (f"{cpu}/{platform.release()}/{report['threads']}threads/"
             f"cpus-{','.join(map(str, sorted(os.sched_getaffinity(0))))}/"
             f"OMP_WAIT_POLICY={os.environ.get('OMP_WAIT_POLICY', 'default')}/"
             f"ns-per-accepted-greedy-step/{fingerprint(batch)}")
    snapshot = save_selection(dest, "gate", {
        "graph_id": query()["graph_id"], "target": target, "scope": scope, "baseline": base,
        "change": "Compare the first-block gate and its finite specialization on accepted inputs",
        "trials": [{"recipe": name, "implementation": impl[name], "checks_passed": True,
                    "validation": {"method": method, "checked": len(DOMAIN), "mismatches": 0},
                    "measured": {"ns_per_element": report["median_ns"][name]}}
                   for name, method in (("original", "reference argmax"), ("gate", "greedy token and layer calls"),
                                        ("direct", "validated gate decisions and arithmetic"))],
    })
    args = ("-scope", scope, "-snapshot", snapshot)
    once = report["fit_ns"] + report["validation_ns"]
    usage = save(dest, "evolve/gate.usage.json", {
        "snapshot_id": query(*args)["snapshot_id"], "reference": "original",
        "elements_per_run": 1, "runs": 1000, "sessions": 1,
        "overheads": {name: {"once_ns": cost, "per_session_ns": report["build_ns"] if name != "original" else 0}
                      for name, cost in (("original", 0), ("gate", once), ("direct", once+report["specialize_ns"]))},
    })
    report["decision"] = query(*args, "-usage", usage)
    save(dest, "evolve/gate.result.json", report)
    print(json.dumps(report["decision"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pilot", type=Path)
    parser.add_argument("destination", type=Path, help="new output directory")
    args = thread_options(parser)
    sys.path.insert(0, str(args.pilot.resolve()))
    from playground import Playground, MODEL_PATH
    import torch
    import transformers
    torch.set_num_threads(args.threads)
    if (MODEL_PATH / "REVISION").read_text().strip() != REVISION:
        raise ValueError("unexpected checkpoint")
    dest = args.destination
    dest.mkdir(parents=True, exist_ok=False)
    target = f"qwen3.5/cpu-bf16/eager/torch-{torch.__version__}/transformers-{transformers.__version__}"
    with tempfile.TemporaryDirectory() as work:
        pilot = Playground()
        pilot.load()
        try:
            pilot.model.requires_grad_(False)
            if pilot.model.training or len(pilot.layers) != 24:
                raise ValueError("expected frozen Qwen3.5-0.8B in evaluation mode")
            with torch.inference_mode():
                report, fn, aim = run(torch, pilot, Path(work))
                tokens, batch = specialize(torch, pilot, report, fn, aim)
                publish(dest, Path(work) / "axic", report, tokens, batch, target)
        finally:
            pilot.unload()


if __name__ == "__main__":
    main()
