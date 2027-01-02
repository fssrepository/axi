// Run from the compiler module through make evolve. The input and C oracle
// belong to this benchmark. The compiler owns transformations and selection.
package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"

	axi "github.com/fssrepository/axi/compiler"
	"github.com/fssrepository/axi/compiler/evolve"
	"github.com/fssrepository/axi/compiler/program"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}

type searchPlan struct {
	Profiles []string
	Mode     string
	Snapshot axi.Snapshot
	History  map[string]axi.Trial
	Foreign  foreignHistory
	Method   string
	Checked  uint64
	CostDir  string `json:"cost_dir"`
}

type candidate struct {
	axi.Trial
	Rules   []string  `json:"rules"`
	Samples []float64 `json:"samples,omitempty"`
	Reason  string    `json:"reason,omitempty"`
}

func search(args []string) {
	var plan searchPlan
	check(read("build/known.json", &plan))
	source, entry := args[0], args[1]
	src, err := os.ReadFile(source)
	check(err)
	src, _, err = axi.ProgramSource(source, src)
	check(err)
	base := prepareSearch(src, os.Getenv("AXI_CPU"))
	manifest := map[string]*candidate{}
	run := func(variants []variant) {
		benchmark(variants, entry, args[2:], plan, manifest)
	}
	switch plan.Mode {
	case "full":
		run(withPriorPlans(base, enumerate(base), plan.History))
	case "guided":
		trace := guided(base, plan.History, func(batch []variant) []axi.Trial {
			run(batch)
			for _, v := range batch {
				if t := manifest[v.Recipe].Trial; t.Passed {
					plan.Snapshot.Trials = append(plan.Snapshot.Trials, t)
				}
			}
			ordered, fresh, err := evaluate(&plan.Snapshot, base, source, plan.CostDir)
			check(err)
			if fresh > 0 {
				fmt.Printf("Measured build and memory costs for %d implementations\n", fresh)
			}
			return ordered
		}, plan.Foreign)
		save("build/search-trace.json", trace)
	default:
		check(fmt.Errorf("unknown search mode %q", plan.Mode))
	}
	save("build/candidates.json", manifest)
}

func benchmark(variants []variant, entry string, controls []string, plan searchPlan, manifest map[string]*candidate) {
	fresh := 0
	var code, header, rows strings.Builder
	// Keep the C harness index small as recipe masks gain more bits.
	for ordinal, p := range variants {
		trial, known := plan.History[p.Implementation]
		trial.Recipe, trial.Implementation = p.Recipe, p.Implementation
		manifest[p.Recipe] = &candidate{Trial: trial, Rules: p.Rules}
		if known {
			if trial.Passed {
				for _, profile := range plan.Profiles {
					if !(trial.ControlRatios[profile] > 0) {
						check(fmt.Errorf("missing control ratio for %s in %s", profile, trial.Recipe))
					}
				}
			}
			continue
		}
		fresh++
		prefix := fmt.Sprintf("trial%d_", ordinal)
		names := []string{".Lcore", ".L" + prefix}
		for _, fn := range p.Functions {
			old, next := fn.Name, prefix+fn.Name
			names = append(names, ".globl "+old+"\n", ".globl "+next+"\n",
				".type "+old+",", ".type "+next+",",
				"\n"+old+":", "\n"+next+":",
				"call "+old+"\n", "call "+next+"\n",
				"leaq "+old+"(%rip)", "leaq "+next+"(%rip)",
				".size "+old+", .-"+old+"\n", ".size "+next+", .-"+next+"\n")
		}
		rename := strings.NewReplacer(names...)
		code.WriteString(".text\n.balign 64\n")
		code.WriteString(rename.Replace(p.Code))
		fmt.Fprintf(&header, "extern scan %s;\n", prefix+entry)
		fmt.Fprintf(&rows, "{%d,%s},\n", ordinal, prefix+entry)
	}
	if fresh > 0 {
		fmt.Fprintf(&header, "#define AXI_EXPECTED_CHECKS %dULL\n", plan.Checked)
		header.WriteString("static const struct {int id;scan *fn;} candidates[]={\n" + rows.String() + "};\n")
		check(os.WriteFile("build/variants.s", []byte(code.String()), 0644))
		check(os.WriteFile("build/variants.h", []byte(header.String()), 0644))
		args := append(strings.Fields(os.Getenv("FLAGS")), "-DSEARCH", "build/variants.s", "check.c")
		args = append(args, controls...)
		args = append(args, "-o", "build/search")
		cmd := exec.Command(os.Getenv("CC"), args...)
		cmd.Stderr = os.Stderr
		check(cmd.Run())
		binary, err := elf.Open("build/search")
		check(err)
		symbols, err := binary.Symbols()
		check(err)
		binary.Close()
		sizes := map[int]uint64{}
		for _, symbol := range symbols {
			var id int
			if n, _ := fmt.Sscanf(symbol.Name, "trial%d_", &id); n == 1 && elf.ST_TYPE(symbol.Info) == elf.STT_FUNC {
				sizes[id] += symbol.Size
			}
		}
		cmd = exec.Command("build/search")
		cmd.Stderr = os.Stderr
		raw, err := cmd.Output()
		check(err)
		check(os.WriteFile("build/samples.txt", raw, 0644))
		results, err := readTimings(raw, plan.Profiles, len(variants))
		check(err)
		for index, result := range results {
			c := manifest[variants[index].Recipe]
			c.Samples, c.ControlRatios = result.times, result.ratios
		}
		for ordinal, v := range variants {
			if _, known := plan.History[v.Implementation]; known {
				continue
			}
			c := manifest[v.Recipe]
			if len(c.Samples) == 0 {
				c.Reason = "C differential check failed"
				continue
			}
			c.CodeBytes = sizes[ordinal]
			if c.CodeBytes == 0 {
				check(fmt.Errorf("no code size for %s", c.Recipe))
			}
			c.Passed = true
			c.Costs.Execution = number(median(c.Samples))
			c.Validation = &axi.Validation{Method: plan.Method, Checked: plan.Checked}
		}
	}
}

type variant struct {
	key evolve.Recipe
	axi.ProgramArtifact
}

// Extend distinct results in mask order. Keep the lowest mask regardless
// of worker completion. A rule with no effect on a prefix cannot change
// the later alternatives for that prefix.
func enumerate(base program.Prepared) []variant {
	variants := buildMasks(base, []int{0})
	seen := map[string]bool{variants[0].Implementation: true}
	for bit := 1; bit < evolve.VariantCount; bit *= 2 {
		masks := make([]int, len(variants))
		for i, v := range variants {
			masks[i] = v.key.Mask | bit
		}
		next := buildMasks(base, masks)
		for _, v := range next {
			if !seen[v.Implementation] {
				seen[v.Implementation] = true
				variants = append(variants, v)
			}
		}
	}
	return variants
}

// Full mode enumerates fixed rule combinations. Carry over matching
// generated trials as well so publishing the result retains their evidence.
func withPriorPlans(base program.Prepared, fixed []variant, history map[string]axi.Trial) []variant {
	var keys []evolve.Recipe
	for _, t := range history {
		key, err := evolve.ParseRecipe(t.Recipe)
		if err == nil && key.Runs != (evolve.RunPlan{}) {
			keys = append(keys, key)
		}
	}
	if len(keys) == 0 {
		return fixed
	}
	slices.SortFunc(keys, evolve.Recipe.Compare)
	seen := map[string]bool{}
	for _, v := range fixed {
		seen[v.Implementation] = true
	}
	for _, v := range buildRecipes(base, slices.Compact(keys)) {
		if _, known := history[v.Implementation]; known && !seen[v.Implementation] {
			fixed = append(fixed, v)
			seen[v.Implementation] = true
		}
	}
	return fixed
}

func prepareSearch(src []byte, cpu string) program.Prepared {
	base, err := program.Prepare(src, cpu)
	check(err)
	return base
}

func buildMasks(base program.Prepared, masks []int) []variant {
	keys := make([]evolve.Recipe, len(masks))
	for i, m := range masks {
		keys[i].Mask = m
	}
	return buildRecipes(base, keys)
}

func buildRecipes(base program.Prepared, keys []evolve.Recipe) []variant {
	out := make([]variant, len(keys))
	var wg sync.WaitGroup
	workers := min(len(keys), runtime.GOMAXPROCS(0))
	wg.Add(workers)
	for worker := range workers {
		go func() {
			defer wg.Done()
			for i := worker; i < len(keys); i += workers {
				id := keys[i]
				p, err := base.Build(id.String(), "", nil)
				check(err)
				out[i] = variant{id, p}
			}
		}()
	}
	wg.Wait()
	return out
}
