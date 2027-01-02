package aim

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// Costs are optional. Missing evidence is never a measured zero.
type Costs struct {
	Execution     *float64 `json:"ns_per_element"`
	Compilation   *float64 `json:"compile_ms"`
	Memory        *float64 `json:"peak_bytes"`
	CompileMemory *float64 `json:"compile_peak_bytes,omitempty"`
	Tokens        *float64 `json:"ai_tokens"`
	Context       *float64 `json:"peak_context_tokens"`
}

// Validation records observed checks, never a proof of equivalence.
type Validation struct {
	Method     string `json:"method"`
	Checked    uint64 `json:"checked"`
	Mismatches uint64 `json:"mismatches"`
}

type Trial struct {
	ControlRatios  map[string]float64 `json:"control_ratios,omitempty"`
	CodeBytes      uint64             `json:"code_bytes,omitempty"`
	Recipe         string             `json:"recipe"`
	Implementation string             `json:"implementation"`
	Passed         bool               `json:"checks_passed"`
	Costs          Costs              `json:"measured"`
	Validation     *Validation        `json:"validation,omitempty"`
}

// HistoryRef identifies the offline evidence, relative to the workload root.
type HistoryRef struct {
	Path          string `json:"path"`
	ProfileSHA256 string `json:"profile_sha256"`
	Trials        int    `json:"trials"`
}

// A snapshot is an explicit input to a build. No mutable "latest" lookup.
type Snapshot struct {
	usage    *Usage
	History  *HistoryRef `json:"history,omitempty"`
	GraphID  string      `json:"graph_id"`
	Target   string      `json:"target"`
	Scope    string      `json:"scope"`
	Parent   string      `json:"parent,omitempty"`
	Change   string      `json:"change"`
	Trials   []Trial     `json:"trials"`
	Profile  *Profile    `json:"profile,omitempty"`
	Baseline string      `json:"baseline,omitempty"`
}

type Selection struct {
	Reused         []OperationUse `json:"reused_operations,omitempty"`
	History        *HistoryRef    `json:"history,omitempty"`
	CodeBytes      uint64         `json:"code_bytes,omitempty"`
	Projected      *Projection    `json:"projected,omitempty"`
	Score          *float64       `json:"score,omitempty"`
	GraphID        string         `json:"graph_id"`
	Target         string         `json:"target"`
	Recipe         string         `json:"recipe"`
	Implementation string         `json:"implementation"`
	Reason         string         `json:"reason"`
	SnapshotID     string         `json:"snapshot_id,omitempty"`
	Scope          string         `json:"scope,omitempty"`
	Costs          Costs          `json:"measured"`
	Validation     *Validation    `json:"validation,omitempty"`
}

func (s Snapshot) Check(id, target, scope string) error {
	if s.Change == "" {
		return fmt.Errorf("snapshot must describe its change")
	}
	if scope == "" || scope != s.Scope || s.GraphID != id || s.Target != target {
		return fmt.Errorf("snapshot requires matching graph, target and explicit scope")
	}
	return nil
}
func Identity(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}
