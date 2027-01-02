package core

import (
	"go/ast"
	"go/token"
)

// A site describes one access or a group of accesses covered by a loop
// invariant. Lines refer to the expanded program, including sibling modules.
type Bound struct {
	From     string `json:"from,omitempty"`
	Line     int    `json:"line"`
	Array    string `json:"array"`
	Index    string `json:"index,omitempty"`
	Evidence string `json:"evidence"`
	Reason   string `json:"reason"`
}

func (e *emitter) bound(n ast.Node, array, index, evidence, reason string) *Bound {
	e.Bounds = append(e.Bounds, Bound{Line: e.file.Position(n.Pos()).Line, Array: array, Index: index, Evidence: evidence, Reason: reason})
	return &e.Bounds[len(e.Bounds)-1]
}

// All elements of a record array share the same field lengths.
// Ignore the outer index only for this length fact. The address and
// its bounds checks are still evaluated on every access.
func arrayName(n ast.Expr) string {
	switch v := n.(type) {
	case *ast.Ident:
		return v.Name
	case *ast.IndexExpr:
		return arrayName(v.X) + "[]"
	case *ast.SelectorExpr:
		return arrayName(v.X) + "." + v.Sel.Name
	case *ast.CallExpr:
		return arrayName(v.Fun) + "()"
	}
	return ""
}

type indexGuard struct{ array, index string }

type lengthGuard struct {
	array   string
	minimum uint64
}

// If the short-input branch always returns, later statements in this
// block know the minimum length. Slice lengths are immutable and growth
// cannot shorten an owned buffer. The fact expires at block exit.
func (e *emitter) afterLengthExit(cond ast.Expr) {
	test, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || test.Op != token.LSS {
		return
	}
	size, ok := ast.Unparen(test.X).(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") || len(size.Args) != 1 {
		return
	}
	array, ok := size.Args[0].(*ast.Ident)
	limit, literal := ast.Unparen(test.Y).(*ast.BasicLit)
	if !ok || !literal || limit.Kind != token.INT {
		return
	}
	e.minimums = append(e.minimums, lengthGuard{array.Name, e.number(limit)})
}

// The condition has already passed type checking. Slice lengths cannot be
// reassigned and a u64 local cannot be borrowed. Reject the entire shortcut
// if a branch could update the index before a subsequent access.
func (e *emitter) guardedBlock(cond ast.Expr, body *ast.BlockStmt) bool {
	guard, ok := cond.(*ast.BinaryExpr)
	if !ok || guard.Op != token.LSS {
		return e.block(body)
	}
	idx, ok := guard.X.(*ast.Ident)
	if !ok || e.find(idx.Name).typ != "u64" {
		return e.block(body)
	}
	size, ok := guard.Y.(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") {
		return e.block(body)
	}
	array := arrayName(size.Args[0])
	// A final i++ has no array access and precedes a fresh check on
	// the next iteration. All earlier writes still invalidate this fact.
	var tail ast.Stmt
	if n := len(body.List); n > 0 {
		if step, ok := body.List[n-1].(*ast.IncDecStmt); ok && named(step.X, idx.Name) {
			tail = step
		}
	}
	changed := false
	ast.Inspect(body, func(node ast.Node) bool {
		if node == tail {
			return false
		}
		switch stmt := node.(type) {
		case *ast.AssignStmt:
			for _, x := range stmt.Lhs {
				if named(x, idx.Name) {
					changed = true
				}
			}
		case *ast.IncDecStmt:
			if named(stmt.X, idx.Name) {
				changed = true
			}
		}
		return !changed
	})
	if changed {
		return e.block(body)
	}
	e.guards = append(e.guards, indexGuard{array, idx.Name})
	defer func() { e.guards = e.guards[:len(e.guards)-1] }()
	return e.block(body)
}

func (e *emitter) checkedIndex(n *ast.IndexExpr, name string, x local) {
	typ := e.integer(n.Index)
	index := ""
	switch v := n.Index.(type) {
	case *ast.BasicLit:
		index = v.Value
		if x.count > 0 {
			if e.number(v) >= uint64(x.count) {
				e.fail(n, "index outside local array")
			}
			e.bound(n, name, index, "static", "literal below fixed array length")
			return
		}
		for _, g := range e.minimums {
			if g.array == name && e.number(v) < g.minimum {
				e.bound(n, name, index, "static", "earlier return excludes lengths too short for this index")
				return
			}
		}
	case *ast.Ident:
		index = v.Name
		for _, g := range e.guards {
			if g.array == name && g.index == index {
				e.bound(n, name, index, "static", "enclosing condition establishes index < length and the index is unchanged")
				return
			}
		}
	}
	if (typ == "u8" && x.count >= 256) || (typ == "u16" && x.count >= 65536) {
		e.bound(n, name, index, "static", typ+" range fits fixed array")
		return
	}
	e.bound(n, name, index, "runtime", "unsigned index check before access")
	e.length(x, "%rcx")
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jae %s", e.trap)
}
