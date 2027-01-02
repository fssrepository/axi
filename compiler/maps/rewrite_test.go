package maps

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
)

func TestZeroProducts(t *testing.T) {
	node := func(op string, in ...int) instruction { return instruction{Op: op, Inputs: in, DType: "float32"} }
	g := graph{Contract: "torch.delta.single_chunk.v1", Element: "mixed", Length: "4", Nodes: []instruction{
		node("solve", 0, 1), node("aten.zeros.default", 0), node("aten.expand.default", 3),
		node("aten.view.default", 4), node("aten.bmm.default", 2, 5), node("other_consumer", 2, 6),
	}}
	r := Region{Symbol: "delta", Target: "cpu", Graph: g, Boundary: Boundary{
		Reads: []string{"qkv", "gates"}, Writes: []string{"out"}, OnFailure: "original"},
		Implementations: map[string]string{"original": "frozen"}, Fallback: "original"}
	rewrite := func() (Rewrite, error) {
		a, err := r.Describe("", nil)
		if err != nil {
			t.Fatal(err)
		}
		return a.ZeroProducts()
	}
	p, err := rewrite()
	if err != nil || !slices.Equal(p.Zero, []int{6}) || !slices.Equal(p.Dead, []int{3, 4, 5}) {
		t.Fatal("shared solve lost", p, err)
	}
	r.Graph.Nodes[5].Inputs = []int{6}
	p, err = rewrite()
	if err != nil || !slices.Contains(p.Dead, 2) {
		t.Fatal("private solve still present", p, err)
	}
	r.Graph.Nodes[1].Op = "previous_state"
	if _, err = rewrite(); err == nil {
		t.Fatal("folded a variable state")
	}
	r.Graph.Nodes[1].Op = "aten.zeros.default"
	r.Graph.Nodes[3].DType = "bfloat16"
	if _, err = rewrite(); err == nil {
		t.Fatal("unsupported precision")
	}
}

func TestRecordedDeltaPlan(t *testing.T) {
	const dir = "../../experiments/retrofit/examples/delta/"
	var r Region
	var report struct{ Plan Rewrite }
	for name, out := range map[string]any{"delta.region.json": &r, "report.json": &report} {
		data, err := os.ReadFile(dir + name)
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(data, out); err != nil {
			t.Fatal(err)
		}
	}
	a, err := r.Describe("", nil)
	if err != nil {
		t.Fatal(err)
	}
	p, err := a.ZeroProducts()
	if err != nil || !reflect.DeepEqual(p, report.Plan) {
		t.Fatal("different rewrite", p, err)
	}
}
