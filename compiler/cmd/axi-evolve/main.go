// Command axi-evolve runs the offline program experiments. Normal builds
// and snapshot replay use axic alone.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	axi "github.com/fssrepository/axi/compiler"
	"github.com/fssrepository/axi/compiler/program"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "axi-evolve:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) >= 3 {
		switch args[0] {
		case "learn":
			if len(args) == 5 {
				return learn(args[1], args[2], args[3], args[4])
			}
		case "search":
			search(args[1:])
			return nil
		case "compile-times":
			compareBuilds(args[1], args[2])
			return nil
		case "rank":
			return rank(args[1], args[2])
		}
	}
	return fmt.Errorf("expected learn SOURCE ENTRY SELECTION INDEX, search SOURCE ENTRY [CONTROLS...], rank SOURCE CACHE or compile-times SOURCE SNAPSHOT")
}

func read(path string, value any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, value)
}

func save(path string, value any) {
	data, err := json.MarshalIndent(value, "", "  ")
	check(err)
	check(os.WriteFile(path+".tmp", append(data, '\n'), 0644))
	check(os.Rename(path+".tmp", path))
}

func number(n float64) *float64 { return &n }

type taskUsage struct {
	GraphID   string `json:"graph_id"`
	Scope     string `json:"scope"`
	Model     string `json:"model"`
	Tokenizer string `json:"tokenizer"`
	Calls     []struct {
		Input  *uint64 `json:"input_tokens"`
		Output *uint64 `json:"output_tokens"`
		Peak   *uint64 `json:"peak_context_tokens"`
	} `json:"calls"`
}

// Every implementation shares its source's observed authoring costs.
// Keep those out of the cache of native measurements.
func profile(s *axi.Snapshot, name, path string) error {
	p := &axi.Profile{ID: name + "/v2", Reference: "core-0", Weights: axi.Costs{
		Execution: number(.8), Compilation: number(.1), CompileMemory: number(.05), Memory: number(.05),
	}}
	if name == "machine" && path == "" {
		s.Profile = p
		return nil
	}
	if name != "task" || path == "" {
		return fmt.Errorf("use machine without AI_USAGE or task with measured AI_USAGE")
	}
	var usage taskUsage
	if err := read(path, &usage); err != nil {
		return err
	}
	if usage.GraphID != s.GraphID || usage.Scope != s.Scope {
		return fmt.Errorf("AI usage belongs to a different source or scope")
	}
	if strings.TrimSpace(usage.Model) == "" || strings.TrimSpace(usage.Tokenizer) == "" {
		return fmt.Errorf("missing model or tokenizer")
	}
	var tokens, peak float64
	for _, call := range usage.Calls {
		if call.Input == nil || call.Output == nil || call.Peak == nil {
			return fmt.Errorf("missing AI call counters")
		}
		tokens += float64(*call.Input) + float64(*call.Output)
		peak = max(peak, float64(*call.Peak))
	}
	if tokens == 0 || peak == 0 || tokens > 1<<53 || peak > 1<<53 {
		return fmt.Errorf("task profile requires positive representable reference costs")
	}
	p.Model, p.Tokenizer = usage.Model, usage.Tokenizer
	p.Weights.Execution, p.Weights.Tokens, p.Weights.Context = number(.7), number(.05), number(.05)
	for i := range s.Trials {
		s.Trials[i].Costs.Tokens, s.Trials[i].Costs.Context = &tokens, &peak
	}
	s.Profile = p
	return nil
}

func rank(source, folder string) error {
	var s axi.Snapshot
	if err := read("build/all.json", &s); err != nil {
		return err
	}
	src, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	src, _, err = axi.ProgramSource(source, src)
	if err != nil {
		return err
	}
	base, err := program.Prepare(src, os.Getenv("AXI_CPU"))
	if err != nil {
		return err
	}
	ordered, fresh, err := evaluate(&s, base, source, folder)
	if err != nil {
		return err
	}
	// Preserve the full evidence and keep the remaining qualified recipes
	// in cost order for offline replay if the compact shortlist runs out.
	var order []string
	for _, trial := range ordered {
		if len(trial.ControlRatios) == 0 || worstRatio(trial) >= 1 {
			break
		}
		if trial.Recipe != s.Profile.Reference {
			order = append(order, trial.Recipe)
		}
	}
	save("build/all.json", struct {
		axi.Snapshot
		Order []string `json:"finalist_order,omitempty"`
	}{s, order})
	fmt.Printf("Final ranking, build and memory measurements: %d new, %d reused\n", fresh, len(s.Trials)-fresh)
	if len(ordered) == 0 {
		return fmt.Errorf("no eligible implementations")
	}
	s.Trials = ordered
	fmt.Printf("%s selected %s from %d eligible implementations\n", s.Profile.ID, ordered[0].Recipe, len(s.Trials))
	limit := min(4, len(ordered))
	if len(ordered[0].ControlRatios) > 0 {
		limit = 1
		for limit < min(4, len(ordered)) && worstRatio(ordered[limit]) < 1 {
			limit++
		}
		fmt.Printf("Worst training time vs fastest control: %+.1f%%\n", 100*(worstRatio(ordered[0])-1))
	}
	finalists := slices.Clone(ordered[:limit])
	for _, t := range ordered[limit:] {
		if t.Recipe == s.Profile.Reference {
			finalists = append(finalists, t)
			break
		}
	}
	s.Trials = finalists
	save("build/next.json", s)
	return nil
}

// Use the compiler's replay policy for every search round and final selection.
func evaluate(s *axi.Snapshot, base program.Prepared, source, folder string) ([]axi.Trial, int, error) {
	if err := profile(s, os.Getenv("COST_PROFILE"), os.Getenv("AI_USAGE")); err != nil {
		return nil, 0, err
	}
	if err := os.MkdirAll(folder, 0755); err != nil {
		return nil, 0, err
	}
	var objects []string
	fresh := 0
	for i := range s.Trials {
		trial := &s.Trials[i]
		// A matching info file carries validated medians, without raw timing samples.
		c := trial.Costs
		if c.Compilation != nil && *c.Compilation > 0 && c.CompileMemory != nil && *c.CompileMemory > 0 && c.Memory != nil && *c.Memory > 0 {
			continue
		}
		path := filepath.Join(folder, trial.Implementation+".json")
		var costs buildCosts
		if err := read(path, &costs); os.IsNotExist(err) {
			if objects == nil {
				objects = compileControls()
			}
			costs = measure(source, trial.Recipe, objects)
			save(path, costs)
			fresh++
		} else if err != nil {
			return nil, 0, err
		}
		if len(costs.MS) != 5 || costs.CompilePeak <= 0 || costs.Peak <= 0 {
			return nil, 0, fmt.Errorf("incomplete measurements for %s", trial.Recipe)
		}
		trial.Costs.Compilation = number(median(costs.MS))
		trial.Costs.CompileMemory, trial.Costs.Memory = number(costs.CompilePeak), number(costs.Peak)
	}
	// Score the full set before compacting it. A time-only shortlist could
	// discard the best implementation under the requested profile.
	a, err := base.Build("", s.Scope, s)
	if err != nil {
		return nil, 0, err
	}
	scores := map[string]float64{}
	for _, c := range a.Candidates {
		if c.Score != nil {
			scores[c.Recipe] = *c.Score
		}
	}
	ordered := slices.DeleteFunc(slices.Clone(s.Trials), func(t axi.Trial) bool { _, ok := scores[t.Recipe]; return !ok })
	slices.SortFunc(ordered, func(x, y axi.Trial) int {
		if scores[x.Recipe] < scores[y.Recipe] {
			return -1
		}
		if scores[x.Recipe] > scores[y.Recipe] {
			return 1
		}
		return strings.Compare(x.Recipe, y.Recipe)
	})
	return screenControls(ordered), fresh, nil
}
