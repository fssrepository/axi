"""Fit an exact prefix rule, freeze an AIM decision, then test on unseen inputs."""

import argparse
from contextlib import ExitStack, nullcontext
import hashlib
import json
from pathlib import Path
import platform
import statistics
import subprocess
import sys
import tempfile
import time

from native import build, thread_options
from reuse import capture, install

REVISION = "2fc06364715b967f1860aea9cf38778875588b17"
TEMPLATE = ("Read the following request carefully. Answer it in a single sentence using English. "
            "Explain your choice briefly and include any relevant units. If information is missing, "
            "say what else you need.\nQuestion:")
DISCOVERY = (TEMPLATE + " How long is a day?", TEMPLATE + " Name two colors.",
             "Return the first three primes.")
CALIBRATION = (TEMPLATE + " What is a comet?", TEMPLATE + " Add 3 and 5.",
               "Complete this line of Python: for i in range(")
HELD_OUT = (TEMPLATE + " Convert two hours to minutes.", TEMPLATE + " Translate piros.",
            TEMPLATE + " What does len([]) return?", TEMPLATE + " Why do we sleep?",
            TEMPLATE.replace("briefly", "clearly") + " Why do we sleep?",
            "Írd le egy szóval, milyen színű a hó.")


def common_prefix(rows):
    # Learn one repeated token sequence. No held-out tokens enter discovery.
    best = []
    for i, left in enumerate(rows):
        for right in rows[i + 1:]:
            n = 0
            while n < min(len(left), len(right)) and left[n] == right[n]:
                n += 1
            if n > len(best):
                best = left[:n]
    if not best:
        raise ValueError("no repeated prefix")
    return best


def fingerprint(*values):
    return hashlib.sha256(json.dumps(values, sort_keys=True).encode()).hexdigest()


def describe(pilot, torch, version, guard, prefix):
    # Port 0 is the token sequence, port 1 the frozen checkpoint.
    nodes = []

    def op(name, *inputs):
        nodes.append({"op": name, "inputs": inputs})
        return len(nodes) + 1

    state = op("embedding", 0, 1)
    for layer in pilot.layers:
        residual = op(layer.block_type + ".residual", state, 1)
        x = op("post_attention_norm", residual, 1)
        gate = op("silu", op("gate_proj", x, 1))
        hidden = op("multiply", gate, op("up_proj", x, 1))
        state = op("residual_add", residual, op("down_proj", hidden, 1))
    op("lm_head", op("final_norm.last", state, 1), 1)
    target = f"qwen3.5/cpu-bf16/eager/torch-{torch.__version__}/transformers-{version}"
    original = fingerprint(REVISION, target, "no-cache-last-logits/v1")
    reuse = fingerprint(original, guard["graph_id"], guard["implementation"], prefix,
                        Path(__file__).with_name("reuse.py").read_text())
    return {
        "symbol": "qwen_prefill", "target": target,
        "graph": {"contract": "text.last_logits/v1", "element": "bf16",
                  "length": "1..96 tokens", "nodes": nodes},
        "boundary": {
            "reads": ["token_ids[1,n]", "Qwen3.5-0.8B@" + REVISION],
            "writes": ["last_logits[1,1,248320]"],
            "assumes": ["exclusive frozen session", "no KV cache", "no padding"],
            "runtime": ["token prefix", "exact BF16 inputs at each MLP"],
            "on_failure": "execute the original MLP",
        },
        "implementations": {"original": original, "reuse": reuse}, "fallback": "original",
    }


def save(directory, name, data):
    path = directory / name
    path.parent.mkdir(exist_ok=True)
    path.write_text(json.dumps(data, indent=2) + "\n")
    return path


def save_selection(directory, name, snapshot):
    return save(directory, f"evolve/{name}.selection.json", {
        "schema": "axi.evolve.selection/v1", "targets": {"x86-64": snapshot},
    })


def audit(torch, pilot, difference, guard, version, work, destination, cpus, replay=None, original=False, samples=1, case=None, readout=False):
    if (len(pilot.layers) != 24 or pilot.model.training or
            any(layer.mlp.__class__.__name__ != "Qwen3_5MLP" for layer in pilot.layers)):
        raise ValueError("expected 24 layers in evaluation mode")

    def tokens(prompt):
        return pilot.encode(prompt)["input_ids"]

    def forward(ids):
        mask = torch.ones_like(ids)
        logits = pilot.model(input_ids=ids, attention_mask=mask, use_cache=False,
                             logits_to_keep=1).logits
        if logits.shape != (1, 1, 248320) or logits.dtype != torch.bfloat16:
            raise RuntimeError("unexpected last-logit interface")
        return logits

    start = time.perf_counter_ns()
    prefix = common_prefix([tokens(p)[0].tolist() for p in DISCOVERY])
    key = torch.tensor([prefix], dtype=torch.long)
    discovery_ns = time.perf_counter_ns() - start
    region = describe(pilot, torch, version, guard, prefix)
    spec = save(destination, "prefill.region.json", region)

    def query(*args):
        return json.loads(subprocess.check_output([work / "axic", "-emit", "query", *args, spec]))

    fallback = query()
    width = len(prefix)
    cpu = next(line.split(":", 1)[1].strip() for line in Path("/proc/cpuinfo").read_text().splitlines()
               if line.startswith("model name"))
    affinity = ",".join(map(str, cpus))
    workers = torch.get_num_threads()
    scope = (f"{cpu}/{platform.release()}/{workers}threads/cpus-{affinity}/ns-per-input-token/"
             + fingerprint(CALIBRATION))

    if readout:
        from readout import measure
        ids = tokens(HELD_OUT[0])
        if not torch.equal(ids[:, :width], key):
            raise ValueError("the readout input must include the discovered prefix")
        report = measure(torch, pilot, difference, ids, key, forward, samples)
        original_id = region["implementations"]["original"]
        policy_id = fingerprint(original_id, guard["implementation"], ids[0].tolist(),
                                Path(__file__).with_name("readout.py").read_text())
        region["boundary"]["runtime"] = ["exact token sequence", "same frozen session", "only last logits requested"]
        region["boundary"]["on_failure"] = "run the complete model"
        region["implementations"] = {"original": original_id, "readout": policy_id,
                                     "split": fingerprint(original_id, "split", prefix)}
        save(destination, "prefill.region.json", region)
        fallback = query()
        # The reference unit is one complete request, including the guard.
        scope = scope.split("/ns-per-input-token/")[0]+"/ns-per-request/"+fingerprint(HELD_OUT[0])
        split = report["split_prefix"]
        candidates = [("original", report["original_ns"], 0, "finite logits", 1),
                      ("readout", report["median_ns"], 0, "bitwise logits", samples),
                      ("split", split["elapsed_ns"], split["mismatches"], "bitwise logits", 1)]
        trials = [{"recipe": name, "implementation": region["implementations"][name],
                   "checks_passed": errors == 0,
                   "validation": {"method": method, "checked": count*report["logits_checked_per_hit"],
                                  "mismatches": errors},
                   "measured": {"ns_per_element": ns}}
                  for name, ns, errors, method, count in candidates]
        snapshot = save_selection(destination, "readout", {
            "graph_id": fallback["graph_id"], "target": region["target"], "scope": scope,
            "baseline": original_id, "change": "Compare decoder reuse for one exact request",
            "trials": trials,
        })
        result = query("-snapshot", snapshot, "-scope", scope)
        plan = save(destination, "evolve/readout.usage.json", {
            "snapshot_id": result["snapshot_id"], "reference": "original",
            "elements_per_run": 1, "runs": 1000, "sessions": 1,
            "overheads": {"original": {"once_ns": 0, "per_session_ns": 0},
                          "readout": {"once_ns": 0, "per_session_ns": report["setup_ns"]}},
        })
        report["decision"] = query("-snapshot", snapshot, "-scope", scope, "-usage", plan)
        report["guard"] = guard["graph_id"]
        save(destination, "evolve/readout.result.json", report)
        print(json.dumps(report))
        return

    if replay:
        start = time.perf_counter_ns()
        selection = replay / "evolve/prefill.selection.json"
        result = replay / "evolve/prefill.result.json"
        if not selection.exists():  # Support archived single-target runs.
            selection, result = replay / "calibration.json", replay / "report.json"
        decision = query("-snapshot", selection, "-scope", scope)
        lookup_ns = time.perf_counter_ns() - start
        previous = json.loads(result.read_text())
        if (previous["decision"] != decision or not previous["exact"] or
                previous["guard"] != guard["graph_id"]):
            raise ValueError("the saved decision is stale or failed validation")
    else:
        lookup_ns = 0
        decision = fallback
    start = time.perf_counter_ns()
    bank = {}
    if not original and (not replay or decision["recipe"] == "reuse"):
        bank = capture(torch, pilot.layers, lambda: forward(key))
    setup_ns = discovery_ns + time.perf_counter_ns() - start
    stored = sum(t.numel() * t.element_size() for e in bank.values() for t in (e.source, e.update))

    def run(ids, enabled):
        # Count actual projection inputs, including any per-layer fallback.
        observed = [0] * len(pilot.layers)

        def count(i):
            def pre(module, args):
                observed[i] += args[0].size(1)
            return pre

        with ExitStack() as stack:
            for i, layer in enumerate(pilot.layers):
                stack.callback(layer.mlp.gate_proj.register_forward_pre_hook(count(i)).remove)
            start = time.perf_counter_ns()
            candidate = enabled and torch.equal(ids[:, :width], key)
            context = install(torch, pilot.layers, bank, difference) if candidate else nullcontext()
            with context:
                logits = forward(ids)
            elapsed = time.perf_counter_ns() - start
        return logits, elapsed, observed, candidate

    if case is not None:
        # One fixed input, one reference, then the selected path only.
        ids = tokens(HELD_OUT[case])
        ref, baseline, counts, _ = run(ids, False)
        durations = []
        for sample in range(samples):
            actual, elapsed, observed, _ = run(ids, decision["recipe"] == "reuse")
            if not torch.equal(ref.view(torch.int16), actual.view(torch.int16)):
                raise RuntimeError("replay differs from original logits")
            durations.append(elapsed)
            print(f"sample {sample+1}/{samples}: {elapsed/1e9:.3f}s", file=sys.stderr)
        result = {
            "recipe": decision["recipe"], "snapshot_id": decision["snapshot_id"],
            "case": case, "tokens": ids.size(1), "original_ns": baseline,
            "original_rows": sum(counts), "skipped_rows": sum(counts)-sum(observed),
            "setup_ns": setup_ns, "lookup_ns": lookup_ns, "sample_ns": durations,
            "median_ns": statistics.median(durations), "activation_bytes": stored,
            "exact": True,
        }
        save(destination, "run.json", result)
        print(json.dumps(result))
        return

    if replay or original:
        # One chosen pass per input. The digest lets an independent control
        # run check the entire sequence without retaining model outputs.
        durations = []
        first_digest = None
        for sample in range(samples):
            digest = hashlib.sha256()
            elapsed_ns = rows = skipped = passes = 0
            for prompt in HELD_OUT:
                ids = tokens(prompt)
                for _ in range(2):
                    logits, elapsed, observed, candidate = run(ids, decision["recipe"] == "reuse")
                    n = ids.size(1)
                    if any(c != n and (not candidate or c != n-width) for c in observed):
                        raise RuntimeError("unexpected projection work")
                    rows += n * len(observed)
                    skipped += n * len(observed) - sum(observed)
                    elapsed_ns += elapsed
                    passes += 1
                    digest.update(logits.view(torch.int16).contiguous().numpy().tobytes())
                    ids = torch.cat((ids, logits.argmax(-1)), dim=1)
            if first_digest is None:
                first_digest = digest.hexdigest()
            if digest.hexdigest() != first_digest:
                raise RuntimeError("model output changed between samples")
            if replay and digest.hexdigest() != previous["logits_sha256"]:
                raise RuntimeError("replay differs from original logits")
            durations.append(elapsed_ns)
            print(f"sample {sample+1}/{samples}: {elapsed_ns/1e9:.3f}s", file=sys.stderr)
        result = {
            "recipe": decision["recipe"], "snapshot_id": decision.get("snapshot_id"),
            "passes": passes, "original_rows": rows, "skipped_rows": skipped,
            "setup_ns": setup_ns, "lookup_ns": lookup_ns, "sample_ns": durations, "median_ns": statistics.median(durations),
            "activation_bytes": stored, "logits_sha256": digest.hexdigest(),
        }
        save(destination, "run.json", result)
        print(json.dumps(result))
        return

    reference = hashlib.sha256()

    def compare(ids, enabled, reverse):
        results = {}
        for role in (("chosen", "original") if reverse else ("original", "chosen")):
            results[role] = run(ids, role == "chosen" and enabled)
        ref, baseline, counts, _ = results["original"]
        actual, elapsed, observed, candidate = results["chosen"]
        n = ids.size(1)
        if any(c != n for c in counts) or any(c != n and (not candidate or c != n-width) for c in observed):
            raise RuntimeError("unexpected projection work")
        if not torch.isfinite(ref).all():
            raise RuntimeError("nonfinite reference")
        same = torch.equal(ref.view(torch.int16), actual.view(torch.int16))
        reference.update(ref.view(torch.int16).contiguous().numpy().tobytes())
        row = {"tokens": n, "original_ns": baseline, "chosen_ns": elapsed,
               "original_rows": sum(counts), "skipped_rows": sum(counts)-sum(observed),
               "prefix_hit": candidate, "exact": same}
        return row, ref.argmax(-1)

    # Measure both policies before selecting. No test cases enter the snapshot.
    warm = tokens(CALIBRATION[0])
    forward(warm)
    calibration = [compare(tokens(p), True, i % 2)[0] for i, p in enumerate(CALIBRATION)]
    trials = []
    compared = sum(row["prefix_hit"] for row in calibration)
    if not compared or not any(row["skipped_rows"] for row in calibration):
        raise RuntimeError("calibration never exercised the alternative")
    for recipe, field in (("original", "original_ns"), ("reuse", "chosen_ns")):
        checks = recipe == "original" or all(row["exact"] for row in calibration)
        trials.append({"recipe": recipe, "implementation": region["implementations"][recipe],
                       "checks_passed": checks,
                       "validation": {"method": "finite last logits" if recipe == "original" else "bitwise last logits",
                                      "checked": len(calibration),
                                      "mismatches": 0 if recipe == "original" else sum(not r["exact"] for r in calibration)},
                       "measured": {
                           "ns_per_element": sum(r[field] for r in calibration)/sum(r["tokens"] for r in calibration)}})
    snapshot = save_selection(destination, "prefill", {
        "graph_id": fallback["graph_id"], "target": region["target"], "scope": scope,
        "baseline": fallback["implementation"],
        "change": "Compare original and guarded MLP reuse on calibration inputs", "trials": trials,
    })
    start = time.perf_counter_ns()
    decision = query("-snapshot", snapshot, "-scope", scope)
    lookup_ns = time.perf_counter_ns() - start
    enabled = decision["recipe"] == "reuse"
    reference = hashlib.sha256()
    tests = []
    for i, prompt in enumerate(HELD_OUT):
        ids = tokens(prompt)
        for step in range(2):
            row, following = compare(ids, enabled, (i+step) % 2)
            tests.append({"case": i, "step": step, **row})
            if not row["exact"]:
                raise RuntimeError("held-out logits diverged, reject this policy")
            ids = torch.cat((ids, following), dim=1)

    if query() != fallback:
        raise RuntimeError("fallback changed after replay")
    # Same graph and tokenizer for the full record and focused dependency answer.
    sizes = {}
    for emit, args in (("aim", []), ("query", []), ("impact", ["-port", "188"])):
        payload = subprocess.check_output([work / "axic", "-emit", emit, "-snapshot", snapshot,
                                           "-scope", scope, *args, spec]).strip()
        sizes[emit] = {"bytes": len(payload),
                       "tokens": len(pilot.tokenizer.encode(payload.decode(), add_special_tokens=False))}
    report = {
        "lookup_ns": lookup_ns, "descriptor_sizes": sizes,
        "logits_sha256": reference.hexdigest(),
        "checkpoint": REVISION, "guard": guard["graph_id"], "decision": decision,
        "prefix_tokens": width, "setup_ns": setup_ns, "activation_bytes": stored,
        "calibration": calibration, "held_out": tests,
        "exact": all(r["exact"] for r in tests),
        "skipped_rows": sum(r["skipped_rows"] for r in tests),
        "original_rows": sum(r["original_rows"] for r in tests),
        "original_ns": sum(r["original_ns"] for r in tests),
        "chosen_ns": sum(r["chosen_ns"] for r in tests),
        "median_paired_ratio": statistics.median(r["chosen_ns"]/r["original_ns"] for r in tests),
    }
    save(destination, "evolve/prefill.result.json", report)
    print(json.dumps({k: v for k, v in report.items() if k not in ("calibration", "held_out")}))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pilot", type=Path)
    parser.add_argument("destination", type=Path, help="new directory for aggregate evidence")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--replay", type=Path, help="reuse a calibrated directory without paired runs")
    mode.add_argument("--readout", action="store_true", help="test exact reuse at the last projection")
    mode.add_argument("--original", action="store_true", help="run the unmodified control alone")
    parser.add_argument("--samples", type=int, default=1, help="repeat only the selected path in this session")
    parser.add_argument("--case", type=int, choices=range(len(HELD_OUT)), help="repeat only this one input")
    args = thread_options(parser)
    if args.case is not None and not args.replay:
        parser.error("--case requires --replay")
    if args.samples < 1 or (args.samples != 1 and not (args.replay or args.original or args.readout)):
        parser.error("repeated samples require --original, --readout or --replay")
    sys.path.insert(0, str(args.pilot.resolve()))
    from playground import MODEL_PATH, Playground
    import torch
    torch.set_num_threads(args.threads)
    import transformers

    if (MODEL_PATH / "REVISION").read_text().strip() != REVISION or torch.get_num_threads() != args.threads:
        raise ValueError("unsupported checkpoint or thread count")
    args.destination.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as work:
        fn, guard = build(Path(work), "guard.axi", "difference", "u32", "xor.bits")
        pilot = Playground()
        pilot.load()
        try:
            pilot.model.requires_grad_(False)
            with torch.inference_mode():
                audit(torch, pilot, fn, guard, transformers.__version__, Path(work), args.destination,
                      args.cpus, args.replay, args.original, args.samples, args.case, args.readout)
        finally:
            pilot.unload()


if __name__ == "__main__":
    main()
