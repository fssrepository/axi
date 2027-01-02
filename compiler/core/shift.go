package core

import (
	"go/ast"
	"go/token"
)

func named(x ast.Expr, name string) bool {
	id, ok := x.(*ast.Ident)
	return ok && id.Name == name
}

func constant(x ast.Expr, value string) bool {
	lit, ok := x.(*ast.BasicLit)
	return ok && lit.Kind == token.INT && lit.Value == value
}

func predecessor(x ast.Expr, array, index string) bool {
	elem, ok := x.(*ast.IndexExpr)
	if !ok || !named(elem.X, array) {
		return false
	}
	sub, ok := elem.Index.(*ast.BinaryExpr)
	return ok && sub.Op == token.SUB && named(sub.X, index) && constant(sub.Y, "1")
}

// Recognize a backwards shift by one. Only the index and destination change.
// No calls, computed indices, aliasing views or extra writes are permitted.
func (e *emitter) recordShift(group []ast.Stmt) bool {
	n, ok := group[1].(*ast.ForStmt)
	if !ok {
		return false
	}
	test, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || test.Op != token.LAND || n.Init != nil || n.Post != nil || len(n.Body.List) != 2 {
		return false
	}
	guard, ok := test.X.(*ast.BinaryExpr)
	if !ok || guard.Op != token.GTR || !constant(guard.Y, "0") {
		return false
	}
	idx, ok := guard.X.(*ast.Ident)
	if !ok {
		return false
	}
	index := e.find(idx.Name)
	if index.typ != "u64" || index.count != 0 {
		return false
	}
	dec, ok := n.Body.List[1].(*ast.IncDecStmt)
	if !ok || dec.Tok != token.DEC || !named(dec.X, idx.Name) {
		return false
	}
	move, ok := n.Body.List[0].(*ast.AssignStmt)
	if !ok || move.Tok != token.ASSIGN || len(move.Lhs) != 1 || len(move.Rhs) != 1 {
		return false
	}
	dst, ok := move.Lhs[0].(*ast.IndexExpr)
	if !ok || !named(dst.Index, idx.Name) {
		return false
	}
	array, ok := dst.X.(*ast.Ident)
	if !ok || !predecessor(move.Rhs[0], array.Name, idx.Name) {
		return false
	}
	rows := e.find(array.Name)
	layout := e.records[rows.typ]
	if layout == nil || layout.Size != 16 || rows.count == 0 || rows.readOnly {
		return false
	}
	cmp, ok := test.Y.(*ast.BinaryExpr)
	if !ok || cmp.Op.Precedence() != 3 {
		return false
	}
	left, ok := cmp.X.(*ast.SelectorExpr)
	if !ok || !predecessor(left.X, array.Name, idx.Name) {
		return false
	}
	right, ok := cmp.Y.(*ast.SelectorExpr)
	if !ok || right.Sel.Name != left.Sel.Name {
		return false
	}
	id, ok := right.X.(*ast.Ident)
	if !ok {
		return false
	}
	item := e.find(id.Name)
	if item.typ != rows.typ || item.count != 0 ||
		!transfer(group[0], id.Name, array.Name, idx.Name, true) ||
		!transfer(group[2], id.Name, array.Name, idx.Name, false) {
		return false
	}
	if field, found := e.lookupField(rows.typ, left.Sel.Name); found && field.Count == 0 && (field.Type == "i32" || field.Type == "u32") {
		if rows.count < 0 {
			note(&e.Reads, array.Name)
			note(&e.Writes, array.Name)
		}
		e.bound(n, array.Name, idx.Name, "guarded", "initial index check, then decrement only above zero")
		if e.collect && field.Type == "i32" && cmp.Op == token.GTR {
			if e.insertions == nil {
				e.insertions = make(map[*ast.ForStmt]insertion)
			}
			e.insertions[n] = insertion{array.Name, idx.Name, id.Name, field.Offset}
		}
		e.emitShift(rows, index, item, field.Offset, conditionCode(cmp.Op, field.Type == "i32"))
		return true
	}
	return false
}

// Match item = rows[j] or the reverse assignment without evaluating
// expressions twice or accepting a different array or index.
func transfer(stmt ast.Stmt, item, array, index string, load bool) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || assign.Tok != token.ASSIGN || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
		return false
	}
	local, element := assign.Lhs[0], assign.Rhs[0]
	if !load {
		local, element = element, local
	}
	slot, ok := element.(*ast.IndexExpr)
	return ok && named(local, item) && named(slot.X, array) && named(slot.Index, index)
}

func (e *emitter) emitShift(rows, index, item local, offset int, cc string) {
	loop, done := e.newLabel(), e.newLabel()
	e.Loops++
	e.asm("movq %d(%%rbp), %%rax", index.offset)
	e.length(rows, "%rcx")
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jae %s", e.trap)
	e.base(rows, "%rsi")
	e.asm("movq %%rax, %%rdi")
	e.asm("shlq $4, %%rdi")
	e.asm("addq %%rdi, %%rsi")
	e.asm("movdqu (%%rsi), %%xmm1")
	e.asm("movl %d(%%rsi), %%edx", offset)
	e.asm("movdqu %%xmm1, %d(%%rbp)", item.offset)
	// The initial read established j < len. While j > 0, both j and
	// j-1 are valid and decrementing j preserves the upper bound.
	e.asm("testq %%rax, %%rax")
	e.asm("jz %s", done)
	e.mark(loop)
	e.asm("cmpl %%edx, %d(%%rsi)", offset-16)
	e.asm("jn%s %s", cc, done)
	e.asm("movdqu -16(%%rsi), %%xmm0")
	e.asm("movdqu %%xmm0, (%%rsi)")
	e.asm("subq $16, %%rsi")
	e.asm("decq %%rax")
	e.asm("jnz %s", loop)
	e.mark(done)
	e.asm("movdqu %%xmm1, (%%rsi)")
	e.asm("movq %%rax, %d(%%rbp)", index.offset)
}
