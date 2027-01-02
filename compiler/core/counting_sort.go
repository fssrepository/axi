package core

import (
	"go/ast"
	"go/token"
	"strings"
)

// recordShift has already checked the three statements that insert a
// saved row. Only a strict signed comparison preserves stable ascending
// order. The outer loop must do nothing else and j must be private.
type insertion struct {
	rows, index, item string
	key               int
}
type recordSort struct {
	top, end          string
	rows, index, item local
	key               int
}

func (e *emitter) noteSort(n *ast.ForStmt, top, end string) {
	body := n.Body.List
	if n.Init != nil || n.Post != nil || len(body) != 5 {
		return
	}
	inner, ok := body[2].(*ast.ForStmt)
	step, inc := body[4].(*ast.IncDecStmt)
	if !ok || !inc || step.Tok != token.INC {
		return
	}
	shift, ok := e.insertions[inner]
	if !ok {
		return
	}
	idx, ok := step.X.(*ast.Ident)
	if !ok {
		return
	}
	init, ok := body[0].(*ast.DeclStmt)
	if !ok {
		return
	}
	decl := init.Decl.(*ast.GenDecl).Specs[0].(*ast.ValueSpec)
	if decl.Names[0].Name != shift.index || len(decl.Values) != 1 || !named(decl.Values[0], idx.Name) {
		return
	}
	guard, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || guard.Op != token.LSS || !named(guard.X, idx.Name) {
		return
	}
	size, ok := guard.Y.(*ast.CallExpr)
	if !ok || !named(size.Fun, "len") || len(size.Args) != 1 || !named(size.Args[0], shift.rows) {
		return
	}
	e.sorts = append(e.sorts, recordSort{top, end, e.find(shift.rows), e.find(idx.Name), e.find(shift.item), shift.key})
}

const maxSortRows = 1024
const maxSortKeys = 256

func (p Program) CountingSorts(code string, rule string) string {
	window := rule != "stable-counting-sort"
	keys := maxSortKeys
	if window {
		keys = 64
	}
	for _, fn := range p.Functions {
		if fn.Frame+maxSortRows*16+keys*8 > 65536 {
			continue
		}
		for _, s := range fn.sorts {
			// Insert before the loop label so a fallback never repeats the probe.
			label := "\n" + s.top + ":\n"
			code = strings.Replace(code, label, "\n"+s.countingSort(keys, window, rule == "paired-window-sort")+s.top+":\n", 1)
		}
	}
	return code
}

// r8 is the base, r9 the end address, r10 the minimum signed key.
// Check the initial prefix, length and range before the first write.
// Prefix sums reserve disjoint intervals, then forward scatter preserves
// the relative order of equal keys. Copy all 16 bytes including padding.
func (s recordSort) countingSort(keys int, window, paired bool) string {
	var b emitter
	slow := s.top
	prefix, scan, span := slow+"_prefix", slow+"_scan", slow+"_span"
	count, sum, scatter := slow+"_count", slow+"_sum", slow+"_scatter"
	b.length(s.rows, "%r9")
	b.asm("cmpq $32, %%r9")
	b.asm("jb %s", slow)
	b.asm("cmpq $%d, %%r9", maxSortRows)
	b.asm("ja %s", slow)
	if paired {
		b.asm("movq %%r9, %%rax")
		b.asm("andq $1, %%rax")
		b.asm("jnz %s", slow)
	}
	b.asm("movq %d(%%rbp), %%rcx", s.index.offset)
	b.asm("cmpq %%r9, %%rcx")
	b.asm("jae %s", slow)
	b.base(s.rows, "%r8")
	b.asm("cmpq $1, %%rcx")
	b.asm("jbe %s", scan)
	b.asm("movq %%r8, %%rdi")
	b.mark(prefix)
	b.asm("movl %d(%%rdi), %%eax", s.key)
	b.asm("cmpl %%eax, %d(%%rdi)", s.key+16)
	b.asm("jl %s", slow)
	b.asm("addq $16, %%rdi")
	b.asm("decq %%rcx")
	b.asm("cmpq $1, %%rcx")
	b.asm("ja %s", prefix)

	b.mark(scan)
	b.asm("shlq $4, %%r9")
	b.asm("addq %%r8, %%r9")
	b.asm("movslq %d(%%r8), %%r10", s.key)
	if window {
		// Widen before subtracting so the window cannot wrap across INT32_MIN.
		b.asm("subq $%d, %%r10", keys/2)
		b.asm("movl $%d, %%r11d", keys-1)
	} else {
		b.asm("movq %%r10, %%r11")
		b.asm("leaq 16(%%r8), %%rdi")
		b.mark(span)
		b.asm("movslq %d(%%rdi), %%rax", s.key)
		b.asm("cmpq %%r10, %%rax")
		b.asm("cmovlq %%rax, %%r10")
		b.asm("cmpq %%rax, %%r11")
		b.asm("cmovlq %%rax, %%r11")
		b.asm("addq $16, %%rdi")
		b.asm("cmpq %%r9, %%rdi")
		b.asm("jb %s", span)
		b.asm("subq %%r10, %%r11")
		b.asm("cmpq $%d, %%r11", keys)
		b.asm("jae %s", slow)
	}

	// Reserve exactly n row slots plus the fixed-capacity position table.
	b.asm("movq %%r9, %%rdx")
	b.asm("subq %%r8, %%rdx")
	b.asm("subq %%rdx, %%rsp")
	b.asm("movq %%rsp, %%rsi")
	b.asm("subq $%d, %%rsp", keys*8)
	b.asm("movq %%rsp, %%rdi")
	b.asm("leaq 1(%%r11), %%rcx")
	b.asm("xorl %%eax, %%eax")
	b.asm("rep stosq")
	b.asm("movq %%r8, %%rdi")
	if paired {
		b.out.WriteString(".p2align 5\n")
	}
	b.mark(count)
	b.asm("movslq %d(%%rdi), %%rax", s.key)
	b.asm("subq %%r10, %%rax")
	if paired {
		// Both offsets must fit the six-bit window. The OR detects either
		// unsigned overflow, including a negative signed difference.
		b.asm("movslq %d(%%rdi), %%rcx", s.key+16)
		b.asm("subq %%r10, %%rcx")
		b.asm("movq %%rax, %%r11")
		b.asm("orq %%rcx, %%r11")
		b.asm("cmpq $%d, %%r11", keys)
		b.asm("jae %s", slow+"_miss")
		b.asm("addq $16, (%%rsp,%%rax,8)")
		b.asm("addq $16, (%%rsp,%%rcx,8)")
	} else if window {
		b.asm("cmpq $%d, %%rax", keys)
		b.asm("jae %s", slow+"_miss")
		b.asm("addq $16, (%%rsp,%%rax,8)")
	} else {
		b.asm("incq (%%rsp,%%rax,8)")
	}
	stride := 16
	if paired {
		stride = 32
	}
	b.asm("addq $%d, %%rdi", stride)
	b.asm("cmpq %%r9, %%rdi")
	b.asm("jb %s", count)
	b.asm("xorl %%ecx, %%ecx")
	b.asm("movq %%rsi, %%rdi")
	b.mark(sum)
	if window {
		for j := 0; j < 4; j++ {
			b.asm("movq %d(%%rsp,%%rcx,8), %%rax", j*8)
			b.asm("movq %%rdi, %d(%%rsp,%%rcx,8)", j*8)
			b.asm("addq %%rax, %%rdi")
		}
		b.asm("addq $4, %%rcx")
	} else {
		b.asm("movq (%%rsp,%%rcx,8), %%rax")
		b.asm("movq %%rdi, (%%rsp,%%rcx,8)")
		b.asm("shlq $4, %%rax")
		b.asm("addq %%rax, %%rdi")
		b.asm("incq %%rcx")
	}
	if paired {
		b.asm("cmpq $%d, %%rcx", keys-1)
	} else {
		b.asm("cmpq %%r11, %%rcx")
	}
	b.asm("jbe %s", sum)
	b.asm("movq %%r8, %%rdi")
	if paired {
		b.out.WriteString(".p2align 5\n")
	}
	b.mark(scatter)
	// Finish each position update before loading the next one. Adjacent
	// records can share a key even in a paired group.
	for off := 0; off < stride; off += 16 {
		b.asm("movslq %d(%%rdi), %%rax", s.key+off)
		if off == 0 {
			b.asm("movdqu (%%rdi), %%xmm0")
		} else {
			b.asm("movdqu %d(%%rdi), %%xmm0", off)
		}
		b.asm("subq %%r10, %%rax")
		b.asm("movq (%%rsp,%%rax,8), %%rcx")
		b.asm("movdqu %%xmm0, (%%rcx)")
		b.asm("addq $16, %%rcx")
		b.asm("movq %%rcx, (%%rsp,%%rax,8)")
	}
	b.asm("addq $%d, %%rdi", stride)
	b.asm("cmpq %%r9, %%rdi")
	b.asm("jb %s", scatter)
	// The original loop exposes its last saved row and final index.
	b.asm("movdqu %%xmm0, %d(%%rbp)", s.item.offset)
	b.asm("movq %%r8, %%rdi")
	b.asm("movq %%rdx, %%rcx")
	b.asm("rep movsb")
	b.asm("addq $%d, %%rsp", keys*8)
	b.asm("addq %%rdx, %%rsp")
	b.asm("shrq $4, %%rdx")
	b.asm("movq %%rdx, %d(%%rbp)", s.index.offset)
	b.asm("jmp %s", s.end)
	if window {
		b.mark(slow + "_miss")
		b.asm("addq $%d, %%rsp", keys*8)
		b.asm("addq %%rdx, %%rsp")
	}
	return b.out.String()
}
