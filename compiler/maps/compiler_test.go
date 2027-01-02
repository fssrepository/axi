package maps

import (
	"slices"
	"strings"
	"testing"
)

const source = "map sum(a:u32[n], b:u32[n]) -> unique u32[n]\ns = add.wrap(a, b)"
const composed = source + "\nt = add.wrap(s, b)\nu = add.wrap(t, s)"

func mustParse(t *testing.T, src string) Kernel {
	t.Helper()
	k, err := Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestRejectInvalidGraph(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(source, "unique ", "", 1),
		strings.Replace(source, "u32[n]", "u32[8]", 1),
		strings.ReplaceAll(source, "[n]", "[4611686018427387904]"),
		strings.Replace(source, "u32", "f32", 1),
		strings.Replace(source, "wrap", "float", 1),
		strings.Replace(source, "a, b", "a, missing", 1),
		strings.Replace(source, "s =", "a =", 1),
		strings.Replace(source, "a, b", "a, a", 1),
		source + "\nignored = add.wrap(a, b)",
		source + "\ncall write(a)",
		source + "\n.section .data",
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestSemanticsAndMigration(t *testing.T) {
	k := mustParse(t, composed)
	renamed := mustParse(t, strings.Replace(composed, "sum", "other", 1))
	if k.ID() != renamed.ID() || k.ID() == mustParse(t, source).ID() {
		t.Fatal("incorrect semantic identity")
	}
	if !slices.Equal(k.graph.Nodes[2].Inputs, []int{3, 2}) {
		t.Fatal("lost shared intermediate")
	}
	for _, src := range []string{source, composed, strings.ReplaceAll(source, "[n]", "[9]")} {
		original := mustParse(t, src)
		rust, err := original.Rust()
		if err != nil {
			t.Fatal(err)
		}
		imported, err := ImportRust(rust)
		if err != nil || imported.ID() != original.ID() || mustParse(t, imported.Source()).ID() != original.ID() {
			t.Fatal("round trip changed the graph", err)
		}
		for _, edit := range []string{strings.Replace(rust, "wrapping_add", "saturating_add", 1), rust + "// unknown\n", strings.Replace(rust, "< n", "<= n", 1)} {
			if _, err := ImportRust(edit); err == nil {
				t.Fatal("accepted modified semantics")
			}
		}
	}
	f := mustParse(t, strings.NewReplacer("u32", "f32", "wrap", "float").Replace(source))
	if _, err := f.Verilog(); err == nil {
		t.Fatal("wrong hardware representation")
	}
	if _, err := f.Rust(); err == nil {
		t.Fatal("unsupported migration accepted")
	}
}

func TestShapeSelection(t *testing.T) {
	for n, want := range map[string]string{"0": "scalar", "7": "scalar", "8": "sse2-exact", "9": "sse2-tail", "n": "sse2-tail"} {
		k := mustParse(t, strings.ReplaceAll(source, "[n]", "["+n+"]"))
		got, err := k.Build("", "", nil)
		if err != nil || got.Recipe != want {
			t.Fatalf("extent %s: %v, %v", n, got.Recipe, err)
		}
		if got.Costs.Execution != nil || got.Costs.Tokens != nil {
			t.Fatal("invented evidence")
		}
		if _, err := k.Build("sse2-exact", "", nil); (n == "n" || n == "9" || n == "7") && err == nil {
			t.Fatal("uncovered tail")
		}
	}
}

func TestSnapshotReplay(t *testing.T) {
	k := mustParse(t, source)
	trial := func(recipe string, cost float64) Trial {
		a, err := k.Build(recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return Trial{Recipe: recipe, Implementation: a.Implementation, Passed: true, Costs: Costs{Execution: &cost}}
	}
	fast := trial("scalar", 1)
	slow := trial("sse2-tail", 2)
	bad := trial("scalar", 0.1)
	bad.Passed = false
	stale := trial("scalar", 0.2)
	stale.Implementation = "other"
	first := Snapshot{GraphID: k.ID(), Target: target, Scope: "test-host/9", Change: "initial", Trials: []Trial{bad, stale, slow, fast}}
	before, err := k.Build("", first.Scope, &first)
	if err != nil || before.Recipe != "scalar" {
		t.Fatal(err, before.Recipe)
	}
	second := first
	second.Parent = before.SnapshotID
	second.Change = "withdraw first recipe"
	second.Trials = []Trial{slow}
	after, err := k.Build("", second.Scope, &second)
	if err != nil || after.Recipe != "sse2-tail" || after.SnapshotID == before.SnapshotID {
		t.Fatal("no evolution")
	}
	restored, err := k.Build("", first.Scope, &first)
	if err != nil || restored.Assembly() != before.Assembly() {
		t.Fatal("replay changed emitted artifact")
	}
	if _, err = k.Build("", "different-host/9", &first); err == nil {
		t.Fatal("cross-host evidence")
	}
	if _, err = mustParse(t, composed).Build("", first.Scope, &first); err == nil {
		t.Fatal("cross-graph evidence")
	}
	for _, failed := range []Trial{bad, stale, {Recipe: "sse2-exact", Passed: true, Costs: fast.Costs}, {Recipe: "scalar", Passed: true}} {
		first.Trials = []Trial{failed}
		if _, err := k.Build("", first.Scope, &first); err == nil {
			t.Error("accepted", failed)
		}
	}
}
