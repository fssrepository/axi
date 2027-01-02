package evolve

import (
	"slices"
	"testing"
)

func TestRunPlanCodec(t *testing.T) {
	for _, name := range []string{"core-0", "core-44049184587776", "core-0-runs-1.32", "core-68719476736-runs-1.2.7.11.19.32"} {
		r, err := ParseRecipe(name)
		if err != nil || r.String() != name {
			t.Fatal(name, r, err)
		}
	}
	for _, name := range []string{
		"core-00", "core-140737488355328", "core--1", "core-0-", "core-0-runs-",
		"core-0-runs-2.32", "core-0-runs-1.31", "core-0-runs-1.2.2.32",
		"core-0-runs-1.4.3.32", "core-0-runs-1.03.32", "core-0-runs-1.33",
		"core-0-runs-1.32.extra", "core-137438953472-runs-1.3.32",
	} {
		if _, err := ParseRecipe(name); err == nil {
			t.Fatal("accepted", name)
		}
	}
	want := []string{"runs-1.3.5.19.32", "direct-run-output"}
	got, recipe := OperationRules(LongestRun, append([]string{"increment"}, want...))
	if !slices.Equal(got, want) || recipe.String() != "core-68719476736-runs-1.3.5.19.32" {
		t.Fatal(got, recipe)
	}
	for _, conflict := range []string{"tiered-runs", "runs-1.3.5.19.32", "runs-1.9.4.32"} {
		if _, r := OperationRules(LongestRun, append(want, conflict)); r != (Recipe{}) {
			t.Fatal(conflict, r)
		}
	}
}
