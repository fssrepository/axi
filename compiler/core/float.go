package core

import (
	"go/ast"
	"go/token"
	"math"
	"strconv"
)

func floating(t string) bool { return t == "f32" || t == "f64" }

func precision(t string) string {
	if t == "f32" {
		return "ss"
	}
	return "sd"
}

// Stack expressions carry their bits through the same register as integers.
// Only arithmetic, conversions and the calling convention use XMM registers.
func (e *emitter) floatLiteral(lit *ast.BasicLit, t string) string {
	if t == "" {
		t = "f64"
	}
	if !floating(t) {
		e.fail(lit, "expected %s, got floating-point literal", t)
	}
	var value float64
	var err error
	if lit.Kind == token.INT {
		x := e.number(lit)
		if t == "f32" {
			value = float64(float32(x))
		} else {
			value = float64(x)
		}
	} else {
		value, err = strconv.ParseFloat(lit.Value, widths[t]*8)
	}
	if err != nil || math.IsInf(value, 0) {
		e.fail(lit, "literal out of range for %s", t)
	}
	bits := math.Float64bits(value)
	if t == "f32" {
		bits = uint64(math.Float32bits(float32(value)))
	}
	e.asm("movabsq $%d, %%rax", bits)
	return t
}

func (e *emitter) floatBinary(n ast.Expr, op token.Token, t string) string {
	e.asm("movq %%rax, %%xmm0")
	e.asm("movq %%rcx, %%xmm1")
	suffix := precision(t)
	switch op {
	case token.ADD, token.SUB, token.MUL, token.QUO:
		inst := map[token.Token]string{token.ADD: "add", token.SUB: "sub", token.MUL: "mul", token.QUO: "div"}
		e.asm("%s%s %%xmm1, %%xmm0", inst[op], suffix)
		e.asm("movq %%xmm0, %%rax")
		return t
	case token.EQL, token.NEQ, token.LSS, token.LEQ, token.GTR, token.GEQ:
		// Unordered sets CF, PF and ZF. Above and above-or-equal both
		// reject unordered operands, so reverse the inputs for < and <=.
		if op == token.LSS || op == token.LEQ {
			e.asm("ucomi%s %%xmm0, %%xmm1", suffix)
			if op == token.LSS {
				op = token.GTR
			} else {
				op = token.GEQ
			}
		} else {
			e.asm("ucomi%s %%xmm1, %%xmm0", suffix)
		}
		switch op {
		case token.EQL:
			e.asm("sete %%al")
			e.asm("setnp %%cl")
			e.asm("andb %%cl, %%al")
			e.asm("movzbq %%al, %%rax")
		case token.NEQ:
			e.asm("setne %%al")
			e.asm("setp %%cl")
			e.asm("orb %%cl, %%al")
			e.asm("movzbq %%al, %%rax")
		default:
			e.truth(conditionCode(op, false))
		}
		return "u32"
	default:
		e.fail(n, "unsupported floating-point operator %s", op)
	}
	return ""
}

func (e *emitter) convert(from, to string) {
	switch {
	case from == to:
		return
	case floating(from) && floating(to):
		e.asm("movq %%rax, %%xmm0")
		e.asm("cvt%s2%s %%xmm0, %%xmm0", precision(from), precision(to))
		e.asm("movq %%xmm0, %%rax")
	case floating(from):
		e.floatToInt(from, to)
	case floating(to):
		s := precision(to)
		if from == "u64" {
			// Preserve a sticky low bit when halving a large unsigned value.
			small, done := e.newLabel(), e.newLabel()
			e.asm("testq %%rax, %%rax")
			e.asm("jns %s", small)
			e.asm("movq %%rax, %%rcx")
			e.asm("andq $1, %%rcx")
			e.asm("shrq %%rax")
			e.asm("orq %%rcx, %%rax")
			e.asm("cvtsi2%sq %%rax, %%xmm0", s)
			e.asm("add%s %%xmm0, %%xmm0", s)
			e.asm("jmp %s", done)
			e.mark(small)
			e.asm("cvtsi2%sq %%rax, %%xmm0", s)
			e.mark(done)
		} else {
			e.asm("cvtsi2%sq %%rax, %%xmm0", s)
		}
		e.asm("movq %%xmm0, %%rax")
	default:
		e.normalize(to)
	}
}

// Truncate toward zero. Reject NaN, infinities and unrepresentable results.
// For narrow integers, the invalid-conversion sentinel INT64_MIN cannot fit.
func (e *emitter) floatToInt(from, to string) {
	s := precision(from)
	e.asm("movq %%rax, %%xmm0")
	if widths[to] < 8 {
		e.asm("cvtt%s2siq %%xmm0, %%rax", s)
		e.asm("movq %%rax, %%rcx")
		e.normalize(to)
		e.asm("cmpq %%rcx, %%rax")
		e.asm("jne %s", e.trap)
		return
	}
	limit := math.Float64bits(0x1p63)
	if from == "f32" {
		limit = uint64(math.Float32bits(0x1p63))
	}
	e.asm("movabsq $%d, %%rax", limit)
	e.asm("movq %%rax, %%xmm1")
	e.asm("ucomi%s %%xmm1, %%xmm0", s)
	if to == "i64" {
		e.asm("jae %s", e.trap)
		e.asm("btcq $%d, %%rax", widths[from]*8-1)
		e.asm("movq %%rax, %%xmm1")
		e.asm("ucomi%s %%xmm1, %%xmm0", s)
		e.asm("jb %s", e.trap)
		e.asm("cvtt%s2siq %%xmm0, %%rax", s)
		return
	}
	small, done := e.newLabel(), e.newLabel()
	e.asm("jb %s", small)
	e.asm("sub%s %%xmm1, %%xmm0", s)
	e.asm("cvtt%s2siq %%xmm0, %%rax", s)
	e.asm("testq %%rax, %%rax")
	e.asm("js %s", e.trap)
	e.asm("btsq $63, %%rax")
	e.asm("jmp %s", done)
	e.mark(small)
	e.asm("cvtt%s2siq %%xmm0, %%rax", s)
	e.asm("testq %%rax, %%rax")
	e.asm("js %s", e.trap)
	e.mark(done)
}
