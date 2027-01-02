package aim

import "testing"

func TestExecutionWeightWithSlowReference(t *testing.T) {
	n := func(x float64) *float64 { return &x }
	s := Snapshot{Profile: &Profile{ID: "machine/v2", Reference: "direct", Weights: Costs{Execution: n(.8), Compilation: n(.1), Memory: n(.1)}}}
	for _, v := range []struct {
		name   string
		ns, ms float64
	}{{"direct", 3, 7}, {"small", .143, 4.7}, {"wide", .067, 9.5}} {
		s.Trials = append(s.Trials, Trial{Recipe: v.name, Implementation: v.name, Passed: true, Costs: Costs{Execution: n(v.ns), Compilation: n(v.ms), Memory: n(100)}})
	}
	resolve := func(recipe string) (string, error) { return recipe, nil }
	for _, ref := range []string{"direct", "small", "wide"} {
		s.Profile.Reference = ref
		selected, d, err := s.SelectTrial(resolve)
		if err != nil || selected.Recipe != "wide" || d.Policy != "weighted-geometric/v1" {
			t.Fatal(selected, d, err)
		}
	}
	s.Profile.ID = "machine/v1"
	s.Profile.Reference = "direct"
	selected, d, err := s.SelectTrial(resolve)
	if err != nil || selected.Recipe != "small" || d.Policy != "weighted-ratio/v1" {
		t.Fatal(selected, d, err)
	}
}
