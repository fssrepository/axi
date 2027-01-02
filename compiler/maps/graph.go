// Package maps owns the checked operation graph shared by every target.
package maps

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/fssrepository/axi/compiler/aim"
	sourceutil "github.com/fssrepository/axi/compiler/internal/source"
)

// Ports 0 and 1 are read-only. Each instruction produces the next port.
// The last port is the sole write, into a separate contiguous output.
type instruction struct {
	Op     string `json:"op"`
	Inputs []int  `json:"inputs"`
	DType  string `json:"dtype,omitempty"`
}

type graph struct {
	Contract string        `json:"contract"`
	Element  string        `json:"element"`
	Length   string        `json:"length"`
	Nodes    []instruction `json:"nodes"`
}

// Only the checker constructs a Kernel. Backend code never sees source text.
type Kernel struct {
	name  string
	graph graph
	calls []Call
}

func (k Kernel) ID() string { return aim.Identity(k.graph) }

const ident = sourceutil.Identifier
const extent = `(n|0|[1-9][0-9]*)`
const span = `(u32|f32)\[` + extent + `\]`

var header = regexp.MustCompile(`^map\s+` + ident + `\(\s*` + ident + `:\s*` + span + `\s*,\s*` + ident + `:\s*` + span + `\s*\)\s*->\s*unique\s+` + span + `$`)
var function = regexp.MustCompile(`^fn\s+` + ident + `\(\s*` + ident + `:\s*(u32|f32)(?:\s*,\s*` + ident + `:\s*(u32|f32))?\s*\)\s*->\s*(u32|f32)$`)
var operation = regexp.MustCompile(`^` + ident + `\s*=\s*([a-zA-Z][a-zA-Z0-9_]*(?:\.[a-zA-Z][a-zA-Z0-9_]*)?)\(\s*` + ident + `(?:\s*,\s*` + ident + `)?(?:\s*,\s*` + ident + `)?\s*\)$`)

// Parse checks local functions in declaration order, then the exported map.
// Local names disappear from the executable graph and its semantic identity.
func Parse(source string) (Kernel, error) {
	return newResolver("").parse(source, "", nil)
}

func (r *resolver) parse(source, module string, exports map[string]*body) (Kernel, error) {
	lines := strings.Split(source, "\n")
	defs := map[string]*body{}
	var current *body
	var length string
	imports := map[string]bool{}
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if m := sourceutil.ImportLine.FindStringSubmatch(line); m != nil {
			name := m[1]
			if r.dir == "" {
				return Kernel{}, fmt.Errorf("line %d: imports require ParseFile", i+1)
			}
			if current != nil {
				return Kernel{}, fmt.Errorf("line %d: imports must precede declarations", i+1)
			}
			if imports[name] {
				return Kernel{}, fmt.Errorf("line %d: duplicate import %s", i+1, name)
			}
			lib, err := r.library(name)
			if err != nil {
				return Kernel{}, fmt.Errorf("line %d: import %s: %w", i+1, name, err)
			}
			imports[name] = true
			for key, fn := range lib {
				defs[key] = fn
			}
			continue
		}
		public := strings.HasPrefix(line, "export ") || strings.HasPrefix(line, "export\t")
		if public {
			line = strings.TrimSpace(line[len("export"):])
			if module == "" || !function.MatchString(line) {
				return Kernel{}, fmt.Errorf("line %d: only library functions may be exported", i+1)
			}
		}
		if f := function.FindStringSubmatch(line); f != nil {
			if length != "" {
				return Kernel{}, fmt.Errorf("line %d: declare functions before the map", i+1)
			}
			if _, ok := defs[f[1]]; ok {
				return Kernel{}, fmt.Errorf("line %d: duplicate function %s", i+1, f[1])
			}
			if f[3] != f[6] || (f[4] != "" && f[5] != f[6]) {
				return Kernel{}, fmt.Errorf("line %d: function parameter and result types must match", i+1)
			}
			if current != nil && module == "" {
				if err := current.finish(); err != nil {
					return Kernel{}, err
				}
			}
			current = newBody(f[1], f[3], f[2], f[4], i+1)
			defs[f[1]] = current
			if module != "" {
				current.name = module + "." + current.name
				current.scope = defs
				current.module = module
				r.declarations[module] = append(r.declarations[module], current)
			}
			if public {
				exports[current.name] = current
			}
		} else if h := header.FindStringSubmatch(line); h != nil {
			if module != "" {
				return Kernel{}, fmt.Errorf("line %d: libraries cannot contain a map", i+1)
			}
			if length != "" {
				return Kernel{}, fmt.Errorf("line %d: expected only one exported map", i+1)
			}
			if defs[h[1]] != nil {
				return Kernel{}, fmt.Errorf("line %d: duplicate function %s", i+1, h[1])
			}
			if current != nil && module == "" {
				if err := current.finish(); err != nil {
					return Kernel{}, err
				}
			}
			length = h[4]
			if h[3] != h[6] || h[3] != h[8] {
				return Kernel{}, fmt.Errorf("line %d: input and output types must match", i+1)
			}
			if length != h[7] || length != h[9] {
				return Kernel{}, fmt.Errorf("line %d: all three extents must match", i+1)
			}
			if length != "n" {
				if _, err := strconv.ParseUint(length, 10, 62); err != nil {
					return Kernel{}, fmt.Errorf("line %d: byte count overflows the target", i+1)
				}
			}
			current = newBody(h[1], h[3], h[2], h[5], i+1)
		} else if current == nil {
			return Kernel{}, fmt.Errorf("line %d: expected fn or map declaration", i+1)
		} else {
			m := operation.FindStringSubmatch(line)
			if m == nil {
				return Kernel{}, fmt.Errorf("line %d in %s: expected a binding with one to three arguments", i+1, current.name)
			}
			if module != "" {
				current.pending = append(current.pending, binding{i + 1, m})
			} else if err := current.bind(m, defs, &r.budget); err != nil {
				return Kernel{}, fmt.Errorf("line %d in %s: %w", i+1, current.name, err)
			}
		}
		if len(current.ports) < current.arity {
			return Kernel{}, fmt.Errorf("line %d: duplicate input", i+1)
		}
	}
	if module != "" {
		if len(exports) == 0 {
			return Kernel{}, fmt.Errorf("library requires at least one export fn")
		}
		return Kernel{}, nil
	}
	if length == "" {
		return Kernel{}, fmt.Errorf("missing exported map")
	}
	g := graph{Contract: "map.read2.unique1.v1", Element: current.element, Length: length, Nodes: current.nodes}
	if err := g.validate(); err != nil {
		return Kernel{}, fmt.Errorf("map %s: %w", current.name, err)
	}
	return Kernel{name: current.name, graph: g, calls: current.calls}, nil
}

// Source emits canonical Axi with stable local names, independent of the importer.
func (k Kernel) Source() string {
	var s strings.Builder
	ty := k.graph.Element + "[" + k.graph.Length + "]"
	fmt.Fprintf(&s, "map %s(v0:%s, v1:%s) -> unique %s\n", k.name, ty, ty, ty)
	for i, node := range k.graph.Nodes {
		fmt.Fprintf(&s, "v%d = %s(", i+2, node.Op)
		for j, p := range node.Inputs {
			if j != 0 {
				s.WriteString(", ")
			}
			fmt.Fprintf(&s, "v%d", p)
		}
		s.WriteString(")\n")
	}
	return s.String()
}
