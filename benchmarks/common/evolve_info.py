"""Portable, versioned evidence for an offline Evolve search."""
import fcntl
import hashlib
import json
import math
import os
from pathlib import Path
import re


SCHEMA = "axi.evolve.info/v1"
BUILD_COSTS = ("compile_ms", "compile_peak_bytes", "peak_bytes")


def fingerprint(value):
    return hashlib.sha256(json.dumps(value, sort_keys=True).encode()).hexdigest()


def positive(value):
    return type(value) in (float, int) and value > 0 and math.isfinite(value)


def checked_trial(record, build_matches):
    """Only import native measurements. Task usage is private to the current run."""
    if not re.fullmatch("[a-f0-9]{64}", record["implementation"]):
        raise ValueError("invalid implementation identity")
    trial = {k: record[k] for k in ("recipe", "implementation", "checks_passed")}
    if record.get("rules"):
        trial["rules"] = record["rules"]
    if trial["checks_passed"] is False and record.get("reason"):
        return dict(trial, reason=record["reason"])
    checks, costs = record["validation"], record["measured"]
    if (trial["checks_passed"] is not True or not checks["method"] or checks["mismatches"] != 0
            or not positive(checks["checked"]) or not positive(costs["ns_per_element"])):
        raise ValueError("missing checks or invalid timing")
    trial["validation"] = checks
    trial["measured"] = {"ns_per_element": costs["ns_per_element"]}
    if "control_ratios" in record:
        ratios = record["control_ratios"]
        if not ratios or not all(positive(r) for r in ratios.values()):
            raise ValueError("invalid control ratio")
        trial["control_ratios"] = ratios
    if "code_bytes" in record:
        trial["code_bytes"] = record["code_bytes"]
    if build_matches:
        if not all(positive(costs.get(k)) for k in BUILD_COSTS):
            raise ValueError("incomplete build measurements")
        trial["measured"].update({k: costs[k] for k in BUILD_COSTS})
    return trial


def read_info(path):
    if not path.exists():
        return dict(schema=SCHEMA, workloads=[])
    info = json.loads(path.read_text())
    if info.get("schema") != SCHEMA:
        raise ValueError(f"unsupported search history in {path}")
    return info


class Evidence:
    def __init__(self, source, context, build_key):
        self.scope = context["scope"]
        self.revision = fingerprint([context["graph_id"], context["protocol"]])
        self.target = context["target"]
        self.cpu = context["host"][0]
        self.environment = fingerprint(context["host"])
        self.build_key = build_key
        source = Path(source)
        self.path = source.parent / "evolve" / (source.stem + ".result.json")

    def profiles(self, info):
        for workload in info["workloads"]:
            if workload["scope"] == self.scope and workload["revision"] == self.revision:
                return workload["targets"].setdefault(self.target, [])
        profiles = []
        info["workloads"].append(dict(scope=self.scope, revision=self.revision,
                                      targets={self.target: profiles}))
        return profiles

    def load(self, known):
        foreign = dict(leaders={}, explored={})
        for profile in self.profiles(read_info(self.path)):
            if profile["environment"] != self.environment:
                foreign["leaders"].update(dict.fromkeys(profile["leaders"], True))
                for trial in profile["trials"]:
                    foreign["explored"][trial["implementation"]] = True
                continue
            matches = self.build_key is not None and profile["build_key"] == self.build_key
            for record in profile["trials"]:
                trial = checked_trial(dict(record, validation=profile["validation"]), matches)
                known[trial["implementation"]] = trial
        return foreign

    def publish(self, known, ranked, snapshot, traces=()):
        results = {t["implementation"]: t for t in ranked}
        validation = ranked[0]["validation"]
        trials = []
        for identity in sorted(known):
            record = known[identity]
            if identity in results:
                record = dict(record, **results[identity])
            elif record["checks_passed"]:
                continue
            trial = checked_trial(record, self.build_key is not None)
            if trial.pop("validation", validation) != validation:
                raise ValueError("inconsistent validation in one workload")
            trials.append(trial)

        self.path.parent.mkdir(parents=True, exist_ok=True)
        # Concurrent target builds share one report. Merge under a directory lock.
        directory = os.open(self.path.parent, os.O_RDONLY)
        try:
            fcntl.flock(directory, fcntl.LOCK_EX)
            info = read_info(self.path)
            profiles = self.profiles(info)
            profile = next((p for p in profiles if p["environment"] == self.environment), None)
            if profile is None:
                profile = {}
                profiles.append(profile)
            rounds = profile.get("rounds", [])
            seen = {name for r in rounds for name in r["new"]}
            for step in traces:
                new = [name for name in step.get("new", []) if name not in seen]
                if new:
                    rounds.append(dict(new=new, leaders=step["leaders"]))
                    seen.update(new)
            profile.update(processor=self.cpu, environment=self.environment, build_key=self.build_key,
                           validation=validation, leaders=[t["recipe"] for t in snapshot["trials"][:2]],
                           rounds=rounds, trials=trials)
            raw = json.dumps(info, indent=2, allow_nan=False) + "\n"
            if not self.path.exists() or self.path.read_text() != raw:
                pending = self.path.with_suffix(".tmp")
                pending.write_text(raw)
                pending.replace(self.path)
        finally:
            os.close(directory)
        # A new target can be added without invalidating the first target's reference.
        return {"path": self.path.as_posix(), "profile_sha256": fingerprint(profile),
                "trials": len(trials)}
