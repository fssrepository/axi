"""Check an independent replay before publishing a program speed result."""
import json
import math
import os
from pathlib import Path
import statistics
import subprocess
import sys


def compare(lines):
    samples = {"C": [], "Direct": [], "Selected": []}
    for line in lines:
        parts = line.split()
        if len(parts) != 2:
            continue
        name, value = parts
        if name == "Axi":  # longest-run harness
            name = "Selected"
        if name in ("MaskedC", "PackedC", "BatchedC", "StagedC", "StrideC", "DoublingC", "AVX2C", "TripleC", "FixedC",
                    "UnrolledC", "PairedC", "SplitC", "CountingC", "WindowC"):
            samples.setdefault(name, [])
        if name in samples:
            samples[name].append(float(value))
    for name, values in samples.items():
        if len(values) != 10 or not all(math.isfinite(x) and x > 0 for x in values):
            raise ValueError(f"expected ten positive timings for {name}")
        print(f"{name}: {statistics.median(values):.6f} ns/element "
              f"({min(values):.6f} to {max(values):.6f})")
    c = min(statistics.median(v) for key, v in samples.items() if key.endswith("C"))
    direct, selected = statistics.median(samples["Direct"]), statistics.median(samples["Selected"])
    print(f"Selected time vs fastest C {selected/c-1:+.1%}, vs direct {selected/direct-1:+.1%}")
    return selected < c and selected < direct


def compare_profiles(lines):
    groups = {}
    current = None
    for line in lines:
        if line.startswith("profile "):
            current = line.split()[1]
            if current in groups:
                raise ValueError(f"duplicate profile {current}")
            groups[current] = []
        elif current is not None:
            groups[current].append(line)
    if set(groups) != {"balanced", "sparse", "dense", "clustered", "mixed"}:
        raise ValueError("incomplete run profiles")
    passed = True
    for name, rows in groups.items():
        print(f"Profile {name}")
        passed &= compare(rows)
    return passed


def replay_finalist(snapshot, recipe, cpu):
    from evolve import write

    pending = Path("build/finalist.json")
    write(pending, snapshot)
    output = subprocess.check_output(["make", "-s", "replay", f"SNAPSHOT={pending}",
                                      f"AXI_CPU={cpu}"], text=True)
    if json.loads(output.splitlines()[-1])["recipe"] != recipe:
        raise ValueError(f"replay did not select {recipe}")
    for repeat in (1, 2):
        print(f"{recipe} replay {repeat}", flush=True)
        raw = subprocess.check_output(["build/replay", "--profiles"], text=True)
        Path(f"build/{cpu or 'x86-64'}-{recipe}-{repeat}.txt").write_text(raw)
        if not compare_profiles(raw.splitlines()):
            return False
    return True


def ranked_finalists(path, snapshot, reference):
    """Continue beyond the compact selection only for this exact search."""
    shortlist = [t for t in snapshot["trials"] if t != reference]
    yield from shortlist
    report = path.with_name("all.json")
    if not snapshot.get("history") or not report.is_file():
        return
    context = json.loads(report.read_text())
    order = context.pop("finalist_order", [])
    trials = {t["recipe"]: t for t in context.pop("trials")}
    if context != {k: v for k, v in snapshot.items() if k != "trials"}:
        return
    if trials.get(reference["recipe"]) != reference or len(set(order)) != len(order) or not trials.keys() >= set(order):
        return
    if [trials.get(name) for name in order[:len(shortlist)]] != shortlist:
        return
    for name in order[len(shortlist):]:
        yield trials[name]


def qualify_finalists(path):
    from evolve import learn_selection, save_selection, write

    cpu = os.environ.get("AXI_CPU", "")
    target = cpu or "x86-64"
    snapshot = json.loads(path.read_text())["targets"][target]
    trials = snapshot["trials"]
    reference, = [t for t in trials if t["recipe"] == snapshot["profile"]["reference"]]
    # The compact Evolve snapshot is already in cost order. Keep the
    # original untouched so every alternative stays available for replay.
    for rank, trial in enumerate(ranked_finalists(path, snapshot, reference), 1):
        if trial == reference or not trial.get("control_ratios"):
            continue
        if max(trial["control_ratios"].values()) >= 1:
            continue
        choice = dict(snapshot, trials=[trial, reference],
                      change=f"Finalist {rank} beat every C control on two five-profile replays")
        if replay_finalist(choice, trial["recipe"], cpu):
            pending = Path("build/qualified.json")
            write(pending, choice)
            result = Path("build/qualified.selection.json")
            save_selection(pending, result)
            learn_selection(result, Path("axi") / path.name.replace(".selection.json", ".axi"), qualified=True)
            print(f"Qualified {target} {trial['recipe']} at rank {rank}")
            return True
    return False


if __name__ == "__main__":
    if len(sys.argv) == 3 and sys.argv[1] == "--finalists":
        if not qualify_finalists(Path(sys.argv[2])):
            raise SystemExit("No finalist passed twice. No qualified selection was written.")
        raise SystemExit(0)
    profiles = sys.argv[1:] == ["--profiles"]
    raw = subprocess.check_output(["build/replay", "--profiles" if profiles else "--bench"], text=True)
    Path("build/profiles.txt" if profiles else "build/comparison.txt").write_text(raw)
    check = compare_profiles if profiles else compare
    if not check(raw.splitlines()):
        raise SystemExit("Speed target missed. Keep this result in local history.")
