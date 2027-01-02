package core

import (
	"go/ast"
	"go/token"
)

// A zero-based prefix copy with a private induction variable. Mutable
// slice arguments must be disjoint, and distinct locals own their storage.
// If the requested length is invalid, keep all writes that would precede
// the first failing index in the original loop.
func (e *emitter) prefixCopy(loop *ast.ForStmt) bool {
	init, ok := loop.Init.(*ast.AssignStmt)
	if !ok || init.Tok != token.DEFINE || len(init.Lhs) != 1 || len(init.Rhs) != 1 || len(loop.Body.List) != 1 {
		return false
	}
	id, ok := init.Lhs[0].(*ast.Ident)
	if !ok || e.find(id.Name).typ != "" || e.functions[id.Name] != nil || e.records[id.Name] != nil {
		return false
	}
	zero, ok := init.Rhs[0].(*ast.CallExpr)
	if !ok || !named(zero.Fun, "u64") || len(zero.Args) != 1 || zero.Ellipsis.IsValid() || !constant(zero.Args[0], "0") {
		return false
	}
	test, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || test.Op != token.LSS || !named(test.X, id.Name) {
		return false
	}
	length, ok := test.Y.(*ast.Ident)
	if !ok {
		return false
	}
	count := e.find(length.Name)
	if count.typ != "u64" || count.count != 0 {
		return false
	}
	post, ok := loop.Post.(*ast.IncDecStmt)
	if !ok || post.Tok != token.INC || !named(post.X, id.Name) {
		return false
	}
	store, ok := loop.Body.List[0].(*ast.AssignStmt)
	if !ok || store.Tok != token.ASSIGN || len(store.Lhs) != 1 || len(store.Rhs) != 1 {
		return false
	}
	source, ok := store.Rhs[0].(*ast.IndexExpr)
	if !ok || !named(source.Index, id.Name) {
		return false
	}
	target, ok := store.Lhs[0].(*ast.IndexExpr)
	if !ok || !named(target.Index, id.Name) {
		return false
	}
	// Field views can share an owner and have computed base addresses.
	if _, ok := source.X.(*ast.Ident); !ok {
		return false
	}
	if _, ok := target.X.(*ast.Ident); !ok {
		return false
	}
	in, src := e.variable(source.X)
	out, dst := e.variable(target.X)
	if in == out || src.count == 0 || dst.count == 0 || src.typ != dst.typ || dst.readOnly {
		return false
	}
	e.name(id)
	if src.count < 0 {
		note(&e.Reads, in)
	}
	if dst.count < 0 {
		note(&e.Writes, out)
	}
	e.bound(source, in, id.Name, "guarded", "copy only the common valid prefix and trap on excess")
	e.bound(target, out, id.Name, "guarded", "copy only the common valid prefix and trap on excess")
	e.Loops++
	done := e.newLabel()
	e.asm("movq %d(%%rbp), %%rax", count.offset)
	e.asm("testq %%rax, %%rax")
	e.asm("jz %s", done)
	e.length(src, "%rdx")
	e.length(dst, "%rcx")
	e.asm("cmpq %%rcx, %%rdx")
	e.asm("cmovaq %%rcx, %%rdx")
	e.asm("cmpq %%rax, %%rdx")
	e.asm("cmovaq %%rax, %%rdx")
	e.base(src, "%rsi")
	e.base(dst, "%rdi")
	e.asm("imulq $%d, %%rdx, %%rcx", e.stride(dst.typ))
	e.asm("rep movsb")
	e.asm("cmpq %%rax, %%rdx")
	e.asm("jb %s", e.trap)
	e.mark(done)
	return true
}
