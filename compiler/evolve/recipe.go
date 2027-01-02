package evolve

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"
)

// Recipe keeps the old rule bits stable. A generated run plan describes
// branch points, independent of the surrounding instruction choices.
type Recipe struct {
	Mask int
	Runs RunPlan
}

// A plan includes the initial single matches and ends at 32. Every
// intermediate length is optional. Only validated plans reach emission.
type RunPlan struct{ steps uint32 }

func NewRunPlan(levels []int) (RunPlan, error) {
	var plan RunPlan
	prev := 0
	for _, n := range levels {
		if n <= prev || n > 32 {
			return RunPlan{}, fmt.Errorf("run lengths must increase within 1..32")
		}
		plan.steps |= 1 << (n - 1)
		prev = n
	}
	if plan.steps&1 == 0 || prev != 32 {
		return RunPlan{}, fmt.Errorf("run plan must start at 1 and end at 32")
	}
	return plan, nil
}

func (p RunPlan) Levels() []int {
	var levels []int
	for n := 1; n <= 32; n++ {
		if p.steps&(1<<(n-1)) != 0 {
			levels = append(levels, n)
		}
	}
	return levels
}

const runPrefix = "runs-"

func (p RunPlan) String() string {
	if p.steps == 0 {
		return ""
	}
	var parts []string
	for _, n := range p.Levels() {
		parts = append(parts, strconv.Itoa(n))
	}
	return runPrefix + strings.Join(parts, ".")
}

func parseRunPlan(text string) (RunPlan, error) {
	var levels []int
	for _, step := range strings.Split(strings.TrimPrefix(text, runPrefix), ".") {
		n, err := strconv.Atoi(step)
		if err != nil {
			return RunPlan{}, err
		}
		levels = append(levels, n)
	}
	p, err := NewRunPlan(levels)
	if err != nil || p.String() != text {
		return RunPlan{}, fmt.Errorf("invalid run plan %q", text)
	}
	return p, nil
}

func (r Recipe) String() string {
	name := "core-" + strconv.Itoa(r.Mask)
	if r.Runs.steps != 0 {
		name += "-" + r.Runs.String()
	}
	return name
}

func ParseRecipe(name string) (Recipe, error) {
	id, steps, hasPlan := strings.Cut(strings.TrimPrefix(name, "core-"), "-")
	mask, err := strconv.Atoi(id)
	r := Recipe{Mask: mask}
	if err == nil && hasPlan {
		r.Runs, err = parseRunPlan(steps)
	}
	if err != nil || mask < 0 || mask >= VariantCount || r.String() != name || hasPlan && mask&runStrategies != 0 {
		return Recipe{}, fmt.Errorf("invalid program recipe %q", name)
	}
	return r, nil
}

// A generated strategy replaces exactly one family of mutually exclusive
// reductions. Independent choices such as direct output remain available.
var runStrategies = func() int {
	mask := 0
	for i, r := range rules {
		switch r.name {
		case "register-runs", "packed-runs", "wide-runs", "staged-runs", "stride-runs", "doubling-runs",
			"paired-runs", "edge-runs", "triple-runs", "tiered-runs", "narrow-runs", "probe-runs", "quad-runs":
			mask |= 1 << i
		}
	}
	return mask
}()

func (r Recipe) WithPlan(p RunPlan) Recipe {
	if p.steps != 0 {
		r.Mask &^= runStrategies
	}
	r.Runs = p
	return r
}

// Compare orders built-in recipes first, then plans by checkpoint set.
func (r Recipe) Compare(other Recipe) int {
	if r.Runs != other.Runs {
		return cmp.Compare(r.Runs.steps, other.Runs.steps)
	}
	return cmp.Compare(r.Mask, other.Mask)
}
