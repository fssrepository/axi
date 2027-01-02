package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/fssrepository/axi/compiler/aim"
)

type buildCosts struct {
	MS          []float64 `json:"ms"`
	CompilePeak float64   `json:"compile_peak_bytes"`
	Peak        float64   `json:"peak_bytes,omitempty"`
}

func median(samples []float64) float64 {
	v := slices.Clone(samples)
	slices.Sort(v)
	return (v[len(v)/2] + v[(len(v)-1)/2]) / 2
}

// A directly forked process can inherit the Go driver's high-water mark.
// Use a small intermediate process only on separate memory passes.
func execute(out *os.File, memory bool, args ...string) float64 {
	const file = "build/peak.rss"
	if memory {
		args = append([]string{"/usr/bin/time", "-o", file, "-f", "%M"}, args...)
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stderr = os.Stderr
	if out != nil {
		cmd.Stdout = out
	}
	check(cmd.Run())
	if !memory {
		return 0
	}
	raw, err := os.ReadFile(file)
	check(err)
	kib, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
	check(err)
	return float64(kib) * 1024
}

func axiArgs(source string, options ...string) []string {
	args := []string{"build/axic"}
	if cpu := os.Getenv("AXI_CPU"); cpu != "" {
		args = append(args, "-cpu", cpu)
	}
	return append(append(args, options...), source)
}

func ccArgs() []string {
	return append([]string{os.Getenv("CC")}, strings.Fields(os.Getenv("FLAGS"))...)
}

func compile(args []string, name string, memory bool) (float64, float64) {
	obj, asm := "build/"+name+".o", "build/"+name+".s"
	start := time.Now()
	var peak float64
	if args[0] == "build/axic" {
		f, err := os.Create(asm)
		check(err)
		peak = execute(f, memory, args...)
		check(f.Close())
		peak = max(peak, execute(nil, memory, "as", "--64", asm, "-o", obj))
	} else {
		peak = execute(nil, memory, append(args, "-o", obj)...)
	}
	return float64(time.Since(start)) / 1e6, peak
}

func compareBuilds(source, snapshot string) {
	s, err := aim.ReadSnapshot(snapshot, os.Getenv("AXI_CPU"))
	check(err)
	cc := slices.DeleteFunc(ccArgs(), func(flag string) bool { return flag == "-fopenmp" })
	names := []string{"C", "Direct", "Replay"}
	commands := [][]string{
		append(cc, "-c", "c/"+strings.TrimSuffix(filepath.Base(source), ".axi")+".c"),
		axiArgs(source), axiArgs(source, "-scope", s.Scope, "-snapshot", snapshot),
	}
	results := map[string]buildCosts{}
	for t := 0; t <= 12; t++ {
		for j := range names {
			i := (t + j) % len(names)
			name := names[i]
			ms, _ := compile(commands[i], "compile-"+name, false)
			if t != 0 {
				r := results[name]
				r.MS = append(r.MS, ms)

				results[name] = r
			}
		}
	}
	for i, name := range names {
		r := results[name]
		_, r.CompilePeak = compile(commands[i], "compile-"+name, true)
		results[name] = r
		fmt.Printf("%s %.3f ms (%.3f to %.3f), peak %.2f MiB\n", name, median(r.MS), slices.Min(r.MS), slices.Max(r.MS), r.CompilePeak/1048576)
	}
	save("build/compile-times.json", results)
}

func compileControls() []string {
	files, err := filepath.Glob("c/*.c")
	check(err)
	var objects []string
	for _, file := range append(files, "check.c") {
		obj := "build/cost-" + filepath.Base(file) + ".o"
		execute(nil, false, append(ccArgs(), "-c", file, "-o", obj)...)
		objects = append(objects, obj)
	}
	return objects
}

func measure(source, recipe string, objects []string) buildCosts {
	var r buildCosts
	args := axiArgs(source, "-recipe", recipe)
	for i := 0; i <= 5; i++ {
		ms, rss := compile(args, "cost", i == 0)
		if i > 0 {
			r.MS = append(r.MS, ms)
		} else {
			r.CompilePeak = rss
		}
	}
	execute(nil, false, append(append(ccArgs(), objects...), "build/cost.o", "-o", "build/cost-run")...)
	// This includes the fixtures and C references inside the correctness runner.
	r.Peak = execute(nil, true, "build/cost-run")
	return r
}
