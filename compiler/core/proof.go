package core

import (
	"go/ast"
	"go/token"
	"strings"
)

// LengthBound is a source-level postcondition for normal returns. Each
// rule derives 0 <= result <= len(parameter), never a strict inequality.
// Recompute the premises from this compilation unit, including imports.
type LengthBound struct {
	Postcondition string `json:"postcondition"`
	Parameter     string `json:"parameter"`
	Rule          string `json:"rule"`
	From          string `json:"from,omitempty"`
	Match         *uint8 `json:"match_byte,omitempty"`
	Invariant     string `json:"invariant,omitempty"`
}

func onlyReturn(s ast.Stmt) ast.Expr {
	r, ok := s.(*ast.ReturnStmt)
	if !ok || len(r.Results) != 1 {
		return nil
	}
	return ast.Unparen(r.Results[0])
}

// Induction for a loop with a single optional increment. Both locals
// start at zero. From count <= i < len, adding zero or one to count and
// one to i preserves count <= i <= len without unsigned wrap. The loop
// exits at i == len. A second write or a changed return breaks the rule.
func (c *compiler) countBound(body []ast.Stmt, param Parameter) *LengthBound {
	if (len(body) != 4 && len(body) != 3) || param.Type != "[]u8" {
		return nil
	}
	pos := len(body) - 2
	loop, ok := body[pos].(*ast.ForStmt)
	if !ok || (loop.Init == nil) != (pos == 2) {
		return nil
	}
	total, idx, typ := reductionInputs(loop, body[:pos])
	if typ != "u64" || idx == "" || !named(onlyReturn(body[pos+1]), total) {
		return nil
	}
	array, test, step := reductionShape(loop, idx)
	if array == nil || array.Name != param.Name {
		return nil
	}
	literal := c.countValue(param.Name, idx, total, test, step)
	if literal == nil {
		return nil
	}
	value := uint8(c.number(literal))
	return &LengthBound{Parameter: param.Name, Rule: "byte-count/v1", Match: &value, Invariant: "count equals matches in the processed prefix and count <= index <= length"}
}

func unaryCall(x ast.Expr, array string) string {
	call, ok := ast.Unparen(x).(*ast.CallExpr)
	if !ok || len(call.Args) != 1 || call.Ellipsis.IsValid() || !named(ast.Unparen(call.Args[0]), array) {
		return ""
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func (c *compiler) boundedCall(x ast.Expr, array string) string {
	name := unaryCall(x, array)
	if fn := c.functions[name]; fn != nil && fn.ResultBound != nil {
		return name
	}
	return ""
}

// Propagate only along direct calls on the same input. A worklist of
// reverse edges handles forward references and leaves cycles unresolved.
func (c *compiler) deriveBounds(functions []*Function) {
	type edge struct {
		caller *Function
		rule   string
	}
	callers := map[string][]edge{}
	var ready []*Function
	for _, fn := range functions {
		if fn.Result != "u64" || len(fn.Params) != 1 || !strings.HasPrefix(fn.Params[0].Type, "[]") {
			continue
		}
		p := fn.Params[0]
		body := fn.body.List
		if len(body) == 1 {
			x := onlyReturn(body[0])
			rule := "forward/v1"
			if diff, ok := x.(*ast.BinaryExpr); ok && diff.Op == token.SUB && unaryCall(diff.X, p.Name) == "len" {
				rule = "remaining/v1"
				x = diff.Y
			}
			name := unaryCall(x, p.Name)
			if name == "len" && rule == "forward/v1" {
				fn.ResultBound = &LengthBound{Parameter: p.Name, Rule: "length/v1"}
			} else if name != "" {
				callers[name] = append(callers[name], edge{fn, rule})
			}
		} else {
			fn.ResultBound = c.countBound(body, p)
		}
		if fn.ResultBound != nil {
			ready = append(ready, fn)
		}
	}
	for len(ready) > 0 {
		fn := ready[0]
		ready = ready[1:]
		fn.ResultBound.Postcondition = "0 <= result <= len(" + fn.ResultBound.Parameter + ")"
		for _, e := range callers[fn.Name] {
			e.caller.ResultBound = &LengthBound{Parameter: e.caller.Params[0].Name, Rule: e.rule, From: fn.Name}
			ready = append(ready, e.caller)
		}
	}
}
