package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	axi "github.com/fssrepository/axi/compiler"
)

func TestTaskCosts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	s := axi.Snapshot{Scope: "filter", GraphID: "graph", Trials: make([]axi.Trial, 2)}
	if err := profile(&s, "machine", ""); err != nil || s.Profile.Weights.Context != nil || s.Trials[0].Costs.Tokens != nil {
		t.Fatal(err)
	}
	usage := `{"scope":"filter","graph_id":"graph","model":"test","tokenizer":"fixture","calls":[
 {"input_tokens":40,"output_tokens":10,"peak_context_tokens":50},
 {"input_tokens":80,"output_tokens":10,"peak_context_tokens":90}]}`
	put := func(raw string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put(usage)
	if profile(&s, "task", "") == nil || profile(&s, "machine", path) == nil {
		t.Fatal("missing or ignored AI usage")
	}
	if err := profile(&s, "task", path); err != nil {
		t.Fatal(err)
	}
	for _, t1 := range s.Trials {
		if *t1.Costs.Tokens != 140 || *t1.Costs.Context != 90 || s.Profile.Tokenizer != "fixture" {
			t.Fatal(t1)
		}
	}
	for _, change := range [][2]string{{"graph\"", "stale\""}, {"filter", "other"}, {"fixture", " "}, {"40", "-1"}, {"40", "null"}, {"40", "true"}, {"40", "0.1"}} {
		put(strings.Replace(usage, change[0], change[1], 1))
		if profile(&s, "task", path) == nil {
			t.Fatal("invalid usage accepted", change)
		}
	}
}

func TestUniqueImplementations(t *testing.T) {
	for _, tc := range []struct {
		source, cpu string
		count       int
	}{
		{"filter/axi/filter", "", 16},
		{"filter/axi/filter", "avx2", 24},
		{"line_index/axi/lines", "", 1024},
	} {
		path := "../../../benchmarks/" + tc.source + ".axi"
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src, _, err = axi.ProgramSource(path, src)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, v := range enumerate(prepareSearch(src, tc.cpu)) {
			if v.Implementation == "" {
				t.Fatal("missing implementation")
			}
			if seen[v.Implementation] {
				t.Fatal("duplicate implementation", v.Recipe)
			}
			seen[v.Implementation] = true
		}
		if len(seen) != tc.count {
			t.Fatalf("%s %s: got %d variants", tc.source, tc.cpu, len(seen))
		}
	}
}
