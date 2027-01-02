package maps

import "fmt"

// A rewrite is a conditional plan for the foreign runtime. It does not
// authorize execution or establish floating-point equivalence on its own.
type Rewrite struct {
	Rule           string `json:"rule"`
	GraphID        string `json:"graph_id"`
	Target         string `json:"target"`
	Implementation string `json:"implementation"`
	Zero           []int  `json:"zero_ports"`
	Dead           []int  `json:"dead_ports"`
}

func (a Artifact) ZeroProducts() (Rewrite, error) {
	g := a.Graph
	if g.Contract != "torch.delta.single_chunk.v1" || a.Fallback == "" || a.Recipe != a.Fallback {
		return Rewrite{}, fmt.Errorf("expected a functional single-chunk delta graph on the original route")
	}
	if err := g.validate(); err != nil {
		return Rewrite{}, err
	}
	plan := Rewrite{Rule: "finite-bmm-zero/v1", GraphID: a.GraphID, Target: a.Target, Implementation: a.Implementation}
	zero := make([]bool, len(g.Nodes)+2)
	fold := make([]bool, len(zero))
	for i, n := range g.Nodes {
		port := i + 2
		if n.DType != "float32" {
			continue
		}
		switch n.Op {
		case "aten.zeros.default":
			zero[port] = true
		case "aten.view.default", "aten.expand.default", "aten._unsafe_view.default":
			zero[port] = len(n.Inputs) == 1 && zero[n.Inputs[0]]
		case "aten.bmm.default":
			if len(n.Inputs) == 2 && zero[n.Inputs[1]] {
				fold[port] = true
			}
		}
	}
	// Start at the requested output. A zero replacement needs only static
	// shape metadata. Keep all producers still reached via another consumer.
	live := make([]bool, len(zero))
	live[len(live)-1] = true
	for i := len(g.Nodes) - 1; i >= 0; i-- {
		if live[i+2] && !fold[i+2] {
			for _, p := range g.Nodes[i].Inputs {
				live[p] = true
			}
		}
	}
	for i := range g.Nodes {
		switch {
		case !live[i+2]:
			plan.Dead = append(plan.Dead, i+2)
		case fold[i+2]:
			plan.Zero = append(plan.Zero, i+2)
		}
	}
	if len(plan.Zero) == 0 {
		return Rewrite{}, fmt.Errorf("no supported zero product")
	}
	return plan, nil
}
