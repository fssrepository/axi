package core

import "go/ast"

// A callback is a typed, borrowed function parameter. It has no captured
// state and cannot be fabricated from a numeric value or stored in a record.
type Signature struct {
	Params []Parameter `json:"parameters"`
	Result string      `json:"result"`
}

func (c *compiler) resultType(r *ast.FieldList) string {
	if r == nil {
		return "void"
	}
	if len(r.List) != 1 || len(r.List[0].Names) != 0 {
		c.fail(r, "expected one result")
	}
	return c.elementType(r.List[0].Type)
}

func (c *compiler) parameter(t ast.Expr) Parameter {
	switch v := t.(type) {
	case *ast.ArrayType:
		if v.Len != nil && !named(v.Len, "mut") {
			c.fail(v, "parameter requires [] or [mut]")
		}
		return Parameter{Type: "[]" + c.elementType(v.Elt), Mutable: v.Len != nil}
	case *ast.FuncType:
		sig := &Signature{Result: c.resultType(v.Results)}
		for _, field := range v.Params.List {
			if len(field.Names) > 1 {
				c.fail(field, "expected one callback argument type")
			}
			sig.Params = append(sig.Params, c.parameter(field.Type))
		}
		return Parameter{Type: "fn", Callback: sig}
	default:
		return Parameter{Type: c.elementType(t)}
	}
}

func compatible(want, got *Signature) bool {
	if want == nil || got == nil {
		return want == got
	}
	if want.Result != got.Result || len(want.Params) != len(got.Params) {
		return false
	}
	for i, p := range want.Params {
		q := got.Params[i]
		if p.Type != q.Type || p.Mutable != q.Mutable || !compatible(p.Callback, q.Callback) {
			return false
		}
	}
	return true
}

func (e *emitter) callable(name string) *Function {
	if sig := e.find(name).callback; sig != nil {
		return &Function{Name: name, Params: sig.Params, Result: sig.Result}
	}
	return e.functions[name]
}

func (e *emitter) callbackValue(n ast.Expr, want *Signature) {
	id, ok := ast.Unparen(n).(*ast.Ident)
	if !ok {
		e.fail(n, "expected a function name or callback parameter")
	}
	fn := e.callable(id.Name)
	if fn == nil || !compatible(want, &Signature{Params: fn.Params, Result: fn.Result}) {
		e.fail(n, "incompatible callback %s", id.Name)
	}
	if v := e.find(id.Name); v.callback != nil {
		e.asm("movq %d(%%rbp), %%rax", v.offset)
	} else {
		note(&e.References, fn.Name)
		e.asm("leaq %s(%%rip), %%rax", fn.Name)
	}
}
