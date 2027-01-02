package maps

// A mask may replace 0/1 only if all consumers test the value for nonzero.
// A select between opposite differences can then conditionally negate one
// difference. Preserve both computations if another consumer needs them.
type selectionPlan struct {
	hoist  bool
	masks  map[int]bool
	skip   map[int]bool
	negate map[int]bool
}

func (k Kernel) selections() selectionPlan {
	plan := selectionPlan{masks: map[int]bool{}, skip: map[int]bool{}, negate: map[int]bool{}}
	nodes := k.graph.Nodes
	uses := make([]int, len(nodes)+2)
	for i, n := range nodes {
		if n.Op == "lt.u32" && i+1 < len(nodes) {
			plan.masks[i+2] = true
		}
		for j, p := range n.Inputs {
			uses[p]++
			if n.Op != "select.u32" || j != 0 {
				delete(plan.masks, p)
			}
		}
	}
	for i, n := range nodes {
		if n.Op != "select.u32" || !plan.masks[n.Inputs[0]] {
			continue
		}
		yes, no := n.Inputs[1], n.Inputs[2]
		if yes < 2 || no < 2 || uses[yes] != 1 {
			continue
		}
		a, b := nodes[yes-2], nodes[no-2]
		if a.Op == "sub.wrap" && b.Op == "sub.wrap" && a.Inputs[0] == b.Inputs[1] && a.Inputs[1] == b.Inputs[0] {
			plan.skip[yes] = true
			plan.negate[i+2] = true
		}
	}
	return plan
}
