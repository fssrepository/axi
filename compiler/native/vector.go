package native

import "strings"

// Legacy SSE forms used by the scalar and packed program lowerings.
type vectorOp struct{ prefix, opcode byte }

var sse = map[string]vectorOp{
	"movss": {0xf3, 0x10}, "movsd": {0xf2, 0x10}, "movaps": {0, 0x28}, "movups": {0, 0x10}, "movdqu": {0xf3, 0x6f},
	"movhlps": {0, 0x12}, "movmskps": {0, 0x50}, "pmovmskb": {0x66, 0xd7},
	"pcmpgtd": {0x66, 0x66}, "packssdw": {0x66, 0x6b}, "packsswb": {0x66, 0x63},
	"paddb": {0x66, 0xfc}, "psubb": {0x66, 0xf8}, "psadbw": {0x66, 0xf6}, "paddq": {0x66, 0xd4},
	"pcmpeqb": {0x66, 0x74}, "pxor": {0x66, 0xef}, "pshufd": {0x66, 0x70}, "shufps": {0, 0xc6},
	"cmpltps": {0, 0xc2}, "cmpleps": {0, 0xc2}, "cmpltss": {0xf3, 0xc2}, "maxps": {0, 0x5f}, "andps": {0, 0x54},
	"addpd": {0x66, 0x58}, "cvtps2pd": {0, 0x5a}, "cvtss2sd": {0xf3, 0x5a}, "cvtsd2ss": {0xf2, 0x5a},
	"ucomiss": {0, 0x2e}, "ucomisd": {0x66, 0x2e}, "cvttss2siq": {0xf3, 0x2c}, "cvttsd2siq": {0xf2, 0x2c},
	"cvtsi2ssq": {0xf3, 0x2a}, "cvtsi2sdq": {0xf2, 0x2a},
	"addsd": {0xf2, 0x58}, "subsd": {0xf2, 0x5c}, "mulsd": {0xf2, 0x59}, "divsd": {0xf2, 0x5e},
	"addss": {0xf3, 0x58}, "subss": {0xf3, 0x5c}, "mulss": {0xf3, 0x59}, "divss": {0xf3, 0x5e},
}

func (e *encoder) simd(op string, args []string) {
	if strings.HasPrefix(op, "v") {
		e.avx(op, args)
		return
	}
	if len(args) < 2 {
		fail("unknown instruction")
	}
	x, y := args[0], args[1]
	if op == "movq" || op == "movd" {
		if strings.HasPrefix(y, "%xmm") {
			e.rm(0x66, op == "movq", reg(y), x, 0x0f, 0x6e)
		} else {
			e.rm(0x66, op == "movq", reg(x), y, 0x0f, 0x7e)
		}
		return
	}
	inst, ok := sse[op]
	if !ok {
		fail("unknown instruction")
	}
	if len(args) == 3 {
		x, y = args[1], args[2]
	}
	if strings.Contains(y, "(") {
		store, ok := map[string]byte{"movsd": 0x11, "movss": 0x11, "movdqu": 0x7f}[op]
		if !ok {
			fail("unsupported store")
		}
		e.rm(inst.prefix, false, reg(x), y, 0x0f, store)
		return
	}
	e.rm(inst.prefix, strings.HasSuffix(op, "q"), reg(y), x, 0x0f, inst.opcode)
	switch op {
	case "cmpltps", "cmpltss":
		e.emit(1)
	case "cmpleps":
		e.emit(2)
	case "shufps", "pshufd":
		e.emit(byte(immediate(args[0])))
	}
}

// VEX map and prefix numbers are the architectural m-mmmm and pp fields.
type vexOp struct{ table, prefix, opcode byte }

var vex = map[string]vexOp{
	"vpackssdw": {1, 1, 0x6b}, "vpacksswb": {1, 1, 0x63},
	"vpmovzxbd": {2, 1, 0x31}, "vpermd": {2, 1, 0x36},
	"vpbroadcastb": {2, 1, 0x78}, "vpcmpeqb": {1, 1, 0x74}, "vpmovmskb": {1, 1, 0xd7},
	"vbroadcastss": {2, 1, 0x18}, "vxorpd": {1, 1, 0x57}, "vpxor": {1, 1, 0xef},
	"vmovups": {1, 0, 0x10}, "vcmplt_oqps": {1, 0, 0xc2}, "vcmple_oqps": {1, 0, 0xc2},
	"vandps": {1, 0, 0x54}, "vpmaxud": {2, 1, 0x3f}, "vcvtps2pd": {1, 0, 0x5a},
	"vaddpd": {1, 1, 0x58}, "vextractf128": {3, 1, 0x19}, "vmovmskps": {1, 0, 0x50},
	"vunpckhpd": {1, 1, 0x15}, "vaddsd": {1, 3, 0x58}, "vmovd": {1, 1, 0x6e}, "vmovq": {1, 1, 0x7e},
	"vpbroadcastd": {2, 1, 0x58}, "vpcmpeqd": {1, 1, 0x76}, "vpsrld": {1, 1, 0x72}, "vpsubd": {1, 1, 0xfa},
	"vmovdqu": {1, 2, 0x6f}, "vpcmpgtd": {1, 1, 0x66}, "vpand": {1, 1, 0xdb}, "vpor": {1, 1, 0xeb},
	"vpsllvd": {2, 1, 0x47}, "vpaddd": {1, 1, 0xfe}, "vpsrlq": {1, 1, 0x73}, "vpblendd": {3, 1, 2},
	"vpaddq": {1, 1, 0xd4}, "vextracti128": {3, 1, 0x39}, "vpsrldq": {1, 1, 0x73},
}

func (e *encoder) avx(op string, args []string) {
	if op == "vzeroupper" {
		e.emit(0xc5, 0xf8, 0x77)
		return
	}
	ins, ok := vex[op]
	if !ok || len(args) < 2 {
		fail("unknown vector instruction")
	}
	imm := -1
	if strings.HasPrefix(args[0], "$") {
		imm = int(immediate(args[0]))
		args = args[1:]
	}
	r := reg(args[len(args)-1])
	var v, flags byte
	if strings.Contains(strings.Join(args, ""), "%ymm") {
		flags = 4
	}
	a := operand(args[0])
	if len(args) == 3 {
		v = reg(args[1])
	}
	switch op {
	case "vmovq", "vextracti128", "vextractf128":
		if op == "vmovq" {
			flags |= 0x80
		}
		r, a = reg(args[0]), operand(args[1])
	case "vpsrld", "vpsrlq", "vpsrldq":
		v, r = r, 2
		if op == "vpsrldq" {
			r = 3
		}
	case "vcmplt_oqps":
		imm = 17
	case "vcmple_oqps":
		imm = 18
	}
	ext := (r>>3)<<2 | a.rex
	e.emit(0xc4, (^ext&7)<<5|ins.table, flags|(^v&15)<<3|ins.prefix, ins.opcode)
	e.modrm(a, r)
	if imm >= 0 {
		e.emit(byte(imm))
	}
}
