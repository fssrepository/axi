package evolve

import "strings"

// Version the semantic contracts separately from the whole-program graph.
// The emitters check the layout, predicate, live state and runtime guards.
const (
	StableSort = "stable-ascending-i32/record16/v1"
	LongestRun = "first-longest-ge-i32/v1"
)

// Project only the rules owned by one operation. In particular a winning
// program's global folds and external library calls cannot leak into a caller.
func OperationRules(operation string, names []string) ([]string, Recipe) {
	var projected []string
	var recipe Recipe
	for _, name := range names {
		switch operation {
		case StableSort:
			if name != "paired-window-sort" && name != "window-counting-sort" && name != "stable-counting-sort" {
				continue
			}
		case LongestRun:
			if strings.HasPrefix(name, runPrefix) {
				plan, err := parseRunPlan(name)
				if err != nil || recipe.Runs.steps != 0 {
					return nil, Recipe{}
				}
				recipe.Runs = plan
				projected = append(projected, name)
				continue
			}
			if !strings.HasSuffix(name, "-runs") && name != "direct-run-output" {
				continue
			}
		default:
			continue
		}
		for i, rule := range rules {
			if rule.name == name {
				projected = append(projected, name)
				recipe.Mask |= 1 << i
				break
			}
		}
	}
	if recipe.Runs.steps != 0 && recipe.Mask&runStrategies != 0 {
		return nil, Recipe{}
	}
	return projected, recipe
}
