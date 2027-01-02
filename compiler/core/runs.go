package core

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"

	"github.com/fssrepository/axi/compiler/evolve"
)

// A run reduction updates only an index, a streak and two record fields.
// Match after ordinary type checking so unmatched loops keep all their checks.
type runLoop struct {
	top, end                         string
	input, threshold, index, current local
	start, count                     int
}

func assignment(stmt ast.Stmt) (ast.Expr, ast.Expr) {
	s, ok := stmt.(*ast.AssignStmt)
	if !ok || s.Tok != token.ASSIGN || len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		return nil, nil
	}
	return s.Lhs[0], s.Rhs[0]
}

func (e *emitter) noteRun(n *ast.ForStmt, top, end string) {
	idx := loopIncrement(n)
	if idx == nil || e.find(idx.Name).typ != "u64" {
		return
	}
	guard, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || guard.Op != token.LSS || !named(guard.X, idx.Name) {
		return
	}
	length, ok := guard.Y.(*ast.CallExpr)
	if !ok || !named(length.Fun, "len") || len(length.Args) != 1 {
		return
	}
	array, ok := length.Args[0].(*ast.Ident)
	if !ok || e.find(array.Name).typ != "i32" {
		return
	}
	branch, ok := n.Body.List[0].(*ast.IfStmt)
	if !ok || branch.Init != nil || len(branch.Body.List) != 2 {
		return
	}
	other, ok := branch.Else.(*ast.BlockStmt)
	if !ok || len(other.List) != 1 {
		return
	}
	pred, ok := branch.Cond.(*ast.CallExpr)
	if !ok || len(pred.Args) != 2 || !indexed(pred.Args[0], array.Name, idx.Name) {
		return
	}
	name, ok := pred.Fun.(*ast.Ident)
	if !ok || !atLeast(e.functions[name.Name]) {
		return
	}
	limit, ok := pred.Args[1].(*ast.Ident)
	if !ok || e.find(limit.Name).typ != "i32" {
		return
	}
	add, ok := branch.Body.List[0].(*ast.IncDecStmt)
	if !ok || add.Tok != token.INC {
		return
	}
	cur, ok := add.X.(*ast.Ident)
	if !ok || cur.Name == idx.Name || e.find(cur.Name).typ != "u64" {
		return
	}
	lhs, rhs := assignment(other.List[0])
	if !named(lhs, cur.Name) || !constant(rhs, "0") {
		return
	}
	update, ok := branch.Body.List[1].(*ast.IfStmt)
	if !ok || update.Init != nil || update.Else != nil || len(update.Body.List) != 2 {
		return
	}
	greater, ok := update.Cond.(*ast.BinaryExpr)
	if !ok || greater.Op != token.GTR || !named(greater.X, cur.Name) {
		return
	}
	best, ok := greater.Y.(*ast.SelectorExpr)
	if !ok {
		return
	}
	rec, ok := best.X.(*ast.Ident)
	if !ok {
		return
	}
	lhs, rhs = assignment(update.Body.List[0])
	count, ok := lhs.(*ast.SelectorExpr)
	if !ok || !named(count.X, rec.Name) || count.Sel.Name != best.Sel.Name || !named(rhs, cur.Name) {
		return
	}
	lhs, rhs = assignment(update.Body.List[1])
	start, ok := lhs.(*ast.SelectorExpr)
	if !ok || !named(start.X, rec.Name) || start.Sel.Name == best.Sel.Name {
		return
	}
	sub, ok := rhs.(*ast.BinaryExpr)
	if !ok || sub.Op != token.SUB || !named(sub.Y, cur.Name) {
		return
	}
	plus, ok := sub.X.(*ast.BinaryExpr)
	if !ok || plus.Op != token.ADD || !named(plus.X, idx.Name) || !constant(plus.Y, "1") {
		return
	}
	record := e.find(rec.Name)
	r := runLoop{top: top, end: end, input: e.find(array.Name), threshold: e.find(limit.Name), index: e.find(idx.Name), current: e.find(cur.Name)}
	// Both selectors have passed type checking in the ordinary loop.
	lengthField, _ := e.lookupField(record.typ, count.Sel.Name)
	startField, _ := e.lookupField(record.typ, start.Sel.Name)
	r.count = record.offset + lengthField.Offset
	r.start = record.offset + startField.Offset
	e.runs = append(e.runs, r)
}

// Only replace a pure signed comparison. A callback or a predicate with
// any other statements, operand order or tie behavior stays in the loop.
func atLeast(fn *Function) bool {
	if fn == nil || len(fn.Params) != 2 || fn.Params[0].Type != "i32" || fn.Params[1].Type != "i32" || fn.Result != "u32" || len(fn.body.List) != 1 {
		return false
	}
	cmp, ok := onlyReturn(fn.body.List[0]).(*ast.BinaryExpr)
	return ok && cmp.Op == token.GEQ && named(cmp.X, fn.Params[0].Name) && named(cmp.Y, fn.Params[1].Name)
}

// Fold only a contiguous initialization of exactly these four slots.
// A label, a nonzero seed or a different layout keeps the state loads.
// There is no observable use of the slots until the loop exit stores.
func (r runLoop) zeroPrefix(before string) (string, bool) {
	if r.start+8 != r.count {
		return before, false
	}
	prefix := before
	for _, off := range []int{r.index.offset, r.current.offset} {
		store := fmt.Sprintf("  movq %%rax, %d(%%rbp)", off)
		var ok bool
		prefix, ok = strings.CutSuffix(prefix, store)
		if !ok {
			return before, false
		}
		prefix, ok = strings.CutSuffix(prefix, "  movabsq $0, %rax\n")
		if !ok {
			prefix, ok = strings.CutSuffix(prefix, "  movl $0, %eax\n")
			if !ok {
				return before, false
			}
		}
		prefix, ok = strings.CutSuffix(prefix, "\n")
		if !ok {
			return before, false
		}
	}
	for _, init := range []string{
		"  pxor %%xmm0, %%xmm0\n  movdqu %%xmm0, %d(%%rbp)",
		"  leaq %d(%%rbp), %%rdi\n  movq $2, %%rcx\n  xorl %%eax, %%eax\n  rep stosq",
	} {
		if head, ok := strings.CutSuffix(prefix, fmt.Sprintf("\n"+init, r.start)); ok {
			return head, true
		}
	}
	return before, false
}

func (p Program) RegisterRuns(code string, opts evolve.RunOptions) (string, bool) {
	rule, cursor := opts.Rule, opts.Cursor
	usedDirect := false
	width := 64
	switch rule {
	case "register-runs":
		width = 0
	case "packed-runs":
		width = 16
	}
	for _, fn := range p.Functions {
		for _, r := range fn.runs {
			before, body, ok := strings.Cut(code, "\n"+r.top+":\n")
			if !ok {
				continue
			}
			_, after, ok := strings.Cut(body, "\n"+r.end+":\n")
			if !ok {
				continue
			}
			var b emitter
			zero := false
			if width > 0 {
				before, zero = r.zeroPrefix(before)
			}
			direct := false
			if opts.Direct && zero {
				before, after, direct = p.runFrame(fn, before, after)
			}
			if direct {
				usedDirect = true
				b.asm("cmpq $2, %%r8")
				b.asm("jb %s_reject", r.top)
				if opts.Leaf {
					// Caller-saved low halves survive vzeroupper. No call occurs
					// between this guard and the two final writes.
					b.asm("movq %%rcx, %%xmm10")
					b.asm("movd %%edx, %%xmm11")
				} else {
					b.asm("pushq %%rcx")
					b.asm("pushq %%rdx")
				}
			} else {
				b.base(r.input, "%rdi")
				b.length(r.input, "%rsi")
				b.asm("movl %d(%%rbp), %%edx", r.threshold.offset)
			}
			if zero {
				for _, reg := range []string{"%ecx", "%r8d", "%r9d", "%r10d"} {
					b.asm("xorl %s, %s", reg, reg)
				}
			} else {
				b.asm("movq %d(%%rbp), %%rcx", r.index.offset)
				b.asm("cmpq %%rsi, %%rcx")
				b.asm("jae %s", r.end)
				b.asm("movq %d(%%rbp), %%r8", r.current.offset)
				b.asm("movq %d(%%rbp), %%r9", r.count)
				b.asm("movq %d(%%rbp), %%r10", r.start)
			}
			if width > 0 {
				r.blocks(&b, width, opts, zero, direct)
			}
			b.asm("xorl %%r11d, %%r11d")
			b.mark(r.top)
			b.asm("incq %%r8")
			if cursor && direct {
				b.asm("cmpl %%edx, (%%rdi)")
			} else {
				b.asm("cmpl %%edx, (%%rdi,%%rcx,4)")
			}
			b.asm("cmovlq %%r11, %%r8")
			if cursor && direct {
				b.asm("addq $4, %%rdi")
			}
			b.asm("incq %%rcx")
			b.asm("movq %%rcx, %%rax")
			b.asm("subq %%r8, %%rax")
			b.asm("cmpq %%r9, %%r8")
			b.asm("cmovaq %%r8, %%r9")
			b.asm("cmovaq %%rax, %%r10")
			b.asm("cmpq %%rsi, %%rcx")
			b.asm("jb %s", r.top)
			if width > 0 {
				b.mark(r.top + "_save")
			}
			if direct {
				if opts.Leaf {
					b.asm("movq %%xmm10, %%rax")
				} else {
					b.asm("popq %%rdx")
					b.asm("popq %%rax")
				}
				b.asm("movq %%r10, (%%rax)")
				b.asm("movq %%r9, 8(%%rax)")
				b.asm("movl $1, %%eax")
				b.asm("ret")
				b.mark(r.top + "_reject")
				b.asm("xorl %%eax, %%eax")
				b.asm("ret")
			} else {
				b.asm("movq %%rcx, %d(%%rbp)", r.index.offset)
				b.asm("movq %%r8, %d(%%rbp)", r.current.offset)
				b.asm("movq %%r9, %d(%%rbp)", r.count)
				b.asm("movq %%r10, %d(%%rbp)", r.start)
				b.mark(r.end)
			}
			code = before + "\n" + b.out.String() + after
		}
	}
	return code, usedDirect
}

// Compare complete groups of 16 or 64 signed values. Pack comparison lanes (0 or -1)
// without loss, keeping the lowest address at the low bit. r8 carries
// the previous suffix, r9 the longest length and r10 its first index.
func (r runLoop) blocks(b *emitter, width int, opts evolve.RunOptions, zero, direct bool) {
	rule, avx2, cursor := opts.Rule, opts.AVX2 && width == 64, opts.Cursor
	edges := rule == "edge-runs"
	paired := opts.Paired()
	staged := paired || rule == "staged-runs" || rule == "stride-runs" || rule == "doubling-runs"
	block, scalar := r.top+"_block", r.top+"_scalar"
	next, shrink := r.top+"_next", r.top+"_shrink"
	// A caller can start with arbitrary state. Use the scalar recurrence
	// unless the running length already satisfies both invariants.
	if !zero {
		b.asm("cmpq %%rcx, %%r8")
		b.asm("ja %s", scalar)
		b.asm("cmpq %%r9, %%r8")
		b.asm("ja %s", scalar)
	}
	// Comparing values to the predecessor of the threshold saves a
	// register copy per vector. INT32_MIN has no signed predecessor.
	if width == 64 && !avx2 {
		b.asm("cmpl $-2147483648, %%edx")
		b.asm("je %s", scalar)
		b.asm("subl $1, %%edx")
	}
	b.asm("movd %%edx, %%xmm0")
	if avx2 {
		if !opts.Lanes {
			// AVX2 packs within each 128-bit half. Reorder groups of four
			// bytes back into memory order before extracting sign bits.
			b.asm("movabsq $%d, %%rax", 0x0703060205010400)
			b.asm("movq %%rax, %%xmm5")
			b.asm("vpmovzxbd %%xmm5, %%ymm5")
		}
		b.asm("vpbroadcastd %%xmm0, %%ymm0")
	} else {
		b.asm("pshufd $0, %%xmm0, %%xmm0")
	}
	if cursor && !zero {
		b.asm("leaq (%%rdi,%%rcx,4), %%rdi")
	}
	if paired {
		// rsi becomes the last possible start, including for nonzero
		// seeds. Undo the subtraction on the short-input edge as well.
		b.asm("subq $64, %%rsi")
		b.asm("jb %s", r.top+"_restore")
		if !direct || !opts.Leaf {
			b.asm("cmpq %%rcx, %%rsi")
			b.asm("jb %s", r.top+"_restore")
		}
	} else {
		if !staged {
			if opts.Align {
				b.out.WriteString(".p2align 5\n")
			}
			b.mark(block)
		}
		b.asm("movq %%rsi, %%rax")
		b.asm("subq %%rcx, %%rax")
		b.asm("cmpq $%d, %%rax", width)
		b.asm("jb %s", scalar)
	}
	if staged {
		if opts.Align {
			b.out.WriteString(".p2align 5\n")
		}
		b.mark(block)
	}
	if opts.Lanes {
		runLaneMask(b, cursor)
	} else if avx2 {
		runMaskAVX2(b, paired, cursor)
	} else {
		runMaskSSE2(b, width)
		if paired {
			b.asm("testq %%r11, %%r11")
		}
	}
	// A zero mask extends the previous run through the whole block.
	// The final OR already supplies the zero flag for paired AVX2.
	if edges {
		// BSF sets ZF for an empty failure mask. In that case select the
		// full width without consulting the undefined destination.
		b.asm("movl $64, %%edx")
		b.asm("bsfq %%r11, %%rax")
		b.asm("cmovneq %%rax, %%rdx")
	} else if paired {
		b.asm("jz %s", r.top+"_full")
	}
	if !opts.BranchPrefix {
		b.asm("movq %%rcx, %%rax")
		b.asm("subq %%r8, %%rax")
	}
	if !paired {
		b.asm("testq %%r11, %%r11")
		b.asm("jz %s", r.top+"_full")
	}
	// The first and last failures delimit the prefix and suffix.
	if !edges {
		if !opts.CompactScan {
			b.asm("xorl %%edx, %%edx")
		}
		b.asm("bsfq %%r11, %%rdx")
	}
	b.asm("addq %%rdx, %%r8")
	b.asm("cmpq %%r9, %%r8")
	if opts.BranchPrefix {
		// After joining the prefix, its end is index+prefix. Recover the
		// start only on a strict improvement, keeping earlier ties.
		b.asm("jbe %s_suffix", r.top)
		b.asm("movq %%r8, %%r9")
		b.asm("movq %%rcx, %%r10")
		b.asm("addq %%rdx, %%r10")
		b.asm("subq %%r8, %%r10")
		b.mark(r.top + "_suffix")
	} else {
		b.asm("cmovaq %%r8, %%r9")
		b.asm("cmovaq %%rax, %%r10")
	}
	if edges {
		b.asm("testq %%r11, %%r11")
		b.asm("jz %s", next)
	}
	if !opts.CompactScan {
		b.asm("xorl %%r8d, %%r8d")
	}
	b.asm("bsrq %%r11, %%r8")
	b.asm("xorq $%d, %%r8", width-1)
	if edges {
		// With one failure, an internal run is at most 63. Keep the
		// suffix for the next block even when the winner cannot change.
		b.asm("cmpq $63, %%r9")
		b.asm("jae %s", next)
	}
	if width == 64 {
		b.asm("xorq $-1, %%r11")
	} else {
		b.asm("xorq $65535, %%r11")
	}
	b.asm("jz %s", next)
	// This early exit is optional. Every interior winner is checked
	// against the current best again before publishing it.
	if !edges && !opts.DeferLimit {
		b.asm("cmpq $%d, %%r9", width-1)
		b.asm("jae %s", next)
	}
	// Intersecting starts of length k with their shift by s <= k
	// produces all starts of length k+s. The last nonzero mask
	// identifies the earliest winner at its least significant bit.
	if paired || rule == "doubling-runs" {
		r.doubleRuns(b, shrink, next, opts)
	} else if rule == "stride-runs" {
		r.longRuns(b, shrink, next)
	} else {
		b.asm("xorl %%eax, %%eax")
		// Both filters cost three intersections. A seven-wide filter can
		// start sooner, while an eight-wide one rejects more short runs.
		if width == 64 {
			last := 4
			if staged {
				last = 3
			}
			b.asm("cmpq $%d, %%r9", 3+last)
			b.asm("jb %s", shrink)
			for _, shift := range []int{1, 2, last} {
				b.asm("movq %%r11, %%rdx")
				b.asm("shrq $%d, %%rdx", shift)
				b.asm("andq %%rdx, %%r11")
			}
			b.asm("jz %s", next)
			b.asm("movl $%d, %%eax", 3+last)
		}
	}
	b.mark(shrink)
	b.asm("incq %%rax")
	b.asm("movq %%r11, %%rdx")
	b.asm("shrq $1, %%r11")
	b.asm("andq %%rdx, %%r11")
	b.asm("jnz %s", shrink)
	b.asm("cmpq %%r9, %%rax")
	b.asm("jbe %s", next)
	b.asm("movq %%rax, %%r9")
	b.asm("bsfq %%rdx, %%rdx")
	b.asm("leaq (%%rcx,%%rdx), %%r10")
	b.asm("jmp %s", next)
	if !edges {
		b.mark(r.top + "_full")
		if paired {
			b.asm("movq %%rcx, %%rax")
			b.asm("subq %%r8, %%rax")
		}
		b.asm("addq $%d, %%r8", width)
		b.asm("cmpq %%r9, %%r8")
		b.asm("cmovaq %%r8, %%r9")
		b.asm("cmovaq %%rax, %%r10")
	}
	b.mark(next)
	if cursor {
		b.asm("addq $256, %%rdi")
	}
	b.asm("addq $%d, %%rcx", width)
	if paired {
		b.asm("cmpq %%rcx, %%rsi")
		b.asm("jae %s", block)
		b.mark(r.top + "_restore")
		b.asm("addq $64, %%rsi")
	} else if staged {
		b.asm("movq %%rsi, %%rax")
		b.asm("subq %%rcx, %%rax")
		b.asm("cmpq $%d, %%rax", width)
		b.asm("jae %s", block)
	} else {
		b.asm("jmp %s", block)
	}
	b.mark(scalar)
	if avx2 {
		b.asm("vzeroupper")
	}
	b.asm("cmpq %%rsi, %%rcx")
	b.asm("je %s", r.top+"_save")
	if direct {
		if opts.Leaf {
			b.asm("movd %%xmm11, %%edx")
		} else {
			b.asm("movl (%%rsp), %%edx")
		}
		return
	}
	if cursor {
		b.base(r.input, "%rdi")
	}
	b.asm("movl %d(%%rbp), %%edx", r.threshold.offset)
}
