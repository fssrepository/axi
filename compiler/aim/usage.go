package aim

import (
	"fmt"
	"math"
)

// Usage describes an expected workload. Keep forecasts separate from
// measurements. Costs already paid before the decision are explicitly zero.
type Usage struct {
	SnapshotID string              `json:"snapshot_id"`
	Reference  string              `json:"reference"`
	Runs       uint64              `json:"runs"`
	Sessions   uint64              `json:"sessions"`
	Elements   uint64              `json:"elements_per_run"`
	Overheads  map[string]Overhead `json:"overheads"`
}

type Overhead struct {
	Once    *float64 `json:"once_ns"`
	Session *float64 `json:"per_session_ns"`
}

type Projection struct {
	Runs        uint64   `json:"runs"`
	Sessions    uint64   `json:"sessions"`
	RunNS       float64  `json:"run_ns"`
	FixedNS     float64  `json:"fixed_ns"`
	TotalNS     float64  `json:"total_ns"`
	SavedNS     float64  `json:"saved_ns"`
	FirstSaving *float64 `json:"first_profitable_run_at_fixed_session_count,omitempty"`
}

func (s Snapshot) WithUsage(u Usage) (Snapshot, error) {
	if u.Runs == 0 || u.Sessions == 0 || u.Sessions > u.Runs || u.Elements == 0 || u.Reference == "" {
		return Snapshot{}, fmt.Errorf("require a reference, positive elements and 1 <= sessions <= runs")
	}
	if s.Profile != nil || s.usage != nil || u.SnapshotID != Identity(s) {
		return Snapshot{}, fmt.Errorf("usage requires the matching execution snapshot")
	}
	for recipe, c := range u.Overheads {
		if c.Once == nil || c.Session == nil || invalid(*c.Once) || invalid(*c.Session) {
			return Snapshot{}, fmt.Errorf("missing or invalid overhead for %s", recipe)
		}
	}
	s.usage = &u
	return s, nil
}

func (u Usage) project(t Trial, ref Costs) (Projection, error) {
	c := u.Overheads[t.Recipe]
	base := u.Overheads[u.Reference]
	fixed := *c.Once + float64(u.Sessions)*(*c.Session)
	refFixed := *base.Once + float64(u.Sessions)*(*base.Session)
	run := *t.Costs.Execution * float64(u.Elements)
	delta := *ref.Execution*float64(u.Elements) - run
	p := Projection{Runs: u.Runs, Sessions: u.Sessions, FixedNS: fixed, RunNS: run,
		TotalNS: fixed + float64(u.Runs)*run, SavedNS: refFixed - fixed + float64(u.Runs)*delta}
	if invalid(p.TotalNS) || math.IsInf(p.SavedNS, 0) || math.IsNaN(p.SavedNS) {
		return Projection{}, fmt.Errorf("projected duration out of range")
	}
	if delta > 0 {
		n := math.Max(float64(u.Sessions), math.Floor((fixed-refFixed)/delta)+1)
		if !math.IsInf(n, 0) {
			p.FirstSaving = &n
		}
	}
	return p, nil
}
