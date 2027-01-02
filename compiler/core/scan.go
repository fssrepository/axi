package core

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

// Match only a forward search with one observable effect, advancing i.
// The left test dominates the load. An initial i >= len skips every load
// and leaves i unchanged, including on an empty slice with a null base.
func (e *emitter) byteScan(loop *ast.ForStmt, tail []ast.Stmt) int {
	if loop.Init != nil || loop.Post != nil || len(loop.Body.List) != 1 {
		return 0
	}
	cond, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.LAND {
		return 0
	}
	guard, ok := cond.X.(*ast.BinaryExpr)
	if !ok || guard.Op != token.LSS {
		return 0
	}
	idx, ok := guard.X.(*ast.Ident)
	if !ok {
		return 0
	}
	i := e.find(idx.Name)
	if i.typ != "u64" || i.count != 0 {
		return 0
	}
	size, ok := guard.Y.(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") || len(size.Args) != 1 || size.Ellipsis.IsValid() {
		return 0
	}
	array, ok := size.Args[0].(*ast.Ident)
	if !ok {
		return 0
	}
	data := e.find(array.Name)
	if data.typ != "u8" || data.count == 0 {
		return 0
	}
	test, ok := cond.Y.(*ast.BinaryExpr)
	if !ok || test.Op != token.NEQ || !indexed(test.X, array.Name, idx.Name) {
		return 0
	}
	value, ok := test.Y.(*ast.BasicLit)
	if !ok || value.Kind != token.INT || e.number(value) > 255 {
		return 0
	}
	inc, ok := loop.Body.List[0].(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC || !named(inc.X, idx.Name) {
		return 0
	}
	// Consume a separator exactly when the original code would. The
	// loop exit already distinguishes a match from exhaustion.
	consume := len(tail) > 0 && consumeMatch(tail[0], idx.Name, array.Name)
	if data.count < 0 {
		note(&e.Reads, array.Name)
	}
	e.Loops++
	e.bound(loop, array.Name, idx.Name, "guarded", "search starts below length and reads at most the remaining bytes")
	start, done := e.newLabel(), e.newLabel()
	e.asm("movq %d(%%rbp), %%rax", i.offset)
	e.length(data, "%rdx")
	e.asm("cmpq %%rdx, %%rax")
	e.asm("jae %s", done)
	e.base(data, "%rdi")
	e.mark(start)
	e.asm("cmpb $%d, (%%rdi,%%rax)", e.number(value))
	if consume {
		// LEA preserves the comparison flags.
		e.asm("leaq 1(%%rax), %%rax")
	}
	e.asm("je %s", done)
	if !consume {
		e.asm("incq %%rax")
	}
	e.asm("cmpq %%rdx, %%rax")
	e.asm("jb %s", start)
	e.mark(done)
	e.asm("movq %%rax, %d(%%rbp)", i.offset)
	if e.collect && e.functions["memchr"] == nil {
		e.scans = append(e.scans, byteSearch{start, done, data, e.number(value), consume, loop})
	}
	if consume {
		return 2
	}
	return 1
}

func consumeMatch(stmt ast.Stmt, index, array string) bool {
	next, ok := stmt.(*ast.IfStmt)
	if !ok || next.Init != nil || next.Else != nil || len(next.Body.List) != 1 {
		return false
	}
	cmp, ok := next.Cond.(*ast.BinaryExpr)
	if !ok || cmp.Op != token.LSS || !named(cmp.X, index) {
		return false
	}
	size, ok := cmp.Y.(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") || size.Ellipsis.IsValid() || len(size.Args) != 1 || !named(size.Args[0], array) {
		return false
	}
	step, ok := next.Body.List[0].(*ast.IncDecStmt)
	return ok && step.Tok == token.INC && named(step.X, index)
}

type byteSearch struct {
	start, done string
	data        local
	value       uint64
	consume     bool
	loop        *ast.ForStmt
}

// The register loop and the library call leave the same index in rax.
// Reload the base or length after the call because all argument registers
// are caller-saved. Never form a pointer for an empty range.
func (p Program) LibrarySearch(code string, locate, consume bool) string {
	for _, fn := range p.Functions {
		for _, s := range fn.scans {
			if (s.consume && !consume) || (!s.consume && !locate) {
				continue
			}
			first, last := "\n"+s.start+":\n", "\n"+s.done+":\n"
			before, rest, found := strings.Cut(code, first)
			if !found {
				continue
			}
			_, after, found := strings.Cut(rest, last)
			if !found {
				continue
			}
			var b emitter
			b.asm("subq %%rax, %%rdx")
			b.asm("addq %%rax, %%rdi")
			b.asm("movl $%d, %%esi", s.value)
			b.asm("call memchr@PLT")
			b.asm("testq %%rax, %%rax")
			b.asm("jz %s", s.start)
			b.base(s.data, "%rcx")
			b.asm("subq %%rcx, %%rax")
			if s.consume {
				b.asm("incq %%rax")
			}
			b.asm("jmp %s", s.done)
			b.mark(s.start)
			b.length(s.data, "%rax")
			code = fmt.Sprintf("%s\n%s%s:\n%s", before, b.out.String(), s.done, after)
		}
	}
	return code
}
