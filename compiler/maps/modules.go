package maps

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/fssrepository/axi/compiler/aim"
	sourceutil "github.com/fssrepository/axi/compiler/internal/source"
)

// Each entry owns a resolver. A diamond shares checked definitions, and no
// definitions survive the build or leak between parallel entry points.
type resolver struct {
	dir          string
	declarations map[string][]*body
	loaded       map[string]map[string]*body
	active       []string
	budget       int
}

func newResolver(dir string) *resolver {
	return &resolver{dir: dir, declarations: map[string][]*body{}, loaded: make(map[string]map[string]*body), budget: 65536}
}

// ParseFile reads a map and the sibling libraries it explicitly imports.
func ParseFile(path string) (Kernel, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Kernel{}, err
	}
	return newResolver(filepath.Dir(path)).parse(string(data), "", nil)
}

func (r *resolver) library(name string) (map[string]*body, error) {
	switch name {
	case "add", "sub", "mul", "xor", "lt", "select":
		return nil, fmt.Errorf("reserved primitive namespace %s", name)
	}
	if f, ok := r.loaded[name]; ok {
		if f == nil {
			return nil, fmt.Errorf("import cycle: %s", strings.Join(append(r.active, name), " -> "))
		}
		return f, nil
	}
	if len(r.active) >= 128 {
		return nil, fmt.Errorf("import depth exceeds 128")
	}
	data, err := sourceutil.ReadSibling(r.dir, name)
	if err != nil {
		return nil, err
	}
	exports := make(map[string]*body)
	r.loaded[name] = nil
	r.active = append(r.active, name)
	_, err = r.parse(string(data), name, exports)
	r.active = r.active[:len(r.active)-1]
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name+".axi", err)
	}
	r.loaded[name] = exports
	return exports, nil
}

// Export describes a scalar function. Its signature identifies the pure scalar calling contract. The body ID
// additionally identifies the operations, including any inlined callees.
type Export struct {
	Name      string `json:"name"`
	Element   string `json:"element"`
	Arity     int    `json:"arity"`
	Signature string `json:"signature_id"`
	Body      string `json:"body_id"`
}

func (b *body) export() Export {
	return Export{b.name, b.element, b.arity, aim.Identity(struct {
		Contract, Element string
		Arity             int
	}{"fn.pure.v1", b.element, b.arity}), b.id}
}

// InterfaceFile checks all definitions, but exposes only public functions.
func InterfaceFile(path string) ([]Export, error) {
	base := filepath.Base(path)
	name := strings.TrimSuffix(base, ".axi")
	if name == base || !sourceutil.ModuleName.MatchString(name) {
		return nil, fmt.Errorf("expected a library named identifier.axi")
	}
	r := newResolver(filepath.Dir(path))
	exports, err := r.library(name)
	if err != nil {
		return nil, err
	}
	for _, fn := range r.declarations[name] {
		if err := fn.resolve(&r.budget); err != nil {
			return nil, err
		}
	}
	out := make([]Export, 0, len(exports))
	for _, f := range exports {
		out = append(out, f.export())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

type Dependency struct {
	Export
	Callers []string `json:"callers"`
}

// Dependencies reports only definitions reachable from the exported map.
// A function can occur at many port ranges after expansion.
func (a Artifact) Dependencies() []Dependency {
	return dependencies(a.Graph.Element, a.Calls)
}

func (k Kernel) Dependencies() []Dependency {
	return dependencies(k.graph.Element, k.calls)
}

func dependencies(element string, calls []Call) []Dependency {
	deps := make([]Dependency, 0)
	index := map[string]int{}
	seen := map[[2]string]bool{}
	for _, call := range calls {
		edge := [2]string{call.Name, call.Caller}
		if seen[edge] {
			continue
		}
		seen[edge] = true
		i, ok := index[call.Name]
		if !ok {
			i = len(deps)
			index[call.Name] = i
			deps = append(deps, Dependency{Export: Export{call.Name, element, len(call.Inputs), call.Signature, call.ID}})
		}
		deps[i].Callers = append(deps[i].Callers, call.Caller)
	}
	sort.Slice(deps, func(i, j int) bool { return deps[i].Name < deps[j].Name })
	return deps
}

type Change struct {
	Function string   `json:"function"`
	Reason   string   `json:"reason"`
	Callers  []string `json:"callers"`
}
type Review struct {
	Symbol  string   `json:"symbol"`
	GraphID string   `json:"graph_id"`
	Changes []Change `json:"changes"`
}

// Affected compares a newly checked library against a prior caller. The
// previous map need not compile against the new interface to ask this question.
func (a Artifact) Affected(exports []Export) (Review, error) {
	if len(exports) == 0 || a.Fallback != "" {
		return Review{}, fmt.Errorf("expected a library and a native map")
	}
	module, _, _ := strings.Cut(exports[0].Name, ".")
	prefix := module + "."
	current := map[string]Export{}
	for _, fn := range exports {
		if !strings.HasPrefix(fn.Name, prefix) {
			return Review{}, fmt.Errorf("expected one module")
		}
		current[fn.Name] = fn
	}
	review := Review{Symbol: a.Symbol, GraphID: a.GraphID, Changes: []Change{}}
	for _, dep := range a.Dependencies() {
		if dep.Signature == "" {
			return Review{}, fmt.Errorf("rebuild %s to record call signatures", a.Symbol)
		}
		if !strings.HasPrefix(dep.Name, prefix) {
			continue
		}
		// A private helper's effects are already included in its export's body.
		callers := []string{}
		for _, caller := range dep.Callers {
			if !strings.HasPrefix(caller, prefix) {
				callers = append(callers, caller)
			}
		}
		if len(callers) == 0 {
			continue
		}
		now, ok := current[dep.Name]
		var reason string
		switch {
		case !ok:
			reason = "export removed"
		case dep.Signature != now.Signature:
			reason = "signature changed"
		case dep.Body != now.Body:
			reason = "inlined body changed"
		default:
			continue
		}
		review.Changes = append(review.Changes, Change{dep.Name, reason, callers})
	}
	return review, nil
}
