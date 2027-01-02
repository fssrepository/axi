package program

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
)

func TestCrossProgramKnowledge(t *testing.T) {
	t.Setenv("AXI_KNOWLEDGE", "")
	path := "../../benchmarks/record_sort/transfer/queue.axi"
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	a, err := BuildFile(path, src, "", "", nil, "")
	if err != nil || len(a.Reused) != 1 || a.GraphID == a.Reused[0].SourceGraph || a.Recipe != "core-4294967296" || a.Proof().SortGuard == "" || !slices.Equal(a.Rules, []string{"paired-window-sort"}) {
		t.Fatal(err, a.Reused, a.Rules)
	}
	if a.Validation != nil || a.Costs.Execution != nil || a.History != nil || a.SnapshotID != "" || a.Equivalence != "unproven" {
		t.Fatal("borrowed evidence", a.Selection)
	}
	s, err := aim.ReadSnapshot("../../benchmarks/record_sort/axi/evolve/sort.selection.json", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFile(path, src, "", s.Scope, &s, ""); err == nil {
		t.Fatal("accepted another program's snapshot")
	}
	for _, tc := range []struct{ old, new, cpu, recipe string }{
		{"> pending.priority", ">= pending.priority", "", ""},
		{"> pending.priority", "< pending.priority", "", ""},
		{"priority: i32", "priority: u32", "", ""},
		{"customer: u64", "customer: u64; extra: u64", "", ""},
		{"next++", "pending.sequence=0; next++", "", ""},
		{"", "", "avx2", ""},
		{"", "", "", "core-0"},
	} {
		other := strings.Replace(string(src), tc.old, tc.new, 1)
		b, err := BuildFile(path, []byte(other), tc.recipe, "", nil, tc.cpu)
		if err != nil || b.Recipe != "core-0" || len(b.Reused) != 0 {
			t.Fatal(tc, err, b.Reused)
		}
	}
	t.Setenv("AXI_KNOWLEDGE", "off")
	b, err := BuildFile(path, src, "", "", nil, "")
	if err != nil || b.Recipe != "core-0" || b.GraphID != a.GraphID || b.Implementation == a.Implementation {
		t.Fatal(err, b.Selection)
	}
}

func TestIndependentOperationsInOneExecutable(t *testing.T) {
	// Reuse a sort with the i32 key at byte 12 and a renamed run reduction
	// in the same program. Keep both data-dependent fallback paths.
	k, err := ReadKnowledge("../../evolve/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	run := strings.TrimPrefix(runsExample(t), "program runs")
	if strings.HasPrefix(run, "program") {
		t.Fatal("unexpected source")
	}
	src := strings.Replace(insertionSource, "fn main()", strings.ReplaceAll(run, "longest", "streak")+"\nfn main()", 1)
	src = strings.Replace(src, "return 0\n}", `var v:[65]i32
 var out:[2]u64
 if streak(v,0,out)!=1 || out[1]!=65 {return 6}
 return 0
}`, 1)
	base, err := Prepare([]byte(src), "")
	if err != nil {
		t.Fatal(err)
	}
	a, err := base.Reuse(k)
	if err != nil || len(a.Reused) != 2 || a.Proof().RunGuard == "" || a.Proof().SortGuard == "" {
		t.Fatal(err, a.Rules, a.Reused)
	}
	image, err := a.Executable()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "example")
	if err := os.WriteFile(path, image, 0755); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(path).Run(); err != nil {
		t.Fatal(err)
	}
}

func TestOperationVotesAndUnknownRules(t *testing.T) {
	base, err := Prepare([]byte(insertionSource), "")
	if err != nil {
		t.Fatal(err)
	}
	k, err := ReadKnowledge("../../evolve/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	a, err := base.Reuse(k)
	if err != nil || len(a.Reused) != 1 {
		t.Fatal(err, a.Reused)
	}
	origin := a.Reused[0]
	other := origin
	other.SourceGraph = aim.Identity("different source")
	other.Rules = []string{"window-counting-sort"}
	k.Operations = append(k.Operations, origin, origin, other)
	// A duplicate source contributes no extra votes. The smaller mask
	// breaks a tie between two independent recommendations.
	b, err := base.Reuse(k)
	if err != nil || b.Recipe != "core-2147483648" {
		t.Fatal(err, b.Selection)
	}
	origin.SourceGraph = aim.Identity("third source")
	k.Operations = append(k.Operations, origin)
	b, err = base.Reuse(k)
	if err != nil || b.Recipe != a.Recipe {
		t.Fatal(err, b.Selection)
	}
	for _, change := range []string{"unknown", "stack-load", "library-byte-search"} {
		origin.Rules = []string{"paired-window-sort", change}
		k.Operations = []aim.OperationUse{origin}
		b, err = base.Reuse(k)
		if err != nil || b.Recipe != "core-0" {
			t.Fatal(change, err, b.Selection)
		}
	}
}

func TestGeneratedRunPlanReplayAndTransfer(t *testing.T) {
	const plan = "runs-1.5.13.24.32"
	const recipe = "core-68719476736-" + plan
	src := runsExample(t)
	base, err := Prepare([]byte(src), "")
	if err != nil {
		t.Fatal(err)
	}
	var s aim.Snapshot
	s.Scope, s.Change = "test", "plan replay"
	for i, name := range []string{"core-0", recipe} {
		a, err := base.Build(name, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		s.GraphID, s.Target = a.GraphID, a.Target
		time := float64(2 - i)
		s.Trials = append(s.Trials, aim.Trial{Recipe: name, Implementation: a.Implementation, Passed: true, Costs: aim.Costs{Execution: &time}, Validation: &aim.Validation{Method: "fixture", Checked: 1}})
	}
	use, err := base.Learn(&s, "longest")
	if err != nil || use.SourceRecipe != recipe || !slices.Equal(use.Rules, []string{plan, "direct-run-output"}) {
		t.Fatal(err, use)
	}
	other, err := Prepare([]byte(strings.ReplaceAll(src, "longest", "streak")), "")
	if err != nil {
		t.Fatal(err)
	}
	k := Knowledge{Operations: []aim.OperationUse{use}}
	a, err := other.Reuse(k)
	if err != nil || a.GraphID == s.GraphID || a.Recipe != recipe || len(a.Reused) != 1 || a.Costs.Execution != nil || a.Proof().RunGuard == "" {
		t.Fatal(err, a.Selection)
	}
	s.Trials[1].Recipe = "core-68719476736-runs-1.6.13.24.32"
	if a, err := base.Build("", s.Scope, &s); err != nil || a.Recipe != "core-0" {
		t.Fatal("ignored stale identity", a.Selection, err)
	}
	k.Operations[0].Rules = []string{"runs-1.5.4.32", "direct-run-output"}
	if a, err := other.Reuse(k); err != nil || a.Recipe != "core-0" {
		t.Fatal("invalid plan", a.Selection, err)
	}
}
