package main

import (
	"fmt"
	"slices"
	"strings"

	axi "github.com/fssrepository/axi/compiler"
	"github.com/fssrepository/axi/compiler/evolve"
	"github.com/fssrepository/axi/compiler/program"
)

type foreignHistory struct {
	Leaders  map[string]bool
	Explored map[string]bool
}

type round struct {
	Parents []string `json:"parents,omitempty"`
	New     []string `json:"new,omitempty"`
	Reused  int      `json:"reused"`
	Leaders []string `json:"leaders"`
}

// Start with isolated effects and one combined probe for interacting rules.
// Carry matching history into the ranking even when the new path would
// never have reached that implementation on its own.
func guided(base program.Prepared, history map[string]axi.Trial, rank func([]variant) []axi.Trial, foreign foreignHistory) []round {
	pending := []evolve.Recipe{{}, {Mask: evolve.VariantCount - 1}}
	for bit := 1; bit < evolve.VariantCount; bit <<= 1 {
		pending = append(pending, evolve.Recipe{Mask: bit})
	}
	// A previous leader is a starting point, never a foreign timing.
	for recipe, leader := range foreign.Leaders {
		key, err := evolve.ParseRecipe(recipe)
		if leader && err == nil {
			pending = append(pending, key)
		}
	}
	historical := map[evolve.Recipe]bool{}
	for _, t := range history {
		key, err := evolve.ParseRecipe(t.Recipe)
		if err == nil {
			historical[key] = true
		}
	}
	for _, key := range pending {
		delete(historical, key)
	}
	for key := range historical {
		pending = append(pending, key)
	}
	tried := map[evolve.Recipe]bool{}
	seen := map[string]bool{}
	applied := map[string][]string{}
	generated := map[string]bool{}
	var trace []round
	var parents []string
	for {
		slices.SortFunc(pending, evolve.Recipe.Compare)
		keys := slices.DeleteFunc(slices.Compact(pending), func(key evolve.Recipe) bool { return tried[key] })
		r := round{Parents: parents}
		var batch []variant
		for _, v := range buildRecipes(base, keys) {
			_, known := history[v.Implementation]
			if historical[v.key] && !known {
				continue // A changed recipe needs to earn its way back into the search.
			}
			tried[v.key] = true
			// Skip another host's explored implementations except the reference
			// and its leaders. A change to generated code earns a fresh trial.
			if foreign.Explored[v.Implementation] && !known && v.key != (evolve.Recipe{}) && !foreign.Leaders[v.Recipe] {
				continue
			}
			if seen[v.Implementation] {
				continue
			}
			seen[v.Implementation] = true
			applied[v.Recipe] = v.Rules
			if v.key.Runs != (evolve.RunPlan{}) {
				generated[v.Recipe] = true
			}
			batch = append(batch, v)
			if known {
				r.Reused++
			} else {
				r.New = append(r.New, v.Recipe)
			}
		}
		historical = nil
		if len(batch) == 0 {
			return trace
		}
		ordered := rank(batch)
		if len(ordered) == 0 {
			check(fmt.Errorf("no eligible implementations"))
		}
		// Expand both leaders. One can improve even when the other stalls.
		pending = nil
		leaders := ordered[:min(2, len(ordered))]
		// If both leaders are fixed strategies, also develop the best
		// synthesized plan. This only changes proposals, never selection.
		if len(generated) > 0 {
			for i, t := range ordered {
				if generated[t.Recipe] {
					if i >= len(leaders) {
						leaders = append(slices.Clone(leaders), t)
					}
					break
				}
			}
		}
		var first evolve.Recipe
		for i, t := range leaders {
			r.Leaders = append(r.Leaders, t.Recipe)
			key, err := evolve.ParseRecipe(t.Recipe)
			check(err)
			if i == 0 {
				first = key
			} else {
				// Try the shared rules alone and the two sets together.
				common := evolve.Recipe{Mask: first.Mask & key.Mask}
				union := evolve.Recipe{Mask: first.Mask | key.Mask}
				pending = append(pending, common.WithPlan(first.Runs), union.WithPlan(key.Runs))
				if first.Runs != key.Runs {
					pending = append(pending, common.WithPlan(key.Runs), union.WithPlan(first.Runs))
				}
			}
			for bit := 1; bit < evolve.VariantCount; bit <<= 1 {
				child := evolve.Recipe{Mask: key.Mask ^ bit}
				pending = append(pending, child.WithPlan(key.Runs))
			}
			pending = append(pending, runNeighbours(key, applied[t.Recipe])...)
		}
		parents = r.Leaders
		trace = append(trace, r)
		fmt.Printf("Round %d: %d new, %d reused, leaders %s\n", len(trace), len(r.New), r.Reused, strings.Join(parents, ", "))
	}
}
