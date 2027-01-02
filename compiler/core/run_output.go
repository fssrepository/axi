package core

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"
)

// A run reduction may also be the entire function. Only remove the frame
// when the sole guard protects both stores, all state starts at zero and the
// caller observes exactly the two fields in order. The loop itself has
// already passed noteRun. Accept both supported index initializers.
func (p Program) directRunOutput(fn *Function) bool {
	args, body := fn.Params, fn.body.List
	if len(args) != 3 || args[0].Type != "[]i32" || args[1].Type != "i32" ||
		args[2].Type != "[]u64" || !args[2].Mutable || fn.Result != "u32" ||
		len(fn.runs) != 1 || (len(body) != 7 && len(body) != 8) {
		return false
	}
	out := args[2].Name
	guard, ok := body[0].(*ast.IfStmt)
	if !ok || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 ||
		!constant(onlyReturn(guard.Body.List[0]), "0") {
		return false
	}
	test, ok := guard.Cond.(*ast.BinaryExpr)
	if !ok || test.Op != token.LSS || !constant(test.Y, "2") {
		return false
	}
	size, ok := test.X.(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") || len(size.Args) != 1 || !named(size.Args[0], out) {
		return false
	}
	pos := len(body) - 4
	loop, ok := body[pos].(*ast.ForStmt)
	if !ok || (loop.Init == nil) != (pos == 4) {
		return false
	}
	cur, idx, typ := reductionInputs(loop, body[2:pos])
	if cur == "" || typ != "u64" || loopInput(loop, idx) == nil {
		return false
	}
	best, name := zeroLocal(body[1])
	record := p.Records[name]
	if record == nil || len(record.Fields) != 2 {
		return false
	}
	// zeroPrefix also established that start immediately precedes count.
	for i, field := range record.Fields {
		lhs, rhs := assignment(body[pos+1+i])
		dest, ok := lhs.(*ast.IndexExpr)
		if !ok || !named(dest.X, out) || !constant(dest.Index, strconv.Itoa(i)) {
			return false
		}
		value, ok := rhs.(*ast.SelectorExpr)
		if !ok || !named(value.X, best) || value.Sel.Name != field.Name || field.Type != "u64" {
			return false
		}
	}
	return constant(onlyReturn(body[pos+3]), "1")
}

func (p Program) runFrame(fn *Function, before, after string) (string, string, bool) {
	entry := "\n" + fn.Name + ":"
	exit := ".size " + fn.Name + ", .-" + fn.Name + "\n"
	head, _, found := strings.Cut(before, entry+"\n")
	_, tail, end := strings.Cut(after, exit)
	if !found || !end || !p.directRunOutput(fn) {
		return before, after, false
	}
	return head + entry, exit + tail, true
}
