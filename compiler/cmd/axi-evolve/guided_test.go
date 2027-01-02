package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	axi "github.com/fssrepository/axi/compiler"
)

func linesSource(t *testing.T) []byte {
	t.Helper()
	const path = "../../../benchmarks/line_index/axi/lines.axi"
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err = axi.ProgramSource(path, src)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func TestGuidedFeedback(t *testing.T) {
	base := prepareSearch(linesSource(t), "")
	// Give different rules the lead on identical source. The next batch
	// should change, and a plateau should end the search.
	for _, lead := range []string{"core-2", "core-8"} {
		seen := map[string]bool{}
		trace := guided(base, nil, func(batch []variant) []axi.Trial {
			for _, v := range batch {
				if seen[v.Implementation] {
					t.Fatalf("repeated %s", v.Recipe)
				}
				seen[v.Implementation] = true
			}
			return []axi.Trial{{Recipe: lead}, {Recipe: "core-0"}}
		}, foreignHistory{})
		if len(trace) != 2 || !slices.Contains(trace[0].New, lead) || trace[1].Parents[0] != lead {
			t.Fatal(trace)
		}
		if slices.Contains(trace[1].New, "core-18") != (lead == "core-2") ||
			slices.Contains(trace[1].New, "core-24") != (lead == "core-8") {
			t.Fatal(trace[1])
		}
	}
}

func TestGuidedHistory(t *testing.T) {
	base := prepareSearch(linesSource(t), "")
	previous := buildMasks(base, []int{2, 16458})
	rejected, winner := previous[0], previous[1]
	history := map[string]axi.Trial{
		rejected.Implementation: {Recipe: rejected.Recipe, Implementation: rejected.Implementation},
		winner.Implementation:   {Recipe: winner.Recipe, Implementation: winner.Implementation, Passed: true},
		"stale":                 {Recipe: "core-18", Implementation: "stale", Passed: true},
	}
	trace := guided(base, history, func(batch []variant) []axi.Trial {
		for _, v := range batch {
			if v.Recipe == "core-18" {
				t.Fatal("stale history created a candidate")
			}
		}
		return []axi.Trial{history[winner.Implementation]}
	}, foreignHistory{})
	if len(trace) != 2 || trace[0].Reused != 2 || trace[1].Parents[0] != winner.Recipe ||
		slices.Contains(trace[0].New, rejected.Recipe) {
		t.Fatal(trace)
	}
}

func TestRoundUsesCompilerCostsAndEligibility(t *testing.T) {
	t.Setenv("AXI_CPU", "")
	t.Setenv("COST_PROFILE", "machine")
	t.Setenv("AI_USAGE", "")
	base := prepareSearch(linesSource(t), "")
	folder := t.TempDir()
	var s axi.Snapshot
	s.Scope, s.Change = "unit", "test selection"
	for i, v := range buildMasks(base, []int{0, 2, 8, 16}) {
		s.GraphID, s.Target = v.GraphID, v.Target
		s.Trials = append(s.Trials, axi.Trial{Recipe: v.Recipe, Implementation: v.Implementation,
			Passed: i != 3, Costs: axi.Costs{Execution: number([]float64{10, 4, 5, 1}[i])}})
		ms := []float64{1, 10, 1, 1}[i]
		save(filepath.Join(folder, v.Implementation+".json"), buildCosts{
			MS: []float64{ms, ms, ms, ms, ms}, CompilePeak: 100, Peak: 100,
		})
	}
	ordered, fresh, err := evaluate(&s, base, "", folder)
	if err != nil || fresh != 0 || len(ordered) != 3 || ordered[0].Recipe != "core-8" || len(s.Trials) != 4 {
		t.Fatal(err, fresh, ordered)
	}
	// A clean checkout has no raw build samples.
	restored, fresh, err := evaluate(&s, base, "", t.TempDir())
	if err != nil || fresh != 0 || len(restored) != len(ordered) || restored[0].Recipe != ordered[0].Recipe {
		t.Fatal(err, fresh, restored)
	}
}

func TestGuidedCombinesLeaders(t *testing.T) {
	base := prepareSearch(linesSource(t), "")
	history := map[string]axi.Trial{}
	var leaders []axi.Trial
	// Both parents have two exclusive rules. Neither the common pair nor
	// the union can be reached with a single toggle.
	for _, v := range buildMasks(base, []int{2 | 8 | 16 | 32, 2 | 8 | 64 | 256}) {
		trial := axi.Trial{Recipe: v.Recipe, Implementation: v.Implementation, Passed: true}
		history[v.Implementation] = trial
		leaders = append(leaders, trial)
	}
	trace := guided(base, history, func([]variant) []axi.Trial { return leaders }, foreignHistory{})
	if len(trace) != 2 || !slices.Contains(trace[1].New, "core-10") || !slices.Contains(trace[1].New, "core-378") {
		t.Fatal(trace)
	}
}

func TestForeignLeaderNeedsLocalEvidence(t *testing.T) {
	base := prepareSearch(linesSource(t), "")
	foreign := foreignHistory{Leaders: map[string]bool{"core-16458": true}, Explored: map[string]bool{}}
	for _, v := range buildMasks(base, []int{0, 2, 16458}) {
		foreign.Explored[v.Implementation] = true
	}
	trace := guided(base, nil, func([]variant) []axi.Trial {
		return []axi.Trial{{Recipe: "core-0"}}
	}, foreign)
	if trace[0].Reused != 0 || !slices.Contains(trace[0].New, "core-16458") ||
		!slices.Contains(trace[0].New, "core-0") || slices.Contains(trace[0].New, "core-2") {
		t.Fatal(trace)
	}
}

func TestGuidedSynthesizesAndReusesPlans(t *testing.T) {
	const path = "../../../benchmarks/runs/axi/runs.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := axi.ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	base := prepareSearch(src, "")
	// First move a branch, then remove another one from the new leader.
	const parent = "core-137438953472"
	const child = "core-0-runs-1.3.5.12.24.32"
	const grandchild = "core-0-runs-1.3.5.24.32"
	seen := map[string]bool{}
	history := map[string]axi.Trial{}
	trace := guided(base, nil, func(batch []variant) []axi.Trial {
		for _, v := range batch {
			if _, ok := history[v.Implementation]; ok {
				t.Fatal("duplicate implementation", v.Recipe)
			}
			history[v.Implementation] = axi.Trial{Recipe: v.Recipe, Implementation: v.Implementation, Passed: true}
			seen[v.Recipe] = true
		}
		if seen[child] {
			return []axi.Trial{{Recipe: child}}
		}
		return []axi.Trial{{Recipe: parent}}
	}, foreignHistory{})
	if len(trace) != 3 || !slices.Contains(trace[1].New, child) || !slices.Contains(trace[2].New, grandchild) {
		t.Fatal(trace)
	}
	// A promising new plan can keep improving behind two static leaders.
	extra := guided(base, nil, func(batch []variant) []axi.Trial {
		leaders := []axi.Trial{{Recipe: parent}, {Recipe: "core-0"}}
		for _, v := range batch {
			if v.Recipe == child {
				return append(leaders, axi.Trial{Recipe: child})
			}
		}
		return leaders
	}, foreignHistory{})
	if len(extra) < 3 || !slices.Contains(extra[2].New, grandchild) {
		t.Fatal(extra)
	}
	fixed := buildMasks(base, []int{0})
	merged := withPriorPlans(base, fixed, history)
	if !slices.ContainsFunc(merged, func(v variant) bool { return v.Recipe == grandchild }) ||
		len(withPriorPlans(base, merged, history)) != len(merged) {
		t.Fatal("full search lost or duplicated a generated plan")
	}
	historyTrace := guided(base, history, func(batch []variant) []axi.Trial {
		return []axi.Trial{{Recipe: child}}
	}, foreignHistory{})
	if len(historyTrace) != 1 || historyTrace[0].Reused != len(history) || len(historyTrace[0].New) != 0 {
		t.Fatal(historyTrace)
	}
	foreign := guided(base, nil, func([]variant) []axi.Trial { return []axi.Trial{{Recipe: child}} }, foreignHistory{Leaders: map[string]bool{child: true}})
	if !slices.Contains(foreign[0].New, child) || foreign[0].Reused != 0 {
		t.Fatal(foreign)
	}
}
