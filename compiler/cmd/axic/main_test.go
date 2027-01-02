package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	axi "github.com/fssrepository/axi/compiler"
	"github.com/fssrepository/axi/compiler/aim"
)

func TestParallelBuild(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	for i := 0; i < 24; i++ {
		path := filepath.Join(dir, fmt.Sprintf("sum%d.axi", i))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("map sum%d(a:u32[n], b:u32[n]) -> unique u32[n]\ns = add.wrap(a, b)\n", i)), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, path)
	}
	build := func(path string) (string, error) { return compileFile(path, "aim", -1, "", "", nil) }
	single, err := batch(paths, 1, "", "aim", build)
	if err != nil {
		t.Fatal(err)
	}
	parallel, err := batch(paths, 8, "", "aim", build)
	if err != nil || single != parallel {
		t.Fatal("worker order changed result", err)
	}
	bad := append(paths, "missing.axi")
	output := filepath.Join(dir, "results")
	if _, err := batch(bad, 8, output, "aim", build); err == nil {
		t.Fatal("accepted missing input")
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatal("published partial compilation")
	}
	if _, err := batch(paths, 8, output, "aim", build); err != nil {
		t.Fatal(err)
	}
	if files, err := os.ReadDir(output); err != nil || len(files) != len(paths) {
		t.Fatal("missing files")
	}
}

func TestSelectiveOutputs(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "out")
	save := func(name, code string) string {
		t.Helper()
		path := filepath.Join(dir, name+".axi")
		if err := os.WriteFile(path, []byte(code), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	library := func(body string) string {
		return save("ops", body+"\nexport fn second(x:u32) -> u32\n result = mul.wrap(x,x)")
	}
	library("export fn first(x:u32) -> u32\n result = add.wrap(x,x)")
	paths := []string{}
	for _, name := range []string{"first", "second"} {
		paths = append(paths, save(name, "import ops\nmap "+name+"(a:u32[n], b:u32[n]) -> unique u32[n]\ndelta = sub.wrap(a,b)\nout = ops."+name+"(delta)"))
	}
	build := func() error {
		_, err := batch(paths, 2, dest, "asm", func(path string) (string, error) { return compileFile(path, "asm", -1, "", "", nil) })
		return err
	}
	if err := build(); err != nil {
		t.Fatal(err)
	}
	old := time.Unix(1000000000, 0)
	for _, name := range []string{"first", "second"} {
		if err := os.Chtimes(filepath.Join(dest, name+".axi.s"), old, old); err != nil {
			t.Fatal(err)
		}
	}
	library("export fn first(x:u32) -> u32\n result = sub.wrap(x,x)")
	if err := build(); err != nil {
		t.Fatal(err)
	}
	first, err := os.Stat(filepath.Join(dest, "first.axi.s"))
	if err != nil || first.ModTime().Equal(old) {
		t.Fatal("failed to publish changed caller", err)
	}
	second, err := os.Stat(filepath.Join(dest, "second.axi.s"))
	if err != nil || !second.ModTime().Equal(old) {
		t.Fatal("rewrote unrelated caller", err)
	}
	library("export fn first(x:u32,y:u32) -> u32\n result = add.wrap(x,y)")
	if err := build(); err == nil {
		t.Fatal("accepted incompatible signature")
	}
	again, err := os.Stat(filepath.Join(dest, "first.axi.s"))
	if err != nil || !again.ModTime().Equal(first.ModTime()) {
		t.Fatal("published rejected update", err)
	}
}

func TestPublishedNativeChoices(t *testing.T) {
	for _, example := range []struct {
		path, recipe string
		bytes        uint64
	}{
		{"runs/axi/runs.axi", "core-62740882260000-runs-1.2.6.12.24.32", 780},
		{"record_sort/axi/sort.axi", "core-8589934583", 857},
		{"histogram/axi/histogram.axi", "core-671088640", 381},
		{"abs_diff_u32/axi/abs_diff.axi", "sse2-negate", 0},
	} {
		path := filepath.Join("../../../benchmarks", example.path)
		name := filepath.Base(path)
		s, err := aim.ReadSnapshot(filepath.Join(filepath.Dir(path), "evolve", name[:len(name)-len(".axi")]+".selection.json"), "")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := compileFile(path, "query", -1, "", s.Scope, &s)
		if err != nil {
			t.Fatal(err)
		}
		var selected axi.Selection
		if err = json.Unmarshal([]byte(raw), &selected); err != nil {
			t.Fatal(err)
		}
		if selected.Recipe != example.recipe || selected.CodeBytes != example.bytes || selected.SnapshotID == "" || selected.Costs.Execution == nil {
			t.Fatalf("incorrect selection %#v", selected)
		}
		if _, err := compileFile(path, "query", -1, "", "wrong", &s); err == nil {
			t.Fatal("accepted mismatched scope")
		}
		asm, err := compileFile(path, "asm", -1, "", s.Scope, &s)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		src, obj := filepath.Join(dir, "record.s"), filepath.Join(dir, "record.o")
		if err = os.WriteFile(src, []byte(asm), 0600); err != nil {
			t.Fatal(err)
		}
		if msg, err := exec.Command("as", "--64", src, "-o", obj).CombinedOutput(); err != nil {
			t.Fatal(err, string(msg))
		}
		query, err := compileFile(obj, "query", -1, "", "", nil)
		if err != nil || query != raw {
			t.Fatal("embedded selection changed", err)
		}
	}
}

func TestProgramProofAndCPU(t *testing.T) {
	path := "../../../benchmarks/filter/axi/filter.axi"
	direct, err := compileFile(path, "proof", -1, "", "", nil)
	var p axi.ProgramProof
	if err != nil || json.Unmarshal([]byte(direct), &p) != nil || len(p.Assumptions) != 2 || p.NumericGuard != "" {
		t.Fatal(direct, err)
	}
	for _, cpu := range []string{"", "avx2"} {
		build := func(emit string) string {
			raw, err := compileFileForCPU(path, emit, -1, "core-4096", "", nil, cpu)
			if err != nil {
				t.Fatal(err)
			}
			return raw
		}
		var proof axi.ProgramProof
		raw := build("proof")
		if err := json.Unmarshal([]byte(raw), &proof); err != nil {
			t.Fatal(err)
		}
		if proof.Equivalence != "unproven" || proof.NumericGuard == "" || len(proof.Assumptions) != 2 ||
			len(proof.Functions) != 1 || proof.Functions[0].ReadOnly[0] != "samples" || proof.Functions[0].Bounds[0].Evidence != "guarded" {
			t.Fatal(raw)
		}
		dir := t.TempDir()
		asm, obj := filepath.Join(dir, "filter.s"), filepath.Join(dir, "filter.o")
		if err := os.WriteFile(asm, []byte(build("asm")), 0600); err != nil {
			t.Fatal(err)
		}
		if msg, err := exec.Command("as", "--64", asm, "-o", obj).CombinedOutput(); err != nil {
			t.Fatal(err, string(msg))
		}
		embedded, err := compileFile(obj, "proof", -1, "", "", nil)
		if err != nil || embedded != raw {
			t.Fatal(embedded, err)
		}
		value := 1.0
		snap := &axi.Snapshot{Target: proof.Target, GraphID: proof.GraphID, Scope: "test", Change: "unit test",
			Trials: []axi.Trial{{Recipe: "core-4096", Implementation: proof.Implementation, Passed: true, Costs: axi.Costs{Execution: &value}}}}
		if _, err := compileFileForCPU(path, "query", -1, "", "test", snap, cpu); err != nil {
			t.Fatal(err)
		}
		other := "avx2"
		if cpu == "avx2" {
			other = ""
		}
		if _, err := compileFileForCPU(path, "query", -1, "", "test", snap, other); err == nil {
			t.Fatal("cross-CPU replay accepted")
		}
	}
}

func TestFilterDecision(t *testing.T) {
	const dir = "../../../benchmarks/filter/axi/"
	s, err := aim.ReadSnapshot(dir+"evolve/filter.selection.json", "avx2")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := compileFileForCPU(dir+"filter.axi", "proof", -1, "", s.Scope, &s, "avx2")
	if err != nil {
		t.Fatal(err)
	}
	var p axi.ProgramProof
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.NumericGuard == "" || p.Equivalence != "unproven" || p.Validation == nil || p.Validation.Checked != 52872 || p.Validation.Mismatches != 0 {
		t.Fatal(raw)
	}
	if _, err := compileFile(dir+"filter.axi", "asm", -1, "", s.Scope, &s); err == nil {
		t.Fatal("default target accepted AVX2 decision")
	}
}

func TestPackedOffsetDecisions(t *testing.T) {
	const dir = "../../../benchmarks/line_index/axi/"
	if _, err := aim.ReadSnapshot(dir+"evolve/lines.selection.json", "unknown"); err == nil {
		t.Fatal("missing target silently fell back to another selection")
	}
	for _, cpu := range []string{"", "avx2"} {
		s, err := aim.ReadSnapshot(dir+"evolve/lines.selection.json", cpu)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := compileFileForCPU(dir+"lines.axi", "proof", -1, "", s.Scope, &s, cpu)
		if err != nil {
			t.Fatal(err)
		}
		var p axi.ProgramProof
		if err := json.Unmarshal([]byte(raw), &p); err != nil {
			t.Fatal(err)
		}
		if p.Implementation != s.Trials[0].Implementation || p.OffsetGuard == "" ||
			p.Equivalence != "unproven" || p.Validation == nil || p.Validation.Checked != 6565 || p.Validation.Mismatches != 0 {
			t.Fatal(raw)
		}
	}
}
