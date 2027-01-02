"""Coordinate local samples, portable evidence and the compact compiler snapshot."""
import csv
import hashlib
import json
import os
import platform
from pathlib import Path
import subprocess
import sys
import time

import evolve_info


def digest(*parts):
    h = hashlib.sha256()
    for part in parts:
        data = part if isinstance(part, bytes) else str(part).encode()
        h.update(len(data).to_bytes(8, "little"))
        h.update(data)
    return h.hexdigest()


def write(path, value):
    pending = path.with_suffix(".tmp")
    pending.write_text(json.dumps(value, allow_nan=False, indent=2) + "\n")
    pending.replace(path)


def host():
    cpu = next((line for line in Path("/proc/cpuinfo").read_text().splitlines()
                if line.startswith("model name")), platform.machine())
    governor = Path("/sys/devices/system/cpu/cpu0/cpufreq/scaling_governor")
    return [cpu.split(":")[-1].strip(), platform.release(),
            governor.read_text().strip() if governor.exists() else "unknown",
            os.environ["CC"], os.environ["FLAGS"],
            subprocess.check_output([os.environ["CC"], "--version"], text=True).splitlines()[0]]


PROGRAM_SEARCH = Path("build/axi-evolve")
MEASUREMENT = Path(__file__).resolve().parents[2] / "compiler/cmd/axi-evolve/build.go"


def program_trials(build, known, source, spec):
    write(build / "known.json", dict(spec, history=known))
    subprocess.run([PROGRAM_SEARCH, "search", source, spec["entry"],
                    *sorted(Path("c").glob("*.c"))],
                   check=True)
    records = json.loads((build / "candidates.json").read_text())
    return list(records.values())


def map_trials(build, known, context, recipes):
    records = []
    for recipe in recipes:
        obj = build / f"{recipe}.o"
        info = json.loads(subprocess.check_output([build / "axic", "-emit", "query", obj]))
        if info["recipe"] != recipe or any(info[k] != context[k] for k in ("graph_id", "target")):
            raise ValueError("unexpected native object")
        records.append({"recipe": recipe, "implementation": info["implementation"]})
    pending = [r for r in records if r["implementation"] not in known]
    if pending:
        with (build / "measurements.csv").open("w") as stream:
            subprocess.run([build / "compare", "--bench", *[r["recipe"] for r in pending]],
                           stdout=stream, check=True)
        with (build / "measurements.csv").open() as stream:
            samples = [row for row in csv.DictReader(stream) if row["length"] == "1024"]
        for record in pending:
            row, = [s for s in samples if s["variant"] == record["recipe"]]
            record.update(checks_passed=True, measured={"ns_per_element": float(row["median_ns_per_element"])},
                          validation={"method": "C contract and timed batches against independent oracle",
                                      "checked": int(row["trial_count"]), "mismatches": 0})
    return records


def search(build, source, scope, recipes):
    axic = build / "axic"
    cpu = os.environ.get("AXI_CPU") if not recipes else None
    target = ["-cpu", cpu] if cpu else []
    query = [axic, *target, "-emit", "query", source]
    index = os.environ.get("AXI_LEARN")
    if not recipes and index and Path(index).is_file():
        info = json.loads(subprocess.check_output(query, env=dict(os.environ, AXI_KNOWLEDGE=index)))
    else:
        info = json.loads(subprocess.check_output(query))
    harness = sorted([*Path("c").glob("*.[ch]"), *Path("harness").glob("*.c"),
                      *Path(".").glob("*.c"), *Path("../common").glob("*.[ch]")])
    spec = {} if recipes else json.loads(Path("search.json").read_text())
    if spec:
        harness.extend([Path("search.json"), Path(__file__).with_name("program.mk")])
    if recipes:
        harness.extend(sorted(Path("../common/map").glob("*.*")))
    context = {"scope": scope, "target": info["target"], "graph_id": info["graph_id"],
               "host": host(), "protocol": digest(*(p.read_bytes() for p in harness),
                                                   Path("Makefile").read_bytes())}
    summary = {k: context[k] for k in ("scope", "target", "graph_id")}
    summary["change"] = f'Checked native candidates for {spec.get("elements", 1024)} elements'
    profile = os.environ.get("COST_PROFILE") if not recipes else None
    folder = Path(".evolve") / digest(json.dumps(context, sort_keys=True))
    folder.mkdir(parents=True, exist_ok=True)
    previous = sorted(folder.glob("*.json"))
    rounds = [json.loads(path.read_text()) for path in previous]
    known = {t["implementation"]: t for r in rounds for t in r["attempts"]}
    mode = os.environ.get("EVOLVE_SEARCH", "guided") if profile else "full"
    if mode not in ("guided", "full"):
        raise ValueError("EVOLVE_SEARCH must be guided or full")
    version = None
    if profile:
        # Changing the search order does not change how a forced recipe is built.
        version = digest(axic.read_bytes(), MEASUREMENT.read_bytes(),
                         subprocess.check_output(["as", "--version"]))
        spec["cost_dir"] = str(folder / "costs" / version)
    evidence = evolve_info.Evidence(source, context, version)
    foreign = evidence.load(known)
    # A different graph can suggest an isolated recipe, never local costs.
    if any(u["source_graph"] != info["graph_id"] for u in info.get("reused_operations", [])):
        foreign["leaders"][info["recipe"]] = True
    spec.update(mode=mode, snapshot=summary, foreign=foreign)
    trace = build / "search-trace.json"
    trace.unlink(missing_ok=True)
    generator = digest(mode, profile, spec.get("cost_dir"), axic.read_bytes(), recipes,
                       Path(__file__).read_bytes(), Path(evolve_info.__file__).read_bytes(), foreign,
                       b"" if recipes else PROGRAM_SEARCH.read_bytes())
    cached = (rounds and rounds[-1]["generator"] == generator
              and set(known) == {c["implementation"] for c in rounds[-1]["candidates"]})
    if cached:
        records = rounds[-1]["candidates"]
        if mode == "guided":
            write(trace, rounds[-1]["trace"])
    elif recipes:
        records = map_trials(build, known, context, recipes)
    else:
        records = program_trials(build, known, source, spec)

    attempts = [t for t in records if t["implementation"] not in known]
    known.update((t["implementation"], t) for t in attempts)
    candidates = [{k: t[k] for k in ("recipe", "implementation")} for t in records]
    fields = ("implementation", "checks_passed", "measured", "code_bytes", "validation", "control_ratios")
    trials = []
    for candidate in candidates:
        result = known[candidate["implementation"]]
        if result["checks_passed"]:
            trials.append(dict({k: result[k] for k in fields if k in result}, recipe=candidate["recipe"]))
    trials.sort(key=lambda t: (t["measured"]["ns_per_element"], t["recipe"]))
    print(f"{len(candidates)} candidates, {len(candidates)-len(attempts)} reused, "
          f"{len(attempts)} new, {len(candidates)-len(trials)} rejected", flush=True)
    steps = json.loads(trace.read_text()) if mode == "guided" else []
    if not cached:
        write(folder / f"{time.time_ns()}.json",
              dict(context=context, generator=generator, candidates=candidates, attempts=attempts,
                   trace=steps,
                   fastest=trials[0]["recipe"] if trials else None))
    if not trials:
        raise ValueError("no eligible implementations")
    write(build / "all.json", dict(summary, trials=trials))
    if profile:
        subprocess.run([PROGRAM_SEARCH, "rank", source, spec["cost_dir"]], check=True)
    else:
        finalists = [t for i, t in enumerate(trials) if i < 4 or t["recipe"] == "core-0"]
        write(build / "next.json", dict(summary, trials=finalists))
    snapshot = json.loads((build / "next.json").read_text())
    report = json.loads((build / "all.json").read_text())
    ranked = report["trials"]
    traces = [step for r in rounds for step in (r["trace"] or [])]
    snapshot["history"] = evidence.publish(known, ranked, snapshot, traces + steps)
    if report.get("finalist_order"):
        report["history"] = snapshot["history"]
        write(build / "all.json", report)
    write(build / "next.json", snapshot)
    print(f"History: {evidence.path} ({snapshot['history']['trials']} trials)", flush=True)


def history(recipe):
    for path in sorted(Path("axi/evolve").glob("*.result.json")):
        for workload in evolve_info.read_info(path)["workloads"]:
            for target, profiles in workload["targets"].items():
                for profile in profiles:
                    print(path, workload["scope"], target, profile["processor"], len(profile["trials"]), "trials")
                    for t in profile["trials"]:
                        if recipe and t["recipe"] == recipe:
                            print(" ", recipe, t["implementation"][:12], t.get("reason") or t["measured"])
    for path in sorted(Path(".evolve").glob("*/*.json"), key=lambda p: p.name):
        run = json.loads(path.read_text())
        context = run["context"]
        print(path.name[:-5], context["scope"], context["graph_id"][:12],
              "new", len(run["attempts"]), "fastest", run["fastest"])
        for t in run["attempts"]:
            if recipe and t["recipe"] != recipe:
                continue
            outcome = (f'{t["measured"]["ns_per_element"]:.6f} ns/element'
                       if t["checks_passed"] else t["reason"])
            print(" ", t["recipe"], t["implementation"][:12], outcome, ", ".join(t.get("rules") or []))


def save_selection(source, destination):
    # Publish only after replay succeeds, retaining the other target's decision.
    cpu = os.environ.get("AXI_CPU") or "x86-64"
    selection = {"schema": "axi.evolve.selection/v1", "targets": {}}
    if destination.exists():
        selection = json.loads(destination.read_text())
        if selection["schema"] != "axi.evolve.selection/v1":
            raise ValueError(f"unknown selection format in {destination}")
    selection["targets"][cpu] = json.loads(source.read_text())
    write(destination, selection)
    source.unlink()


def learn_selection(selection, source, qualified=False):
    index = os.environ.get("AXI_LEARN", "../../evolve/operations.json" if qualified else "")
    if not index or not Path("search.json").is_file() or not PROGRAM_SEARCH.is_file():
        return
    spec = json.loads(Path("search.json").read_text())
    if spec.get("profiles") and not qualified:
        return
    subprocess.run([PROGRAM_SEARCH, "learn", source, spec["entry"], selection, index], check=True)


if __name__ == "__main__":
    if sys.argv[1] == "select":
        destination = Path(sys.argv[3])
        save_selection(Path(sys.argv[2]), destination)
        learn_selection(destination, Path("axi") / destination.name.replace(".selection.json", ".axi"))
    elif sys.argv[1] == "history":
        history(sys.argv[2] if len(sys.argv) > 2 else "")
    else:
        search(Path(sys.argv[1]), sys.argv[2], sys.argv[3], sys.argv[4:])
