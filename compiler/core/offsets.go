package core

import (
	"go/ast"
	"go/token"
	"strings"
)

// A run of complete iterations that only stores the current offset,
// increments the count and advances past a separator. Re-enter the original
// loop before any capacity branch, even if it just returns an error.
type offsetLoop struct {
	top, entry                string
	pos, count, input, output local
	limits                    []local
	value                     uint64
}

func (e *emitter) noteOffsetLoop(loop *ast.ForStmt, top string) {
	body := loop.Body.List
	if loop.Init != nil || loop.Post != nil || len(body) < 4 || len(e.scans) == 0 {
		return
	}
	scan := e.scans[len(e.scans)-1]
	if !scan.consume || scan.loop != body[len(body)-2] {
		return
	}
	// The scalar matcher has checked both the inner test and the
	// immediately following conditional increment.
	test, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || test.Op != token.LSS {
		return
	}
	idx, ok := test.X.(*ast.Ident)
	size, call := test.Y.(*ast.CallExpr)
	if !ok || !call || !named(size.Fun, "len") || len(size.Args) != 1 {
		return
	}
	input, ok := size.Args[0].(*ast.Ident)
	if !ok || !consumeMatch(body[len(body)-1], idx.Name, input.Name) {
		return
	}
	inc, ok := body[len(body)-3].(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC {
		return
	}
	count, ok := inc.X.(*ast.Ident)
	if !ok || count.Name == idx.Name {
		return
	}
	store, ok := body[len(body)-4].(*ast.AssignStmt)
	if !ok || store.Tok != token.ASSIGN || !named(store.Rhs[0], idx.Name) {
		return
	}
	dst, ok := store.Lhs[0].(*ast.IndexExpr)
	if !ok || !named(dst.Index, count.Name) {
		return
	}
	array, ok := dst.X.(*ast.Ident)
	if !ok {
		return
	}
	output := e.find(array.Name)
	n := e.find(count.Name)
	if output.typ != "u64" || output.count == 0 || n.typ != "u64" || n.count != 0 {
		return
	}
	o := offsetLoop{top: top, entry: top, pos: e.find(idx.Name), count: n, input: scan.data, output: output, value: scan.value}
	for _, stmt := range body[:len(body)-4] {
		branch, ok := stmt.(*ast.IfStmt)
		if !ok || branch.Init != nil || branch.Else != nil {
			return
		}
		cmp, ok := branch.Cond.(*ast.BinaryExpr)
		if !ok || cmp.Op != token.EQL || !named(cmp.X, count.Name) {
			return
		}
		length, ok := cmp.Y.(*ast.CallExpr)
		if !ok || !named(length.Fun, "len") || len(length.Args) != 1 {
			return
		}
		// Start after the last guard. A successful grow can enter the
		// packed loop immediately, using the new base and capacity.
		o.entry = e.afterIf[branch]
		if _, ok := length.Args[0].(*ast.Ident); !ok {
			return
		}
		_, limit := e.variable(length.Args[0])
		if limit != output {
			o.limits = append(o.limits, limit)
		}
	}
	e.offsets = append(e.offsets, o)
}

func (p Program) PackedOffsets(code string, avx2 bool) string {
	for _, fn := range p.Functions {
		for _, o := range fn.offsets {
			label := "\n" + o.entry + ":\n"
			code = strings.Replace(code, label, label+o.blocks(avx2), 1)
		}
	}
	return code
}

// rax holds the current field start. r9 advances independently over full
// vectors. The low set bit gives the next separator, in source order.
// On exit rax and rcx are exactly the state after the last complete field.
// A short suffix is scanned one byte at a time.
func (o offsetLoop) blocks(avx2 bool) string {
	const width = 64
	var b emitter
	slow, block, next, hit, save := o.top+"_scalar", o.top+"_block", o.top+"_next", o.top+"_hit", o.top+"_save"
	b.length(o.input, "%rdx")
	b.asm("subq $%d, %%rdx", width)
	b.asm("jb %s", slow)
	b.asm("movq %d(%%rbp), %%rax", o.pos.offset)
	b.asm("cmpq %%rdx, %%rax")
	b.asm("ja %s", slow)
	b.asm("movq %d(%%rbp), %%rcx", o.count.offset)
	b.length(o.output, "%r8")
	for _, limit := range o.limits {
		b.length(limit, "%r11")
		b.asm("cmpq %%r11, %%r8")
		b.asm("cmovaq %%r11, %%r8")
	}
	b.asm("cmpq %%r8, %%rcx")
	b.asm("jae %s", slow)
	b.base(o.input, "%rdi")
	b.base(o.output, "%rsi")
	b.asm("movq %%rax, %%r9")
	b.asm("movl $%d, %%r10d", o.value*0x01010101)
	b.asm("movd %%r10d, %%xmm0")
	if avx2 {
		b.asm("vpbroadcastb %%xmm0, %%ymm0")
		b.mark(block)
		b.asm("vpcmpeqb (%%rdi,%%r9), %%ymm0, %%ymm1")
		b.asm("vpcmpeqb 32(%%rdi,%%r9), %%ymm0, %%ymm2")
		b.asm("vpmovmskb %%ymm1, %%r10d")
		b.asm("vpmovmskb %%ymm2, %%r11d")
		b.asm("shlq $32, %%r11")
		b.asm("orq %%r11, %%r10")
	} else {
		b.asm("pshufd $0, %%xmm0, %%xmm0")
		b.mark(block)
		for lane := 0; lane < 4; lane++ {
			b.asm("movdqu %d(%%rdi,%%r9), %%xmm%d", lane*16, lane+1)
			b.asm("pcmpeqb %%xmm0, %%xmm%d", lane+1)
		}
		b.asm("pmovmskb %%xmm1, %%r10d")
		for lane := 1; lane < 4; lane++ {
			b.asm("pmovmskb %%xmm%d, %%r11d", lane+1)
			b.asm("shlq $%d, %%r11", lane*16)
			b.asm("orq %%r11, %%r10")
		}
	}
	b.asm("jz %s", next)
	b.mark(hit)
	b.asm("movq %%rax, (%%rsi,%%rcx,8)")
	b.asm("incq %%rcx")
	b.asm("bsfq %%r10, %%rax")
	b.asm("leaq 1(%%r9,%%rax), %%rax")
	b.asm("cmpq %%r8, %%rcx")
	b.asm("je %s", save)
	b.asm("leaq -1(%%r10), %%r11")
	b.asm("andq %%r11, %%r10")
	b.asm("jnz %s", hit)
	b.mark(next)
	b.asm("addq $%d, %%r9", width)
	b.asm("cmpq %%rdx, %%r9")
	b.asm("jbe %s", block)
	// If there is a partial block, finish the current field from the
	// first unexamined byte. Everything before r9 has already matched
	// or is part of this field. Never rescan a long unterminated field.
	b.asm("addq $%d, %%rdx", width)
	b.asm("cmpq %%rdx, %%rax")
	b.asm("je %s", save)
	b.asm("movq %%rax, (%%rsi,%%rcx,8)")
	b.asm("incq %%rcx")
	b.asm("movq %%r9, %%rax")
	tail := o.top + "_tail"
	b.mark(tail)
	b.asm("cmpq %%rdx, %%rax")
	b.asm("jae %s", save)
	b.asm("cmpb $%d, (%%rdi,%%rax)", o.value)
	b.asm("leaq 1(%%rax), %%rax")
	b.asm("jne %s", tail)
	b.mark(save)
	if avx2 {
		b.asm("vzeroupper")
	}
	b.asm("movq %%rax, %d(%%rbp)", o.pos.offset)
	b.asm("movq %%rcx, %d(%%rbp)", o.count.offset)
	b.asm("jmp %s", o.top)
	b.mark(slow)
	return b.out.String()
}
