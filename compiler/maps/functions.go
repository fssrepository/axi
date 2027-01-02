package maps

import (
	"fmt"

	"github.com/fssrepository/axi/compiler/aim"
)

// Call indexes a scalar function in the flattened graph. Ports are inclusive.
type Call struct {
	Caller    string `json:"caller,omitempty"`
	Signature string `json:"signature_id,omitempty"`
	Name      string `json:"name"`
	ID        string `json:"id"`
	Inputs    []int  `json:"inputs"`
	First     int    `json:"first"`
	Result    int    `json:"result"`
}

type binding struct {
	line  int
	match []string
}

type body struct {
	module            string
	scope             map[string]*body
	pending           []binding
	name, element, id string
	line, arity       int
	ports             map[string]int
	nodes             []instruction
	calls             []Call
}

func newBody(name, element, left, right string, line int) *body {
	b := &body{name: name, element: element, line: line, arity: 1, ports: map[string]int{left: 0}}
	if right != "" {
		b.arity = 2
		b.ports[right] = 1
	}
	return b
}

func (b *body) finish() error {
	if err := validateNodes(b.nodes, b.arity); err != nil {
		return fmt.Errorf("line %d in %s: %w", b.line, b.name, err)
	}
	b.id = aim.Identity(struct {
		Contract, Element string
		Arity             int
		Nodes             []instruction
	}{"fn.pure.v1", b.element, b.arity, b.nodes})
	return nil
}

var primitives = map[string]string{
	"add.wrap": "u32", "sub.wrap": "u32", "mul.wrap": "u32", "xor.bits": "u32",
	"lt.u32": "u32", "select.u32": "u32",
	"add.float": "f32", "sub.float": "f32", "mul.float": "f32",
}

// Type-check imported bodies on first use. Headers and syntax have already
// been checked for the entire file. A successful body can be shared by callers.
func (b *body) resolve(budget *int) error {
	if b.id != "" {
		return nil
	}
	for _, op := range b.pending {
		if err := b.bind(op.match, b.scope, budget); err != nil {
			return fmt.Errorf("%s.axi: line %d in %s: %w", b.module, op.line, b.name, err)
		}
	}
	if err := b.finish(); err != nil {
		return fmt.Errorf("%s.axi: %w", b.module, err)
	}
	return nil
}

func (b *body) bind(m []string, defs map[string]*body, budget *int) error {
	if _, ok := b.ports[m[1]]; ok {
		return fmt.Errorf("cannot reassign %s", m[1])
	}
	args := []int{}
	for _, name := range m[3:] {
		if name == "" {
			break
		}
		port, ok := b.ports[name]
		if !ok {
			return fmt.Errorf("unknown input %s", name)
		}
		args = append(args, port)
	}
	name := m[2]
	fn := defs[name]
	element, arity, size := primitives[name], 2, 1
	if name == "select.u32" {
		arity = 3
	}
	if fn != nil {
		if fn == b {
			return fmt.Errorf("recursive call to %s", name)
		}
		if fn.module == b.module && fn.line > b.line {
			return fmt.Errorf("declare %s before use", name)
		}
		element, arity = fn.element, fn.arity
	}
	if element == "" {
		return fmt.Errorf("unknown operation %s (declare functions before use)", name)
	}
	if b.element != element {
		return fmt.Errorf("%s expects %s, got %s", name, element, b.element)
	}
	if len(args) != arity {
		return fmt.Errorf("%s expects %d arguments, got %d", name, arity, len(args))
	}
	if fn != nil {
		if err := fn.resolve(budget); err != nil {
			return err
		}
		size = len(fn.nodes) + 1 + len(fn.calls)
	}
	// Bound expansion before allocating, including nested call metadata.
	*budget -= size
	if *budget < 0 {
		return fmt.Errorf("expanded program exceeds 65536 operations and calls")
	}
	if fn == nil {
		b.nodes = append(b.nodes, instruction{Op: name, Inputs: args})
	} else {
		b.inline(fn, args)
	}
	b.ports[m[1]] = b.arity + len(b.nodes) - 1
	return nil
}

func (b *body) inline(fn *body, args []int) {
	first := b.arity + len(b.nodes)
	translate := func(p int) int {
		if p < fn.arity {
			return args[p]
		}
		return first + p - fn.arity
	}
	inputs := func(ports []int) []int {
		out := make([]int, len(ports))
		for i, p := range ports {
			out[i] = translate(p)
		}
		return out
	}
	for _, n := range fn.nodes {
		b.nodes = append(b.nodes, instruction{Op: n.Op, Inputs: inputs(n.Inputs)})
	}
	b.calls = append(b.calls, Call{Caller: b.name, Signature: fn.export().Signature, Name: fn.name, ID: fn.id, Inputs: args, First: first, Result: first + len(fn.nodes) - 1})
	for _, c := range fn.calls {
		c.Inputs = inputs(c.Inputs)
		c.First, c.Result = translate(c.First), translate(c.Result)
		b.calls = append(b.calls, c)
	}
}
