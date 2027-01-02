package maps

import (
	"fmt"
	"regexp"
	"strings"
)

// Rust's slice types carry lifetime and access constraints at the boundary.
// Import only the canonical subset emitted here. Reject any other behavior.
func (k Kernel) Rust() (string, error) {
	if k.graph.Element != "u32" {
		return "", fmt.Errorf("Rust projection requires u32")
	}
	var s strings.Builder
	fmt.Fprintf(&s, "pub fn axi_%s(v0: &[u32], v1: &[u32], out: &mut [u32]) -> bool {\n", k.name)
	s.WriteString("    let n = v0.len();\n")
	s.WriteString("    if v1.len() != n || out.len() < n")
	if k.graph.Length != "n" {
		fmt.Fprintf(&s, " || n != %s", k.graph.Length)
	}
	s.WriteString(" { return false; }\n    for i in 0..n {\n        let v0 = v0[i];\n        let v1 = v1[i];\n")
	for i, node := range k.graph.Nodes {
		if node.Op == "lt.u32" || node.Op == "select.u32" {
			return "", fmt.Errorf("unsupported projection operation %s", node.Op)
		}
		if node.Op == "xor.bits" {
			fmt.Fprintf(&s, "        let v%d = v%d ^ v%d;\n", i+2, node.Inputs[0], node.Inputs[1])
			continue
		}
		fmt.Fprintf(&s, "        let v%d = v%d.wrapping_%s(v%d);\n", i+2, node.Inputs[0], strings.TrimSuffix(node.Op, ".wrap"), node.Inputs[1])
	}
	fmt.Fprintf(&s, "        out[i] = v%d;\n    }\n    true\n}\n", len(k.graph.Nodes)+1)
	return s.String(), nil
}

var rustName = regexp.MustCompile(`^pub fn axi_` + ident + `\(`)
var rustLength = regexp.MustCompile(`\|\| n != ([0-9]+)`)
var rustOp = regexp.MustCompile(`let (v[0-9]+) = (v[0-9]+)(?:\.wrapping_(add|sub|mul)\((v[0-9]+)\)| \^ (v[0-9]+));`)

func ImportRust(source string) (Kernel, error) {
	name := rustName.FindStringSubmatch(source)
	if name == nil {
		return Kernel{}, fmt.Errorf("expected a canonical Rust map")
	}
	length := "n"
	if m := rustLength.FindStringSubmatch(source); m != nil {
		length = m[1]
	}
	var s strings.Builder
	fmt.Fprintf(&s, "map %s(v0:u32[%s], v1:u32[%s]) -> unique u32[%s]\n", name[1], length, length, length)
	for _, m := range rustOp.FindAllStringSubmatch(source, -1) {
		if m[5] != "" {
			fmt.Fprintf(&s, "%s = xor.bits(%s, %s)\n", m[1], m[2], m[5])
			continue
		}
		fmt.Fprintf(&s, "%s = %s.wrap(%s, %s)\n", m[1], m[3], m[2], m[4])
	}
	k, err := Parse(s.String())
	if err != nil {
		return Kernel{}, err
	}
	if emitted, err := k.Rust(); err != nil || emitted != source {
		return Kernel{}, fmt.Errorf("unsupported Rust outside the canonical map subset")
	}
	return k, nil
}

// Verilog projects a single combinational lane. Storage, count and alias
// checks remain obligations of the caller controlling the stream.
func (k Kernel) Verilog() (string, error) {
	if k.graph.Element != "u32" {
		return "", fmt.Errorf("Verilog projection requires u32")
	}
	var s strings.Builder
	fmt.Fprintf(&s, "// Axi graph %s\nmodule axi_lane(input [31:0] v0, v1, output [31:0] result);\n", k.ID())
	operators := map[string]string{"add.wrap": "+", "sub.wrap": "-", "mul.wrap": "*", "xor.bits": "^"}
	for i, node := range k.graph.Nodes {
		op := operators[node.Op]
		if op == "" {
			return "", fmt.Errorf("unsupported circuit operation %s", node.Op)
		}
		fmt.Fprintf(&s, "  wire [31:0] v%d = v%d %s v%d;\n", i+2, node.Inputs[0], op, node.Inputs[1])
	}
	fmt.Fprintf(&s, "  assign result = v%d;\nendmodule\n", len(k.graph.Nodes)+1)
	return s.String(), nil
}
