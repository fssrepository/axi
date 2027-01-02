package maps

import (
	"fmt"

	"github.com/fssrepository/axi/compiler/aim"
)

const Schema = "axi.aim/v1"

// The boundary separates caller obligations and dynamic checks from the
// properties checked by the graph builder. None of these proves lowering.
type Boundary struct {
	Reads     []string `json:"reads"`
	Writes    []string `json:"writes"`
	Assumes   []string `json:"assumes"`
	Runtime   []string `json:"runtime"`
	OnFailure string   `json:"on_failure"`
}

type Descriptor struct {
	Schema      string   `json:"schema"`
	Calls       []Call   `json:"calls,omitempty"`
	Boundary    Boundary `json:"boundary"`
	Checked     []string `json:"checked"`
	Equivalence string   `json:"equivalence"`
	Fallback    string   `json:"fallback,omitempty"`
	Baseline    string   `json:"baseline,omitempty"`
	Decision    Decision `json:"decision"`
}

func (k Kernel) describe() Descriptor {
	b := Boundary{
		Reads:     []string{"left[0:n]", "right[0:n]"},
		Writes:    []string{"unique output[0:n]"},
		Assumes:   []string{"live aligned contiguous buffers", "truthful extents"},
		Runtime:   []string{"matching lengths", "capacity >= n", "nonempty addresses", "representable ranges", "disjoint output"},
		OnFailure: "return 1 before writing",
	}
	if k.graph.Element == "f32" {
		b.Assumes = append(b.Assumes, "caller MXCSR controls rounding and exceptions")
	}
	return Descriptor{Schema: Schema, Calls: k.calls, Boundary: b, Checked: []string{"type", "shape", "closed operations", "dependencies", "recipe preconditions"}, Equivalence: "unproven"}
}

// A region describes a foreign operation without making its opaque nodes
// executable by the native backend. Its caller supplies implementation IDs.
type Region struct {
	Symbol          string            `json:"symbol"`
	Target          string            `json:"target"`
	Graph           graph             `json:"graph"`
	Boundary        Boundary          `json:"boundary"`
	Implementations map[string]string `json:"implementations"`
	Fallback        string            `json:"fallback"`
}

func (r Region) Describe(scope string, s *Snapshot) (Artifact, error) {
	g, b := r.Graph, r.Boundary
	if r.Target == "" || r.Symbol == "" || g.Contract == "" || g.Element == "" || g.Length == "" ||
		len(b.Reads) != 2 || len(b.Writes) != 1 || b.OnFailure == "" || r.Implementations[r.Fallback] == "" || r.Fallback == "" {
		return Artifact{}, fmt.Errorf("incomplete external region contract or fallback")
	}
	if err := g.validate(); err != nil {
		return Artifact{}, err
	}
	id := externalID(g, b)
	a := Artifact{Graph: g, Symbol: r.Symbol, Descriptor: Descriptor{Schema: Schema, Boundary: b, Fallback: r.Fallback, Baseline: r.Implementations[r.Fallback],
		Checked: []string{"dependencies", "declared fallback"}, Equivalence: "unproven"}}
	if s == nil {
		if scope != "" {
			return Artifact{}, fmt.Errorf("scope requires a snapshot")
		}
		a.Selection = Selection{GraphID: id, Target: r.Target, Recipe: r.Fallback, Implementation: r.Implementations[r.Fallback], Reason: "declared fallback"}
		a.Decision.Policy = "fallback/v1"
		return a, nil
	}
	if s.Baseline != a.Baseline {
		return Artifact{}, fmt.Errorf("external baseline changed or missing")
	}
	if err := s.Check(id, r.Target, scope); err != nil {
		return Artifact{}, err
	}
	var err error
	a.Selection, a.Decision, err = s.SelectTrial(func(recipe string) (string, error) {
		impl := r.Implementations[recipe]
		if impl == "" {
			return "", fmt.Errorf("undeclared implementation")
		}
		return impl, nil
	})
	return a, err
}

func externalID(g graph, b Boundary) string {
	return aim.Identity(struct {
		Graph    graph
		Boundary Boundary
	}{g, b})
}

func (g graph) validate() error {
	return validateNodes(g.Nodes, 2)
}

func validateNodes(nodes []instruction, arity int) error {
	if len(nodes) == 0 {
		return fmt.Errorf("missing output")
	}
	used := make([]bool, len(nodes)+arity)
	for i, n := range nodes {
		if n.Op == "" || len(n.Inputs) == 0 {
			return fmt.Errorf("undefined operation at port %d", i+arity)
		}
		for _, p := range n.Inputs {
			if p < 0 || p >= i+arity {
				return fmt.Errorf("undefined dependency %d at port %d", p, i+arity)
			}
			used[p] = true
		}
	}
	for i, ok := range used[:len(used)-1] {
		if !ok {
			return fmt.Errorf("port %d does not contribute to the output", i)
		}
	}
	return nil
}

type Impact struct {
	GraphID     string   `json:"graph_id"`
	Port        int      `json:"port"`
	Operation   string   `json:"operation"`
	Inputs      []int    `json:"inputs,omitempty"`
	Consumers   []int    `json:"consumers"`
	ConsumerOps []string `json:"consumer_ops,omitempty"`
	Downstream  []int    `json:"downstream"`
	Output      int      `json:"output"`
}

// Port numbers identify values only within the returned graph ID.
func (a Artifact) Impact(port int) (Impact, error) {
	g := a.Graph
	if port < 0 || port >= len(g.Nodes)+2 {
		return Impact{}, fmt.Errorf("unknown port %d", port)
	}
	result := Impact{GraphID: a.GraphID, Port: port, Output: len(g.Nodes) + 1, Operation: "input", Consumers: []int{}, Downstream: []int{}}
	if port >= 2 {
		node := g.Nodes[port-2]
		result.Operation, result.Inputs = node.Op, node.Inputs
	}
	reached := map[int]bool{port: true}
	for i, n := range g.Nodes {
		direct := false
		for _, in := range n.Inputs {
			direct = direct || in == port
			if reached[in] {
				reached[i+2] = true
			}
		}
		if direct {
			result.Consumers = append(result.Consumers, i+2)
			result.ConsumerOps = append(result.ConsumerOps, n.Op)
		}
		if reached[i+2] && i+2 != port {
			result.Downstream = append(result.Downstream, i+2)
		}
	}
	return result, nil
}
