package main

import (
	"slices"

	"github.com/fssrepository/axi/compiler/evolve"
)

// Start only from a reduction actually emitted for a checked loop.
// Neighbours move a branch, fuse consecutive probes or split a gap.
// A generated leader becomes the next parent just like a built-in one.
func runNeighbours(parent evolve.Recipe, applied []string) []evolve.Recipe {
	var levels []int
	for _, name := range applied {
		if parent.Runs != (evolve.RunPlan{}) && name == parent.Runs.String() {
			levels = parent.Runs.Levels()
			break
		}
		if levels = evolve.RunLevels(name); levels != nil {
			break
		}
	}
	var out []evolve.Recipe
	add := func(steps []int) {
		plan, err := evolve.NewRunPlan(steps)
		check(err)
		out = append(out, parent.WithPlan(plan))
	}
	for i := 1; i < len(levels); i++ {
		prev, n := levels[i-1], levels[i]
		if n-prev > 1 {
			add(slices.Insert(slices.Clone(levels), i, (prev+n)/2))
		}
		if i == len(levels)-1 {
			break
		}
		add(slices.Delete(slices.Clone(levels), i, i+1))
		for _, x := range []int{n - 1, n + 1} {
			if prev < x && x < levels[i+1] {
				add(slices.Replace(slices.Clone(levels), i, i+1, x))
			}
		}
	}
	return out
}
