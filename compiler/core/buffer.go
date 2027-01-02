package core

import (
	"go/ast"
	"go/token"
)

// Owned buffers share the slice representation, but the owner stays in
// its declaring block. Only temporary views can cross a function call.
type Buffer struct {
	Name    string `json:"name"`
	Element string `json:"element"`
	Stride  int    `json:"stride"`
	Line    int    `json:"line"`
	Cleanup string `json:"cleanup"`
}

func (e *emitter) declareBuffer(n *ast.ValueSpec, name string, a *ast.ArrayType) {
	if len(n.Values) != 0 {
		e.fail(n, "owned buffers start empty")
	}
	for _, symbol := range []string{"free", "realloc"} {
		if e.functions[symbol] != nil {
			e.fail(n, "function %s conflicts with the buffer allocator", symbol)
		}
	}
	typ := e.elementType(a.Elt)
	x := e.allocate(n, name, local{typ: typ, count: -1, owned: true}, 16)
	e.asm("movq $0, %d(%%rbp)", x.offset)
	e.asm("movq $0, %d(%%rbp)", x.offset+8)
	e.owners = append(e.owners, x)
	e.Buffers = append(e.Buffers, Buffer{name, typ, e.stride(typ), e.file.Position(n.Pos()).Line, "free on normal scope exit"})
}

// Emit cleanup on each control-flow edge leaving an owning scope. Do not
// change the lexical stack here: another branch can still use the owner.
func (e *emitter) release(from int, result bool) {
	if from == len(e.owners) {
		return
	}
	if result {
		e.asm("subq $16, %%rsp")
		e.asm("movq %%rax, (%%rsp)")
	}
	for i := len(e.owners) - 1; i >= from; i-- {
		e.base(e.owners[i], "%rdi")
		if e.owners[i].typ == "File" {
			e.asm("call .Lcore_closeFile")
		} else {
			e.asm("call free@PLT")
		}
	}
	if result {
		e.asm("movq (%%rsp), %%rax")
		e.asm("addq $16, %%rsp")
	}
}

// Growth has to be tested directly. It cannot move a buffer in the
// middle of an assignment or while evaluating arguments to a call.
func (e *emitter) growthCondition(n ast.Expr, other string) bool {
	negated := false
	n = ast.Unparen(n)
	if unary, ok := n.(*ast.UnaryExpr); ok && unary.Op == token.NOT {
		negated = true
		n = ast.Unparen(unary.X)
	}
	call, ok := n.(*ast.CallExpr)
	if !ok || !named(call.Fun, "grow") {
		return false
	}
	if len(call.Args) != 2 || call.Ellipsis.IsValid() {
		e.fail(call, "expected grow(buffer, length)")
	}
	_, x := e.variable(call.Args[0])
	if !x.owned {
		e.fail(call, "grow requires a local owned buffer")
	}
	done := e.newLabel()
	success, fail := done, other
	if negated {
		success, fail = fail, success
	}
	e.expr(call.Args[1], "u64")
	e.asm("cmpq %d(%%rbp), %%rax", x.offset+8)
	e.asm("jbe %s", success)
	// Avoid realloc(p, 0) and reject byte sizes above PTRDIFF_MAX.
	stride := e.stride(x.typ)
	e.asm("movabsq $%d, %%rcx", uint64(1<<63-1)/uint64(stride))
	e.asm("cmpq %%rcx, %%rax")
	e.asm("ja %s", fail)
	e.asm("imulq $%d, %%rax, %%rsi", stride)
	e.base(x, "%rdi")
	e.asm("pushq %%rax")
	e.asm("pushq %%rsi")
	e.asm("call realloc@PLT")
	e.asm("popq %%rcx")
	e.asm("popq %%rdx")
	e.asm("testq %%rax, %%rax")
	e.asm("jz %s", fail)
	// Publish the new pointer and length only after successful allocation.
	e.asm("movq %%rax, %d(%%rbp)", x.offset)
	e.asm("imulq $%d, %d(%%rbp), %%rsi", stride, x.offset+8)
	e.asm("movq %%rdx, %d(%%rbp)", x.offset+8)
	e.asm("leaq (%%rax,%%rsi), %%rdi")
	e.asm("subq %%rsi, %%rcx")
	e.asm("xorl %%eax, %%eax")
	e.asm("rep stosb")
	if negated {
		e.asm("jmp %s", success)
	}
	e.mark(done)
	return true
}
