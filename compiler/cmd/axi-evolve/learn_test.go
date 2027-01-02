package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/program"
)

func TestLearnReplaysDonorAndMergesTargets(t *testing.T) {
	index := filepath.Join(t.TempDir(), "evolve", "operations.json")
	for _, tc := range []struct{ dir, name, entry, cpu string }{
		{"record_sort", "sort", "stable_sort", ""},
		{"runs", "runs", "longest", "avx2"},
		{"runs", "runs", "longest", ""},
		{"record_sort", "sort", "stable_sort", ""},
	} {
		t.Setenv("AXI_CPU", tc.cpu)
		dir := "../../../benchmarks/" + tc.dir + "/axi/"
		if err := learn(dir+tc.name+".axi", tc.entry, dir+"evolve/"+tc.name+".selection.json", index); err != nil {
			t.Fatal(err)
		}
	}
	k, err := program.ReadKnowledge(index)
	if err != nil || len(k.Operations) != 3 {
		t.Fatal(k, err)
	}
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	const dir = "../../../benchmarks/record_sort/axi/"
	const source = dir + "sort.axi"
	const selection = dir + "evolve/sort.selection.json"
	if err := learn(dir+"../transfer/queue.axi", "dispatch", selection, index); err == nil {
		t.Fatal("accepted mismatched graph")
	}
	s, err := aim.ReadSnapshot(selection, "")
	if err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(t.TempDir(), "stale.json")
	for i := range s.Trials {
		if s.Trials[i].Recipe != "core-0" {
			s.Trials[i].Implementation = "invalid"
		}
	}
	save(bad, s)
	if err := learn(source, "stable_sort", bad, index); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(index)
	if err != nil || string(before) != string(after) {
		t.Fatal("bad evidence changed knowledge", err)
	}
}
