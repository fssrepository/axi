package native

import "strings"

func (e *encoder) instruction(op string, args []string) {
	x, y := args[0], ""
	if len(args) > 1 {
		y = args[1]
	}
	wide := strings.HasSuffix(op, "q")
	imm := strings.HasPrefix(x, "$")
	switch op {
	case "syscall":
		e.emit(0x0f, 0x05)
	case "leave":
		e.emit(0xc9)
	case "ret":
		e.emit(0xc3)
	case "ud2":
		e.emit(0x0f, 0x0b)
	case "cqto":
		e.emit(0x48, 0x99)
	case "rep", "repne":
		switch op + " " + x {
		case "rep movsb":
			e.emit(0xf3, 0xa4)
		case "rep stosb":
			e.emit(0xf3, 0xaa)
		case "rep stosq":
			e.emit(0xf3, 0x48, 0xab)
		case "repne scasb":
			e.emit(0xf2, 0xae)
		default:
			fail("unknown string operation")
		}
	case "pushq", "popq":
		r := reg(x)
		if r >= 8 {
			e.emit(0x41)
		}
		base := byte(0x50)
		if op == "popq" {
			base = 0x58
		}
		e.emit(base + r&7)
	case "movabsq":
		r := reg(y)
		e.emit(0x48|r>>3, 0xb8|r&7)
		v := immediate(x)
		e.word(v)
		e.word(v >> 32)
	case "movq", "movl", "movb", "movw":
		switch {
		case strings.Contains(x+y, "%xmm"):
			e.simd(op, args)
		case imm:
			e.rm(0, wide, 0, y, 0xc7)
			e.word(immediate(x))
		case op == "movb":
			e.rm(0, false, reg(x), y, 0x88)
		case op == "movw":
			e.rm(0x66, false, reg(x), y, 0x89)
		case strings.HasPrefix(x, "%"):
			e.rm(0, wide, reg(x), y, 0x89)
		default:
			e.rm(0, wide, reg(y), x, 0x8b)
		}
	case "movslq":
		e.rm(0, true, reg(y), x, 0x63)
	case "movzbq", "movsbq", "movzwq", "movswq", "bsfq", "bsrq", "cmovlq", "cmovneq", "cmovaq":
		c := map[string]byte{"movzbq": 0xb6, "movsbq": 0xbe, "movzwq": 0xb7, "movswq": 0xbf, "bsfq": 0xbc, "bsrq": 0xbd, "cmovlq": 0x4c, "cmovneq": 0x45, "cmovaq": 0x47}
		e.rm(0, true, reg(y), x, 0x0f, c[op])
	case "leaq", "leal":
		e.rm(0, wide, reg(y), x, 0x8d)
	case "incq", "decq", "decl":
		var sub byte
		if op != "incq" {
			sub = 1
		}
		e.rm(0, wide, sub, x, 0xff)
	case "imulq":
		if imm && len(args) == 2 {
			args = append(args, y)
		}
		if imm && len(args) == 3 {
			e.rm(0, true, reg(args[2]), y, 0x69)
			e.word(immediate(x))
		} else {
			e.rm(0, true, reg(y), x, 0x0f, 0xaf)
		}
	case "divq", "idivq", "notq", "negq":
		e.rm(0, true, map[string]byte{"divq": 6, "idivq": 7, "notq": 2, "negq": 3}[op], x, 0xf7)
	case "testq", "testl":
		e.rm(0, wide, reg(x), y, 0x85)
	case "addq", "addl", "subq", "subl", "cmpq", "cmpl", "cmpb", "orq", "orb", "andq", "andb", "xorq", "xorl":
		sub := map[string]byte{"add": 0, "or": 1, "and": 4, "sub": 5, "xor": 6, "cmp": 7}[op[:len(op)-1]]
		size := byte(1)
		if strings.HasSuffix(op, "b") {
			size = 0
		}
		if imm {
			v := immediate(x)
			if size == 0 {
				e.rm(0, false, sub, y, 0x80)
				e.emit(byte(v))
			} else if v >= -128 && v <= 127 {
				e.rm(0, wide, sub, y, 0x83)
				e.emit(byte(v))
			} else {
				e.rm(0, wide, sub, y, 0x81)
				e.word(v)
			}
		} else if strings.HasPrefix(x, "%") {
			e.rm(0, wide, reg(x), y, sub*8+size)
		} else {
			e.rm(0, wide, reg(y), x, sub*8+size+2)
		}
	case "btsq", "btcq":
		sub := byte(5)
		if op == "btcq" {
			sub = 7
		}
		e.rm(0, true, sub, y, 0x0f, 0xba)
		e.emit(byte(immediate(x)))
	case "shlq", "shll", "shrq", "shrl", "sarq":
		sub := map[string]byte{"shl": 4, "shr": 5, "sar": 7}[op[:3]]
		switch {
		case imm:
			e.rm(0, wide, sub, y, 0xc1)
			e.emit(byte(immediate(x)))
		case x == "%cl":
			e.rm(0, wide, sub, y, 0xd3)
		default:
			e.rm(0, wide, sub, x, 0xd1)
		}
	default:
		if strings.HasPrefix(op, "set") {
			e.rm(0, false, 0, x, 0x0f, 0x90+condition(op[3:]))
			return
		}
		e.simd(op, args)
	}
}
