package core

import (
	"go/ast"
	"strings"
)

// Use the regular slice ABI for byte streams. Linux read and write take
// the descriptor, address and length in exactly that argument order.
func (e *emitter) stream(call *ast.CallExpr, name string) *Function {
	symbol := strings.TrimSuffix(name, "Bytes")
	if e.functions[symbol] != nil {
		e.fail(call, "function %s conflicts with %s", symbol, name)
	}
	note(&e.Streams, symbol)
	return &Function{Name: symbol + "@PLT", Result: "i64", Params: []Parameter{
		{Type: "i32"}, {Type: "[]u8", Mutable: symbol == "read"},
	}}
}

// A view exists only during a call. Borrow the original variable so two
// ranges cannot bypass the overlap check. Evaluate each endpoint once.
func (e *emitter) view(arg ast.Expr, p Parameter, borrowed map[string]bool) {
	base := arg
	part, _ := arg.(*ast.SliceExpr)
	if part != nil {
		if part.Slice3 {
			e.fail(arg, "expected a two-bound slice")
		}
		base = part.X
	}
	name, x, embedded := e.arrayBase(base, true, p.Mutable)
	if "[]"+x.typ != p.Type {
		e.fail(arg, "expected %s", p.Type)
	}
	// A view of a field and a view of its container can overlap.
	root := viewRoot(name)
	if previous, seen := borrowed[root]; seen && (previous || p.Mutable) {
		e.fail(arg, "mutable slice %s cannot alias another argument", root)
	}
	borrowed[root] = p.Mutable
	if part == nil {
		if !embedded {
			e.base(x, "%rax")
		}
		e.push()
		e.length(x, "%rax")
		return
	}
	if embedded {
		e.push()
	}
	// A result bounded by this exact input length can form either
	// end of a one-sided view. It is not necessarily a valid index.
	proof := ""
	if part.Low == nil {
		proof = e.boundedCall(part.High, name)
	} else if part.High == nil {
		proof = e.boundedCall(part.Low, name)
	}
	if proof != "" {
		e.bound(part, name, "", "static", "result of "+proof+" on this input is at most its length").From = proof
	} else {
		e.bound(part, name, "", "runtime", "require start <= end <= length before passing a view")
	}
	if part.Low == nil {
		e.asm("xorl %%eax, %%eax")
	} else {
		e.expr(part.Low, "u64")
	}
	e.push()
	if part.High == nil {
		e.length(x, "%rax")
	} else {
		e.expr(part.High, "u64")
		if proof == "" {
			e.length(x, "%rcx")
			e.asm("cmpq %%rcx, %%rax")
			e.asm("ja %s", e.trap)
		}
	}
	e.pop("%rcx")
	if proof == "" {
		e.asm("cmpq %%rax, %%rcx")
		e.asm("ja %s", e.trap)
	}
	e.asm("subq %%rcx, %%rax")
	e.asm("imulq $%d, %%rcx", e.stride(x.typ))
	if embedded {
		e.pop("%rdx")
	} else {
		e.base(x, "%rdx")
	}
	e.asm("addq %%rdx, %%rcx")
	e.asm("pushq %%rcx")
	e.depth++
}

func viewRoot(name string) string {
	root, _, _ := strings.Cut(name, ".")
	return strings.TrimSuffix(root, "[]")
}

// A large record's hidden result address must not overlap a field
// borrowed for the duration of this call.
func passesField(call *ast.CallExpr, name string) bool {
	for _, arg := range call.Args {
		if part, ok := arg.(*ast.SliceExpr); ok {
			arg = part.X
		}
		if sel, ok := arg.(*ast.SelectorExpr); ok && viewRoot(arrayName(sel)) == name {
			return true
		}
	}
	return false
}
