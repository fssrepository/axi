package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
)

func TestProjectKnowledgeForStandaloneAndAssembly(t *testing.T) {
	t.Setenv("AXI_KNOWLEDGE", "")
	t.Setenv("PATH", "")
	dir := t.TempDir()
	src, err := os.ReadFile("../../../benchmarks/record_sort/transfer/queue.axi")
	if err != nil {
		t.Fatal(err)
	}
	src = append(src, []byte(`
fn main()->i32 {
 var q:[64]Ticket
 for i:=u64(0);i<len(q);i++ {
  q[i].sequence=u32(i)
  q[i].priority=i32(i%2)
 }
 dispatch(q)
 if q[31].sequence!=62 || q[32].sequence!=1 {return 1}
 return 0
}`)...)
	file := filepath.Join(dir, "src", "app.axi")
	if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, src, 0644); err != nil {
		t.Fatal(err)
	}
	query := func(path string) aim.Selection {
		t.Helper()
		raw, err := compileFile(path, "query", -1, "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		var a aim.Selection
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := query(file); a.Recipe != "core-0" {
		t.Fatal(a)
	}
	book, err := os.ReadFile("../../../evolve/operations.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "evolve"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "evolve", "operations.json"), book, 0644); err != nil {
		t.Fatal(err)
	}
	a := query(file)
	out := filepath.Join(dir, "app")
	if err := buildExecutable(file, out, "", ""); err != nil {
		t.Fatal(err)
	}
	b := query(out)
	if len(a.Reused) != 1 || len(b.Reused) != 1 || a.GraphID != b.GraphID || a.Recipe != b.Recipe || a.Implementation == b.Implementation || a.Target == b.Target {
		t.Fatal(a, b)
	}
	if err := exec.Command(out).Run(); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "src", ".git"), 0755); err != nil {
		t.Fatal(err)
	}
	if a := query(file); a.Recipe != "core-0" {
		t.Fatal("crossed repository boundary", a)
	}
}
