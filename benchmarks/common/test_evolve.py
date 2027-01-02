"""Exercise history across searches without any clock-dependent assertions."""
import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

import evolve
from evolve_info import Evidence, fingerprint
import qualify


class Qualification(unittest.TestCase):
    def test_require_both_controls_and_complete_samples(self):
        def sample(c, direct, selected, masked=None, label="MaskedC"):
            with contextlib.redirect_stdout(io.StringIO()):
                rows = [f"C {c}", f"Direct {direct}", f"Axi {selected}"] * 10
                if masked is not None:
                    rows += [f"{label} {masked}"] * 10
                return qualify.compare(["Axi and C matched on 8,196 cases"] + rows)

        self.assertTrue(sample(2, 3, 1))
        for name in ("MaskedC", "PackedC", "BatchedC", "StagedC", "StrideC", "DoublingC", "AVX2C", "TripleC", "FixedC",
                     "UnrolledC", "PairedC", "SplitC", "CountingC", "WindowC"):
            self.assertFalse(sample(2, 3, 1, 0.9, name))
        self.assertFalse(sample(1, 3, 1))
        self.assertFalse(sample(3, 1, 2))
        with self.assertRaises(ValueError):
            sample(2, 3, "nan")
        with self.assertRaises(ValueError):
            qualify.compare(["C 2", "Direct 3", "Selected 1"])


    def test_require_every_run_profile(self):
        rows = []
        for name in ("balanced", "sparse", "dense", "clustered", "mixed"):
            rows += ["profile " + name] + ["C 3", "Direct 4", "Axi 1", "StrideC 2"] * 10
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertTrue(qualify.compare_profiles(rows))
            self.assertFalse(qualify.compare_profiles([r.replace("StrideC 2", "StrideC 1") for r in rows[:41]] + rows[41:]))
            for invalid in [rows[:-41], rows + rows[:41], rows[:-1]]:
                with self.assertRaises(ValueError):
                    qualify.compare_profiles(invalid)


    def test_continue_after_shortlist_only_for_same_ranked_search(self):
        ref = dict(recipe="core-0")
        rows = [dict(recipe=f"core-{i}-runs-1.3.8.32", control_ratios={"dense": 0.9})
                for i in range(1, 7)]
        context = dict(target="test", history={"profile_sha256": "same"}, scope="unit")
        snapshot = dict(context, trials=rows[:4] + [ref])
        report = dict(context, trials=[ref] + rows[::-1], finalist_order=[t["recipe"] for t in rows])
        with tempfile.TemporaryDirectory() as work:
            path = Path(work) / "runs.selection.json"

            def choices(**changes):
                path.with_name("all.json").write_text(json.dumps(dict(report, **changes)))
                return list(qualify.ranked_finalists(path, snapshot, ref))

            self.assertEqual(choices(), rows)
            for change in (dict(history={}), dict(target="other"), dict(scope="old"),
                           dict(finalist_order=report["finalist_order"][1:]), dict(trials=rows)):
                self.assertEqual(choices(**change), rows[:4])

    def test_try_next_finalist_and_keep_other_target(self):
        ref = dict(recipe="core-0")
        def candidate(i, ratio):
            return dict(recipe=f"core-{i}", control_ratios={"sparse": ratio})
        trials = [candidate(1, 1.01), candidate(2, 0.99), candidate(3, 0.96), ref]
        target = dict(profile={"reference": "core-0"}, trials=trials)
        old = Path.cwd()
        with tempfile.TemporaryDirectory() as work, patch.dict(os.environ, {"AXI_CPU": "avx2"}):
            try:
                os.chdir(work)
                Path("build").mkdir()
                path = Path("build/runs.selection.json")
                path.write_text(json.dumps({"targets": {"avx2": target}}))
                out = Path("build/qualified.selection.json")
                out.write_text(json.dumps({"schema": "axi.evolve.selection/v1", "targets": {"x86-64": target}}))
                with patch.object(qualify, "replay_finalist", side_effect=[False, True]) as replay:
                    with contextlib.redirect_stdout(io.StringIO()):
                        self.assertTrue(qualify.qualify_finalists(path))
                    self.assertEqual([call.args[1] for call in replay.call_args_list], ["core-2", "core-3"])
                qualified = json.loads(out.read_text())["targets"]
                self.assertEqual(qualified["avx2"]["trials"], [trials[2], ref])
                self.assertEqual(qualified["x86-64"], target)
                self.assertEqual(json.loads(path.read_text())["targets"]["avx2"], target)
                saved = out.read_bytes()
                with patch.object(qualify, "replay_finalist", return_value=False):
                    self.assertFalse(qualify.qualify_finalists(path))
                self.assertEqual(out.read_bytes(), saved)
            finally:
                os.chdir(old)


class PortableHistory(unittest.TestCase):
    def test_import_only_matching_evidence(self):
        with tempfile.TemporaryDirectory() as work:
            source = Path(work) / "scan.axi"
            context = dict(scope="unit", graph_id="source", target="native", host=["a"], protocol="oracle")
            store = Evidence(source, context, "compiler")
            winner = dict(recipe="core-47", implementation="a"*64, checks_passed=True,
                          control_ratios={"dense": 0.9, "sparse": 1.1},
                          measured=dict(ns_per_element=2, compile_ms=3, compile_peak_bytes=4, peak_bytes=5,
                                        ai_tokens=888, peak_context_tokens=777),
                          validation=dict(method="oracle", checked=10, mismatches=0))
            failed = dict(recipe="core-1", implementation="b"*64, checks_passed=False, reason="mismatch")
            known = {t["implementation"]: t for t in (winner, failed)}
            ref = store.publish(known, [winner], dict(trials=[winner]))
            raw = store.path.read_bytes()
            self.assertEqual(store.path.name, "scan.result.json")
            profile = json.loads(raw)["workloads"][0]["targets"]["native"][0]
            self.assertEqual(ref["profile_sha256"], fingerprint(profile))
            self.assertEqual(ref["trials"], 2)
            self.assertNotIn(b"tokens", raw)
            restored = {}
            self.assertFalse(store.load(restored)["leaders"])
            self.assertEqual(restored[failed["implementation"]], failed)
            self.assertEqual(restored[winner["implementation"]]["control_ratios"], winner["control_ratios"])
            self.assertEqual(restored[winner["implementation"]]["measured"]["compile_ms"], 3)
            for field in ("target", "graph_id", "scope", "protocol", "host"):
                restored = {}
                updated = Evidence(source, dict(context, **{field: "different"}), "compiler")
                foreign = updated.load(restored)
                self.assertEqual(list(foreign["leaders"]), ["core-47"] if field == "host" else [])
                self.assertEqual(set(foreign["explored"]), set(known) if field == "host" else set())
                self.assertFalse(restored)
            Evidence(source, context, "new compiler").load(restored)
            self.assertEqual(restored[winner["implementation"]]["measured"], {"ns_per_element": 2})
            other = Evidence(source, dict(context, target="avx2"), "compiler")
            other.publish(known, [winner], dict(trials=[winner]))
            self.assertEqual(store.publish(known, [winner], dict(trials=[winner])), ref)
            raw = store.path.read_bytes()
            self.assertEqual(set(json.loads(raw)["workloads"][0]["targets"]), {"native", "avx2"})
            for bad in (0, -1, float("inf")):
                winner["measured"]["ns_per_element"] = bad
                with self.assertRaises(ValueError):
                    store.publish(known, [winner], dict(trials=[winner]))
                self.assertEqual(store.path.read_bytes(), raw)


    def test_select_keeps_both_targets(self):
        with tempfile.TemporaryDirectory() as work:
            pending = Path(work) / "next.json"
            selected = Path(work) / "scan.selection.json"
            for cpu in ("", "avx2", ""):
                pending.write_text(json.dumps({"cpu": cpu}))
                with patch.dict(os.environ, {"AXI_CPU": cpu}):
                    evolve.save_selection(pending, selected)
            targets = json.loads(selected.read_text())["targets"]
            self.assertEqual(targets, {"x86-64": {"cpu": ""}, "avx2": {"cpu": "avx2"}})


class History(unittest.TestCase):
    @patch.dict(os.environ, {"COST_PROFILE": ""})
    def test_only_new_implementations_are_timed_in_matching_scope(self):
        with tempfile.TemporaryDirectory() as work:
            saved = Path.cwd()
            try:
                os.chdir(work)
                self.run_searches()
            finally:
                os.chdir(saved)

    def run_searches(self):
        build = Path("build")
        build.mkdir()
        (build / "axic").write_bytes(b"first compiler")
        (build / "axi-evolve").write_bytes(b"search")
        Path("Makefile").touch()
        Path("search.json").write_text('{"elements": 64}')
        machine = ["one"]
        descriptor = {"graph_id": "original", "target": "native"}
        candidates = {"a": 2, "b": 4, "failed": None}
        attempted = []

        def trials(directory, known, source, spec):
            self.assertEqual(spec["elements"], 64)
            records = []
            for name, cost in candidates.items():
                identity = hashlib.sha256(name.encode()).hexdigest()
                record = {"recipe": name, "implementation": identity}
                if identity not in known:
                    attempted.append(name)
                    record["checks_passed"] = cost is not None
                    if cost is not None:
                        record["measured"] = {"ns_per_element": cost}
                        record["validation"] = {"method": "test", "checked": 1, "mismatches": 0}
                    else:
                        record["reason"] = "output mismatch"
                records.append(record)
            return records

        def run(scope="warm"):
            attempted.clear()
            with patch.object(evolve, "host", return_value=machine), \
                 patch.object(evolve.subprocess, "check_output", return_value=json.dumps(descriptor)), \
                 patch.object(evolve, "program_trials", side_effect=trials), \
                 contextlib.redirect_stdout(io.StringIO()):
                evolve.search(build, "source", scope, [])
            return [t["recipe"] for t in json.loads((build / "next.json").read_text())["trials"]]

        self.assertEqual(run(), ["a", "b"])
        self.assertEqual(attempted, ["a", "b", "failed"])
        self.assertEqual(run(), ["a", "b"])
        self.assertEqual(attempted, [])
        candidates["c"] = 1
        (build / "axic").write_bytes(b"second compiler")
        self.assertEqual(run(), ["c", "a", "b"])
        self.assertEqual(attempted, ["c"])
        self.assertEqual(len(list(Path(".evolve").glob("*/*.json"))), 2)
        run("cold")
        self.assertEqual(attempted, list(candidates))
        run()
        self.assertEqual(attempted, [])
        machine[0] = "two"
        run()
        self.assertEqual(attempted, list(candidates))
        descriptor["graph_id"] = "changed"
        run()
        self.assertEqual(attempted, list(candidates))
        Path("check.c").write_text("new oracle")
        run()
        self.assertEqual(attempted, list(candidates))


if __name__ == "__main__":
    unittest.main()
