package core

import (
	"go/ast"
	"go/token"
	"strings"
)

type byteCountLoop struct {
	start, tail string
}

// Match only a zero-based count of one byte with no other observable
// effects. The loop may be followed by reads of both count and index.
func (e *emitter) byteCount(n *ast.ForStmt, array, idx, total string, value *ast.BasicLit) bool {
	data := e.find(array)
	if data.count < 0 {
		note(&e.Reads, array)
	}
	e.Loops++
	e.bound(n, array, idx, "guarded", "count full byte vectors inside the slice and scan the exact suffix individually")
	loop := byteCountLoop{e.newLabel(), e.newLabel()}
	if e.collect {
		e.counts = append(e.counts, loop)
	}
	done := e.newLabel()
	e.base(data, "%rdi")
	e.length(data, "%rcx")
	e.asm("xorl %%eax, %%eax")
	e.asm("xorl %%edx, %%edx")
	e.asm("movl $%d, %%r8d", e.number(value)*0x01010101)
	e.asm("movd %%r8d, %%xmm0")
	e.asm("pshufd $0, %%xmm0, %%xmm0")
	e.asm("pxor %%xmm1, %%xmm1")
	e.asm("pxor %%xmm2, %%xmm2")
	e.mark(loop.start)
	e.out.WriteString(loop.blocks(1))
	e.mark(loop.tail)
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jae %s", done)
	e.asm("cmpb $%d, (%%rdi,%%rax)", e.number(value))
	e.asm("sete %%r8b")
	e.asm("movzbq %%r8b, %%r8")
	e.asm("addq %%r8, %%rdx")
	e.asm("incq %%rax")
	e.asm("jmp %s", loop.tail)
	e.mark(done)
	e.asm("movq %%rax, %d(%%rbp)", e.find(idx).offset)
	e.asm("movq %%rdx, %d(%%rbp)", e.find(total).offset)
	return true
}

// Subtracting a matching mask byte (0xff) increments its lane. At most
// four increments precede each horizontal sum, so no byte can overflow.
func (loop byteCountLoop) blocks(vectors int) string {
	var b emitter
	width := 16 * vectors
	next := loop.start + "_next"
	b.asm("movq %%rcx, %%r8")
	b.asm("andq $-%d, %%r8", width)
	b.asm("cmpq %%r8, %%rax")
	b.asm("jae %s", loop.start+"_sum")
	b.mark(next)
	b.asm("pxor %%xmm3, %%xmm3")
	for i := 0; i < vectors; i++ {
		b.asm("movdqu %d(%%rdi,%%rax), %%xmm4", i*16)
		b.asm("pcmpeqb %%xmm0, %%xmm4")
		b.asm("psubb %%xmm4, %%xmm3")
	}
	b.asm("psadbw %%xmm1, %%xmm3")
	b.asm("paddq %%xmm3, %%xmm2")
	b.asm("addq $%d, %%rax", width)
	b.asm("cmpq %%r8, %%rax")
	b.asm("jb %s", next)
	b.mark(loop.start + "_sum")
	b.asm("movhlps %%xmm2, %%xmm3")
	b.asm("paddq %%xmm3, %%xmm2")
	b.asm("movq %%xmm2, %%rdx")
	return b.out.String()
}

func (p Program) UnrollCounts(code string) string {
	for _, fn := range p.Functions {
		for _, l := range fn.counts {
			code = strings.Replace(code, l.start+":\n"+l.blocks(1), l.start+":\n"+l.blocks(4), 1)
		}
	}
	return code
}

// Accumulate 32 groups of four vectors independently before widening.
// Even on an all-match block the merged byte lanes reach only 128.
// Leave any incomplete block to the regular vector loop and scalar tail.
func (p Program) BatchCounts(code string) string {
	for _, fn := range p.Functions {
		for _, l := range fn.counts {
			var b emitter
			block, next, rest := l.start+"_batch", l.start+"_inner", l.start+"_rest"
			b.asm("movq %%rcx, %%r8")
			b.asm("andq $-2048, %%r8")
			b.asm("jz %s", rest)
			b.mark(block)
			b.asm("leaq 2048(%%rax), %%r9")
			for i := 3; i < 7; i++ {
				b.asm("pxor %%xmm%d, %%xmm%d", i, i)
			}
			b.mark(next)
			for i := 0; i < 4; i++ {
				b.asm("movdqu %d(%%rdi,%%rax), %%xmm7", i*16)
				b.asm("pcmpeqb %%xmm0, %%xmm7")
				b.asm("psubb %%xmm7, %%xmm%d", i+3)
			}
			b.asm("addq $64, %%rax")
			b.asm("cmpq %%r9, %%rax")
			b.asm("jb %s", next)
			b.asm("paddb %%xmm4, %%xmm3")
			b.asm("paddb %%xmm6, %%xmm5")
			b.asm("paddb %%xmm5, %%xmm3")
			b.asm("psadbw %%xmm1, %%xmm3")
			b.asm("paddq %%xmm3, %%xmm2")
			b.asm("cmpq %%r8, %%rax")
			b.asm("jb %s", block)
			b.mark(rest)
			label := l.start + ":\n"
			code = strings.Replace(code, label, label+b.out.String(), 1)
		}
	}
	return code
}

func (c *compiler) countValue(array, idx, total string, test *ast.BinaryExpr, body ast.Stmt) *ast.BasicLit {
	if test.Op != token.EQL || !indexed(test.X, array, idx) || idx == total {
		return nil
	}
	value, ok := test.Y.(*ast.BasicLit)
	if !ok || value.Kind != token.INT || c.number(value) > 255 {
		return nil
	}
	inc, ok := body.(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC || !named(inc.X, total) {
		return nil
	}
	return value
}
