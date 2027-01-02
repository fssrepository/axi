package maps

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func number(v float64) *float64 { return &v }

func TestDecisionAuditAndWeights(t *testing.T) {
	k := mustParse(t, source)
	trial := func(recipe string, ns, ms float64) Trial {
		a, err := k.Build(recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return Trial{Recipe: recipe, Implementation: a.Implementation, Passed: true, Costs: Costs{Execution: number(ns), Compilation: number(ms)}}
	}
	base := trial("scalar", 10, 5)
	vector := trial("sse2-tail", 5, 15)
	s := Snapshot{GraphID: k.ID(), Target: target, Scope: "local", Change: "compare", Trials: []Trial{base, vector}}
	first, err := k.Build("", s.Scope, &s)
	if err != nil || first.Recipe != vector.Recipe {
		t.Fatal(err)
	}
	s.Parent = first.SnapshotID
	s.Change = "increase compilation weight"
	s.Profile = &Profile{Reference: "scalar", Weights: Costs{Execution: number(.5), Compilation: number(.5)}}
	a, err := k.Build("", s.Scope, &s)
	if err != nil || a.Recipe != "scalar" || *a.Score != 1 || *a.Decision.Candidates[1].Score != 1.75 || a.Decision.Parent != first.SnapshotID {
		t.Fatal(err, a.Decision)
	}
	for _, mutate := range []func(*Trial){
		func(x *Trial) { x.Passed = false },
		func(x *Trial) { x.Validation = &Validation{Method: "bits", Checked: 4, Mismatches: 1} },
		func(x *Trial) { x.Costs.Compilation = nil },
		func(x *Trial) { x.Implementation = "stale" },
		func(x *Trial) { x.Recipe = "sse2-exact" },
		func(x *Trial) { x.Costs.Execution = number(-2) },
	} {
		failed := vector
		mutate(&failed)
		s.Trials[1] = failed
		choice, err := k.Build("", s.Scope, &s)
		if err != nil || choice.Decision.Candidates[1].Rejected == "" || choice.Decision.Candidates[1].Score != nil {
			t.Fatal("missing rejection reason", err)
		}
	}
	s.Trials[1] = vector
	for _, p := range []*Profile{
		{Reference: "missing", Weights: Costs{Execution: number(1)}},
		{Reference: "scalar", Weights: Costs{Tokens: number(1)}},
		{Reference: "scalar", Weights: Costs{Execution: number(1)}, MaxBytes: number(100)},
		{Reference: "scalar", Weights: Costs{Execution: number(.9)}},
		{Reference: "scalar", Weights: Costs{Execution: number(math.NaN())}},
	} {
		s.Profile = p
		if _, err := k.Build("", s.Scope, &s); err == nil {
			t.Fatal("invalid ranking", p)
		}
	}
	s.Profile = nil
	s.Trials[1] = base
	if _, err := k.Build("", s.Scope, &s); err == nil {
		t.Fatal("ambiguous trials")
	}
}

func TestForeignRegion(t *testing.T) {
	g := mustParse(t, composed).graph
	r := Region{Symbol: "external", Target: "cpu", Graph: g, Boundary: Boundary{
		Reads: []string{"x", "w"}, Writes: []string{"y"}, OnFailure: "original"},
		Implementations: map[string]string{"original": "frozen", "reuse": "exact"}, Fallback: "original"}
	first, err := r.Describe("", nil)
	if err != nil || first.Recipe != "original" || first.Equivalence != "unproven" {
		t.Fatal(err)
	}
	at, err := first.Impact(2)
	if err != nil || !slices.Equal(at.Consumers, []int{3, 4}) || at.Output != 4 {
		t.Fatal(err, at)
	}
	at, err = first.Impact(0)
	if err != nil || !slices.Equal(at.Downstream, []int{2, 3, 4}) || len(at.Consumers) != 1 {
		t.Fatal(err, at)
	}
	if _, err = first.Impact(5); err == nil {
		t.Fatal("unknown port")
	}
	s := Snapshot{GraphID: first.GraphID, Target: r.Target, Baseline: "frozen", Scope: "fixture", Change: "measure", Trials: []Trial{
		{Recipe: "reuse", Implementation: "exact", Passed: true, Costs: Costs{Execution: number(1)}},
		{Recipe: "old", Implementation: "removed", Passed: true, Costs: Costs{Execution: number(.1)}},
	}}
	a, err := r.Describe(s.Scope, &s)
	if err != nil || a.Recipe != "reuse" || !strings.Contains(a.Decision.Candidates[1].Rejected, "undeclared") {
		t.Fatal(err)
	}
	raw, err := json.Marshal(a)
	if err != nil || strings.Contains(string(raw), "removed") {
		t.Fatal("embedded search history", err)
	}
	r.Implementations["original"] = "new weights"
	if _, err = r.Describe(s.Scope, &s); err == nil {
		t.Fatal("stale fallback")
	}
	r.Graph.Nodes[0].Inputs = []int{2}
	if _, err = r.Describe("", nil); err == nil {
		t.Fatal("cycle")
	}
}

func TestMixedOperations(t *testing.T) {
	src := source + "\nt = xor.bits(s, b)"
	k := mustParse(t, src)
	rust, err := k.Rust()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ImportRust(rust)
	if err != nil || k.ID() != back.ID() {
		t.Fatal("mixed graph", err)
	}
	if _, err := Parse(strings.NewReplacer("u32", "f32", "add.wrap", "add.float").Replace(src)); err == nil {
		t.Fatal("floating XOR")
	}
	a, err := k.Build("", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	testutil.Write(t, dir, "mask.s", a.Assembly())
	testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
extern int sum(const uint32_t*,size_t,const uint32_t*,size_t,uint32_t*,size_t);
int main(void){
  uint32_t a[17],b[17],out[17];
  for(int i=0;i<17;i++){a[i]=0x80000000u+i; b[i]=UINT32_MAX-i*7;}
  for(size_t n=1;n<=17;n++){
    assert(sum(a,n,b,n,out,n)==0);
    for(size_t i=0;i<n;i++) assert(out[i]==((a[i]+b[i])^b[i]));
  }
}`)
	testutil.Run(t, dir, "cc", "mask.s", "test.c", "-o", "check")
	testutil.Run(t, dir, "./check")
}

func TestInspectRecord(t *testing.T) {
	k := mustParse(t, composed)
	a, err := k.Build("", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "record.aim.json")
	testutil.Write(t, dir, "record.aim.json", string(raw))
	got, err := Inspect(path)
	if err != nil || got.GraphID != k.ID() || got.Implementation != a.Implementation {
		t.Fatal(err)
	}
	testutil.Write(t, dir, "record.aim.json", strings.Replace(string(raw), "add.wrap", "xor.bits", 1))
	if _, err := Inspect(path); err == nil {
		t.Fatal("graph changed without invalidation")
	}
}

func readDecision(t *testing.T, path string) Snapshot {
	t.Helper()
	s, err := aim.ReadSnapshot(path, "")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// Both the native kernel and the foreign runtime go through the same
// selector. Replay the published experiments without requiring PyTorch.
func TestPublishedDecisions(t *testing.T) {
	read := func(path string, value any) {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(raw, value); err != nil {
			t.Fatal(err)
		}
	}
	const native = "../../benchmarks/add_u32/axi/"
	src, err := os.ReadFile(native + "add_u32.axi")
	if err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, string(src))
	s := readDecision(t, native+"evolve/add_u32.selection.json")
	first, err := k.Build("", s.Scope, &s)
	if err != nil || first.Recipe != "sse2-tail" {
		t.Fatal(err)
	}
	s.Parent = first.SnapshotID
	s.Change = "pay more attention to compile time"
	s.Profile = &Profile{Reference: "scalar", Weights: Costs{Compilation: number(.9), Execution: number(.1)}}
	second, err := k.Build("", s.Scope, &s)
	if err != nil || second.Recipe != "scalar" || second.Decision.Parent != first.SnapshotID {
		t.Fatal("unexpected weighted decision", err)
	}

	const model = "../../experiments/retrofit/examples/prefill/"
	var r Region
	calibration := readDecision(t, model+"evolve/prefill.selection.json")
	var report struct{ Decision Selection }
	read(model+"prefill.region.json", &r)

	read(model+"evolve/prefill.result.json", &report)
	actual, err := r.Describe(calibration.Scope, &calibration)
	if err != nil || !reflect.DeepEqual(actual.Selection, report.Decision) {
		t.Fatal("cannot replay decision", err)
	}
	q, err := actual.Impact(188)
	if err != nil || !slices.Equal(q.ConsumerOps, []string{"gate_proj", "up_proj"}) || q.Output != 196 {
		t.Fatal("unexpected consumers", q, err)
	}
	const gate = "../../experiments/retrofit/examples/gate/"
	var step Region
	measured := readDecision(t, gate+"evolve/gate.selection.json")
	var usage Usage
	var record struct {
		Decision             Selection
		NativeGraph          string `json:"native_graph"`
		NativeImplementation string `json:"native_implementation"`
	}
	read(gate+"greedy.region.json", &step)

	read(gate+"evolve/gate.usage.json", &usage)
	read(gate+"evolve/gate.result.json", &record)
	add, err := k.Build("", "", nil)
	if err != nil || record.NativeGraph != k.ID() || record.NativeImplementation != add.Implementation {
		t.Fatal("stale arithmetic implementation", err)
	}
	for _, test := range []struct {
		runs   uint64
		recipe string
	}{{1, "original"}, {80, "original"}, {81, "direct"}, {1000, "direct"}} {
		usage.Runs = test.runs
		plan, err := measured.WithUsage(usage)
		if err != nil {
			t.Fatal(err)
		}
		selected, err := step.Describe(measured.Scope, &plan)
		if err != nil || selected.Recipe != test.recipe || (test.runs == 1000 && !reflect.DeepEqual(selected.Selection, record.Decision)) {
			t.Fatal("greedy route changed", test.runs, selected.Selection, err)
		}
	}
	measured.Trials[2].Validation.Mismatches++
	rejected, err := step.Describe(measured.Scope, &measured)
	if err != nil || rejected.Recipe != "gate" {
		t.Fatal("expected gate after a direct mismatch", err)
	}

}

func TestUsageSelection(t *testing.T) {
	k := mustParse(t, source)
	var trials []Trial
	for _, v := range []struct {
		name string
		ns   float64
	}{{"scalar", 20e9}, {"sse2-tail", 16e9}} {
		a, err := k.Build(v.name, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		trials = append(trials, Trial{Recipe: v.name, Implementation: a.Implementation, Passed: true, Costs: Costs{Execution: number(v.ns)}})
	}
	s := Snapshot{GraphID: k.ID(), Target: target, Scope: "single element", Change: "example", Trials: trials}
	base, err := k.Build("", s.Scope, &s)
	if err != nil {
		t.Fatal(err)
	}
	u := Usage{SnapshotID: base.SnapshotID, Reference: "scalar", Sessions: 1, Elements: 1,
		Overheads: map[string]Overhead{"scalar": {Once: number(0), Session: number(0)}, "sse2-tail": {Once: number(6e9), Session: number(0)}}}
	for _, row := range []struct {
		runs  uint64
		want  string
		saved float64
	}{{1, "scalar", 0}, {2, "sse2-tail", 2e9}, {1000, "sse2-tail", 3994e9}} {
		u.Runs = row.runs
		child, err := s.WithUsage(u)
		if err != nil {
			t.Fatal(err)
		}
		a, err := k.Build("", s.Scope, &child)
		if err != nil || a.Recipe != row.want || a.Projected.SavedNS != row.saved || a.Decision.Parent != base.SnapshotID ||
			*a.Decision.Candidates[1].Projected.FirstSaving != 2 {
			t.Fatal(row, err, a)
		}
	}
	u.Overheads["sse2-tail"] = Overhead{Once: number(0), Session: number(4e9)}
	u.Sessions = u.Runs
	child, err := s.WithUsage(u)
	if err != nil {
		t.Fatal(err)
	}
	a, err := k.Build("", s.Scope, &child)
	if err != nil || a.Recipe != "scalar" {
		t.Fatal("retain reference at tie", err)
	}
	u.Sessions = 0
	if _, err := s.WithUsage(u); err == nil {
		t.Fatal("zero sessions")
	}
	u.Sessions = 1
	u.Overheads["sse2-tail"] = Overhead{}
	if _, err := s.WithUsage(u); err == nil {
		t.Fatal("missing overhead")
	}
	u.Overheads = nil
	u.SnapshotID = "stale"
	if _, err := s.WithUsage(u); err == nil {
		t.Fatal("stale plan")
	}
}

func TestModelGuardIdentity(t *testing.T) {
	const dir = "../../experiments/retrofit/"
	src, err := os.ReadFile(dir + "guard.axi")
	if err != nil {
		t.Fatal(err)
	}
	k := mustParse(t, string(src))
	raw, err := os.ReadFile(dir + "examples/prefill/evolve/prefill.result.json")
	if err != nil {
		t.Fatal(err)
	}
	var report struct{ Guard string }
	if err = json.Unmarshal(raw, &report); err != nil || report.Guard != k.ID() {
		t.Fatal("stale model guard", err)
	}
	rust, err := k.Rust()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ImportRust(rust)
	if err != nil || back.ID() != report.Guard {
		t.Fatal("stale migration", err)
	}
	hardware, err := back.Verilog()
	if err != nil || !strings.Contains(hardware, report.Guard) || !strings.Contains(hardware, "v0 ^ v1") {
		t.Fatal("stale lane", err)
	}
}

func TestReadoutDecision(t *testing.T) {
	const dir = "../../experiments/retrofit/examples/readout/"
	var r Region
	s := readDecision(t, dir+"evolve/readout.selection.json")
	var u Usage
	var report struct{ Decision Selection }
	for name, out := range map[string]any{"prefill.region.json": &r, "evolve/readout.usage.json": &u, "evolve/readout.result.json": &report} {
		data, err := os.ReadFile(dir + name)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	child, err := s.WithUsage(u)
	if err != nil {
		t.Fatal(err)
	}
	a, err := r.Describe(s.Scope, &child)
	if err != nil || !reflect.DeepEqual(a.Selection, report.Decision) || a.Recipe != "readout" || a.Projected.SavedNS <= 0 {
		t.Fatal("cannot replay readout evidence", err)
	}
	for _, c := range a.Decision.Candidates {
		if c.Recipe == "split" && (c.Rejected == "" || c.Score != nil) {
			t.Fatal("promoted inexact split")
		}
	}
	q, err := a.Impact(195)
	if err != nil || !slices.Equal(q.ConsumerOps, []string{"lm_head"}) {
		t.Fatal(q, err)
	}
	u.Overheads["readout"] = Overhead{Once: number(0), Session: number(4e12)}
	costly, err := s.WithUsage(u)
	if err != nil {
		t.Fatal(err)
	}
	b, err := r.Describe(s.Scope, &costly)
	if err != nil || b.Recipe != "original" {
		t.Fatal("did not revert to baseline", err)
	}
}

func TestTaskRanking(t *testing.T) {
	weights := Costs{Execution: number(.7), Compilation: number(.1), CompileMemory: number(.05), Memory: number(.05), Tokens: number(.05), Context: number(.05)}
	ref := Costs{Execution: number(10), Compilation: number(10), CompileMemory: number(10), Memory: number(10), Tokens: number(10), Context: number(10)}
	snapshot := Snapshot{Profile: &Profile{Reference: "base", Weights: weights}, Trials: []Trial{
		{Recipe: "base", Implementation: "base", Passed: true, Costs: ref},
		{Recipe: "fast", Implementation: "fast", Passed: true, Costs: ref},
	}}
	candidate := &snapshot.Trials[1].Costs
	candidate.Execution = number(9)
	resolve := func(name string) (string, error) { return name, nil }
	for _, field := range []**float64{&candidate.Compilation, &candidate.CompileMemory, &candidate.Memory, &candidate.Tokens, &candidate.Context} {
		for _, test := range []struct {
			value  *float64
			winner string
		}{{number(10), "fast"}, {number(30), "base"}, {nil, "base"}} {
			*field = test.value
			choice, d, err := snapshot.SelectTrial(resolve)
			if err != nil || choice.Recipe != test.winner || (d.Candidates[1].Rejected != "") != (test.value == nil) {
				t.Fatal(choice, d, err)
			}
		}
		*field = number(10)
	}
}
