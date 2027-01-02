package aim

import (
	"fmt"
	"math"
)

// Profile compares costs within a single snapshot. Units are the same as
// Costs. A hard memory limit is enforced before estimating any benefit.
type Profile struct {
	ID        string   `json:"id,omitempty"`
	Model     string   `json:"model,omitempty"`
	Tokenizer string   `json:"tokenizer,omitempty"`
	Reference string   `json:"reference"`
	Weights   Costs    `json:"weights"`
	MaxBytes  *float64 `json:"max_peak_bytes,omitempty"`
}

type Assessment struct {
	Projected *Projection `json:"projected,omitempty"`
	Trial
	Rejected string   `json:"rejected,omitempty"`
	Score    *float64 `json:"score,omitempty"`
}

type Decision struct {
	Usage      *Usage       `json:"usage,omitempty"`
	Policy     string       `json:"policy"`
	Profile    *Profile     `json:"profile,omitempty"`
	Parent     string       `json:"parent,omitempty"`
	Change     string       `json:"change,omitempty"`
	Candidates []Assessment `json:"-"`
}

type metric struct {
	name  string
	value *float64
}

// The same order is used for validation and summation on every build.
func (c Costs) metrics() []metric {
	return []metric{
		{"ns_per_element", c.Execution}, {"compile_ms", c.Compilation},
		{"peak_bytes", c.Memory}, {"compile_peak_bytes", c.CompileMemory}, {"ai_tokens", c.Tokens},
		{"peak_context_tokens", c.Context},
	}
}

func invalid(x float64) bool {
	return x < 0 || math.IsNaN(x) || math.IsInf(x, 0)
}

func (p *Profile) validate() error {
	if p == nil {
		return nil
	}
	total := 0.0
	for _, w := range p.Weights.metrics() {
		if w.value != nil {
			if invalid(*w.value) {
				return fmt.Errorf("invalid weight for %s", w.name)
			}
			total += *w.value
		}
	}
	if p.Reference == "" || math.Abs(total-1) > 1e-9 {
		return fmt.Errorf("weighted ratios require a reference and weights summing to one")
	}
	if p.MaxBytes != nil && invalid(*p.MaxBytes) {
		return fmt.Errorf("invalid memory limit")
	}
	return nil
}

func (p *Profile) reject(c Costs) string {
	for _, m := range c.metrics() {
		if m.value != nil && invalid(*m.value) {
			return "invalid " + m.name
		}
	}
	if c.Execution != nil && *c.Execution == 0 {
		return "invalid ns_per_element"
	}
	if p == nil {
		if c.Execution == nil {
			return "missing ns_per_element"
		}
		return ""
	}
	if p.MaxBytes != nil && (c.Memory == nil || *c.Memory > *p.MaxBytes) {
		return "memory limit exceeded or unverified"
	}
	values := c.metrics()
	for i, w := range p.Weights.metrics() {
		if w.value != nil && *w.value > 0 {
			if values[i].value == nil {
				return "missing " + w.name
			}
			if p.geometric() && *values[i].value == 0 {
				return "nonpositive " + w.name
			}
		}
	}
	return ""
}

func (p *Profile) geometric() bool {
	return p != nil && (p.ID == "machine/v2" || p.ID == "task/v2")
}

func (p *Profile) score(c, ref Costs) (float64, error) {
	if p == nil {
		return *c.Execution, nil
	}
	score := 0.0
	values, baseline := c.metrics(), ref.metrics()
	for i, w := range p.Weights.metrics() {
		if w.value == nil || *w.value == 0 {
			continue
		}
		if *baseline[i].value == 0 {
			return 0, fmt.Errorf("zero reference for %s", w.name)
		}
		// A very slow baseline compresses absolute differences between
		// fast candidates in an arithmetic mean. Weight proportional
		// changes equally regardless of the reference chosen for replay.
		if p.geometric() {
			score += *w.value * (math.Log(*values[i].value) - math.Log(*baseline[i].value))
		} else {
			score += *w.value * (*values[i].value / *baseline[i].value)
		}
	}
	if p.geometric() {
		score = math.Exp(score)
	}
	if invalid(score) {
		return 0, fmt.Errorf("invalid weighted ratio")
	}
	return score, nil
}

// resolve independently checks the applicability and identity of a recipe.
// Rejected trials stay in the audit record and cannot set a reference cost.
func (s Snapshot) SelectTrial(resolve func(string) (string, error)) (Selection, Decision, error) {
	d := Decision{Policy: "execution/v1", Profile: s.Profile, Parent: s.Parent, Change: s.Change}
	if err := s.Profile.validate(); err != nil {
		return Selection{}, d, err
	}
	reference := ""
	if s.Profile != nil {
		d.Policy = "weighted-ratio/v1"
		if s.Profile.geometric() {
			d.Policy = "weighted-geometric/v1"
		}
		reference = s.Profile.Reference
	}
	if s.usage != nil {
		d.Policy = "lifetime-ns/v1"
		d.Usage = s.usage
		reference = s.usage.Reference
	}
	var ref *Costs
	seen := map[string]bool{}
	for _, t := range s.Trials {
		for _, m := range t.Costs.metrics() {
			if m.value != nil && (math.IsInf(*m.value, 0) || math.IsNaN(*m.value)) {
				return Selection{}, d, fmt.Errorf("non-finite evidence for %s", m.name)
			}
		}
		a := Assessment{Trial: t}
		if !t.Passed {
			a.Rejected = "checks failed or missing"
		} else if v := t.Validation; v != nil && (v.Method == "" || v.Checked == 0 || v.Mismatches != 0) {
			a.Rejected = "incomplete or conflicting validation"
		} else if id, err := resolve(t.Recipe); err != nil {
			a.Rejected = err.Error()
		} else if id == "" || t.Implementation != id {
			a.Rejected = "stale implementation"
		} else if s.usage != nil && s.usage.Overheads[t.Recipe].Once == nil {
			a.Rejected = "unknown overhead"
		} else {
			a.Rejected = s.Profile.reject(t.Costs)
		}
		if a.Rejected == "" {
			if seen[t.Recipe] {
				return Selection{}, d, fmt.Errorf("ambiguous evidence for %s", t.Recipe)
			}
			seen[t.Recipe] = true
			if t.Recipe == reference {
				ref = &a.Costs
			}
		}
		d.Candidates = append(d.Candidates, a)
	}
	var baseline Costs
	if reference != "" {
		if ref == nil {
			return Selection{}, d, fmt.Errorf("missing eligible reference %q", reference)
		}
		baseline = *ref
	}
	var winner *Assessment
	for i := range d.Candidates {
		a := &d.Candidates[i]
		if a.Rejected != "" {
			continue
		}
		score, err := s.Profile.score(a.Costs, baseline)
		if err != nil {
			return Selection{}, d, err
		}
		if s.usage != nil {
			p, err := s.usage.project(a.Trial, baseline)
			if err != nil {
				return Selection{}, d, err
			}
			a.Projected = &p
			score = p.TotalNS
		}
		a.Score = &score
		preferred := winner != nil && a.Recipe < winner.Recipe
		if winner != nil && s.usage != nil && (a.Recipe == reference || winner.Recipe == reference) {
			preferred = a.Recipe == reference
		}
		if winner == nil || score < *winner.Score || (score == *winner.Score && preferred) {
			winner = a
		}
	}
	if winner == nil {
		return Selection{}, d, fmt.Errorf("no eligible implementation with matching evidence")
	}
	id := Identity(s)
	if s.usage != nil {
		d.Parent = id
		d.Change = "apply expected usage to measured costs"
		id = Identity(s.usage)
	}
	return Selection{History: s.History, CodeBytes: winner.CodeBytes, GraphID: s.GraphID, Target: s.Target, Scope: s.Scope, SnapshotID: id, Projected: winner.Projected,
		Recipe: winner.Recipe, Implementation: winner.Implementation, Costs: winner.Costs, Validation: winner.Validation,
		Reason: d.Policy + " minimum eligible score", Score: winner.Score}, d, nil
}
