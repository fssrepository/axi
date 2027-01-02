package core

import (
	"go/ast"
	"go/token"
	"strings"
)

// Only the final values of these private counters are observable. The
// loop has one write, no calls and no other read of the record. A byte
// always indexes the first 256 counters, so no trap can interrupt a group.
func (e *emitter) histogram(n *ast.ForStmt) bool {
	step := loopIncrement(n)
	if step == nil {
		return false
	}
	i := e.find(step.Name)
	if i.typ != "u64" || i.count != 0 {
		return false
	}
	input := loopInput(n, step.Name)
	if input == nil {
		return false
	}
	data := e.find(input.Name)
	if data.typ != "u8" || data.count == 0 {
		return false
	}
	inc, ok := n.Body.List[0].(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC {
		return false
	}
	dst, ok := inc.X.(*ast.IndexExpr)
	if !ok || !indexed(dst.Index, input.Name, step.Name) {
		return false
	}
	sel, ok := dst.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	record := e.find(id.Name)
	field, ok := e.lookupField(record.typ, sel.Sel.Name)
	if !ok || record.count != 0 || field.Type != "u64" || field.Count < 256 {
		return false
	}

	if data.count < 0 {
		note(&e.Reads, input.Name)
	}
	e.Loops++
	e.bound(dst.Index, input.Name, step.Name, "static", "unit step under the input length guard")
	e.bound(dst, arrayName(sel), "", "static", "u8 range fits fixed array")
	e.base(data, "%rdi")
	e.length(data, "%rcx")
	e.asm("leaq %d(%%rbp), %%rsi", record.offset+field.Offset)
	e.asm("movq %d(%%rbp), %%rax", i.offset)
	start, tail, done := e.newLabel(), e.newLabel(), e.newLabel()
	if e.collect {
		e.histograms = append(e.histograms, start)
	}
	e.mark(start)
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jae %s", done)
	e.mark(tail)
	e.asm("movzbq (%%rdi,%%rax), %%rdx")
	e.asm("incq (%%rsi,%%rdx,8)")
	e.asm("incq %%rax")
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jb %s", tail)
	e.mark(done)
	e.asm("movq %%rax, %d(%%rbp)", i.offset)
	return true
}

const tableBytes = 256 * 8

// The first table retains the original counters. Extra tables start at
// zero. Addition modulo 2^64 permits regrouping even for nonzero seeds.
// Only stack temporaries are split, never the record's public layout.
func histogramBlocks(start string, tables, width int) string {
	var b emitter
	tail, loop := start+"_tail", start+"_group"
	b.asm("movq %%rcx, %%rdx")
	b.asm("subq %%rax, %%rdx")
	b.asm("jb %s", tail)
	scratch := (tables - 1) * tableBytes
	if scratch > 0 {
		b.asm("cmpq $256, %%rdx")
		b.asm("jb %s", tail)
	}
	b.asm("andq $-%d, %%rdx", width)
	b.asm("jz %s", tail)
	b.asm("addq %%rax, %%rdx")
	if scratch > 0 {
		b.asm("subq $%d, %%rsp", scratch)
		b.asm("movq %%rdi, %%r8")
		b.asm("movq %%rcx, %%r9")
		b.asm("movq %%rax, %%r10")
		b.asm("movq %%rsp, %%rdi")
		b.asm("movl $%d, %%ecx", scratch/8)
		b.asm("xorl %%eax, %%eax")
		b.asm("rep stosq")
		b.asm("movq %%r10, %%rax")
		b.asm("movq %%r9, %%rcx")
		b.asm("movq %%r8, %%rdi")
	}
	b.mark(loop)
	for j := 0; j < width; j += 4 {
		for k := 0; k < 4; k++ {
			b.asm("movzbq %d(%%rdi,%%rax), %%r%d", j+k, 8+k)
		}
		for k := 0; k < 4; k++ {
			if which := k % tables; which == 0 {
				b.asm("incq (%%rsi,%%r%d,8)", 8+k)
			} else {
				b.asm("incq %d(%%rsp,%%r%d,8)", (which-1)*tableBytes, 8+k)
			}
		}
	}
	b.asm("addq $%d, %%rax", width)
	b.asm("cmpq %%rdx, %%rax")
	b.asm("jb %s", loop)
	if scratch > 0 {
		b.asm("xorl %%edx, %%edx")
		b.mark(start + "_merge")
		b.asm("movdqu (%%rsi,%%rdx), %%xmm0")
		for off := 0; off < scratch; off += tableBytes {
			b.asm("paddq %d(%%rsp,%%rdx), %%xmm0", off)
		}
		b.asm("movdqu %%xmm0, (%%rsi,%%rdx)")
		b.asm("addq $16, %%rdx")
		b.asm("cmpq $%d, %%rdx", tableBytes)
		b.asm("jb %s", start+"_merge")
		b.asm("addq $%d, %%rsp", scratch)
	}
	b.mark(tail)
	return b.out.String()
}

func (p Program) GroupHistograms(code string, tables, width int) string {
	for _, fn := range p.Functions {
		if fn.Frame+(tables-1)*tableBytes > 65536 {
			continue
		}
		for _, start := range fn.histograms {
			label := "\n" + start + ":\n"
			code = strings.Replace(code, label, label+histogramBlocks(start, tables, width), 1)
		}
	}
	return code
}
