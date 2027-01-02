// Package native encodes the x86-64 instructions emitted by compiler/core.
// It accepts only the compiler's internal syntax, not user assembly.
package native

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type relocation struct {
	at    int
	label string
}
type encoder struct {
	text   []byte
	labels map[string]int
	relocs []relocation
}

type unsupported string

func fail(s string) { panic(unsupported(s)) }

// All control transfers use rel32. Label positions are final after one pass.
func Encode(code string) (text []byte, err error) {
	var line string
	defer func() {
		if v := recover(); v != nil {
			if why, ok := v.(unsupported); ok {
				text = nil
				err = fmt.Errorf("cannot encode %q: %s", line, why)
				return
			}
			panic(v)
		}
	}()
	e := encoder{labels: make(map[string]int)}
	for _, raw := range strings.Split(code, "\n") {
		line = strings.TrimSpace(raw)
		op, arg, _ := strings.Cut(line, " ")
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
		case strings.HasSuffix(line, ":"):
			name := strings.TrimSuffix(line, ":")
			if _, ok := e.labels[name]; ok {
				fail("duplicate label")
			}
			e.labels[name] = len(e.text)
		case op == ".text" || op == ".globl" || op == ".type" || op == ".size" || line == ".section .note.GNU-stack,\"\",@progbits":
		case line == ".p2align 5":
			for len(e.text)%32 != 0 {
				e.emit(0x90)
			}
		case op == "leaq" && strings.HasSuffix(arg, "(%rip), %rax"):
			e.emit(0x48, 0x8d, 0x05)
			e.relocs = append(e.relocs, relocation{len(e.text), strings.TrimSuffix(arg, "(%rip), %rax")})
			e.word(0)
		case line == "call *%r11":
			e.emit(0x41, 0xff, 0xd3)
		case op == "call" || op == "jmp" || strings.HasPrefix(op, "j"):
			switch op {
			case "call":
				e.emit(0xe8)
			case "jmp":
				e.emit(0xe9)
			default:
				e.emit(0x0f, 0x80+condition(op[1:]))
			}
			e.relocs = append(e.relocs, relocation{len(e.text), arg})
			e.word(0)
		default:
			e.instruction(op, strings.Split(arg, ", "))
		}
	}
	for _, r := range e.relocs {
		target, ok := e.labels[r.label]
		if !ok {
			return nil, fmt.Errorf("unresolved call or branch to %q", r.label)
		}
		delta := target - r.at - 4
		if delta < math.MinInt32 || delta > math.MaxInt32 {
			return nil, fmt.Errorf("branch out of range")
		}
		binary.LittleEndian.PutUint32(e.text[r.at:], uint32(delta))
	}
	if start, ok := e.labels["_start"]; !ok || start != 0 {
		return nil, fmt.Errorf("missing entry at start of text")
	}
	return e.text, nil
}

func (e *encoder) emit(b ...byte) { e.text = append(e.text, b...) }
func (e *encoder) word(x int64)   { e.text = binary.LittleEndian.AppendUint32(e.text, uint32(x)) }
func condition(s string) byte {
	c, ok := map[string]byte{"b": 2, "nae": 2, "ae": 3, "nb": 3, "e": 4, "z": 4, "ne": 5, "nz": 5, "be": 6, "na": 6, "a": 7, "nbe": 7, "s": 8, "ns": 9, "p": 10, "np": 11, "l": 12, "nge": 12, "ge": 13, "nl": 13, "le": 14, "ng": 14, "g": 15, "nle": 15}[s]
	if !ok {
		fail("unknown condition")
	}
	return c
}

var registers = map[string]byte{
	"%rax": 0, "%rcx": 1, "%rdx": 2, "%rbx": 3, "%rsp": 4, "%rbp": 5, "%rsi": 6, "%rdi": 7,
	"%eax": 0, "%ecx": 1, "%edx": 2, "%ebx": 3, "%esp": 4, "%ebp": 5, "%esi": 6, "%edi": 7,
	"%r8b": 8, "%al": 0, "%cl": 1, "%ax": 0,
}

func reg(s string) byte {
	if n, ok := registers[s]; ok {
		return n
	}
	for _, prefix := range []string{"%r", "%xmm", "%ymm"} {
		if strings.HasPrefix(s, prefix) {
			n, err := strconv.ParseUint(strings.TrimSuffix(s[len(prefix):], "d"), 10, 4)
			if err == nil {
				return byte(n)
			}
		}
	}
	fail("unknown register " + s)
	return 0
}

func immediate(s string) int64 {
	if !strings.HasPrefix(s, "$") {
		fail("missing immediate")
	}
	if n, err := strconv.ParseInt(s[1:], 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseUint(s[1:], 10, 64); err == nil {
		return int64(n)
	}
	fail("invalid immediate")
	return 0
}

type address struct {
	rex  byte
	mod  byte
	tail []byte
}

// Construct ModRM, optional scale/index/base and displacement. The encoder
// shares this representation across integer, SSE and VEX instructions.
func operand(s string) address {
	disp, base, mem := strings.Cut(s, "(")
	if !mem {
		r := reg(s)
		return address{rex: r >> 3, mod: 0xc0 | r&7}
	}
	if !strings.HasSuffix(base, ")") {
		fail("invalid address")
	}
	parts := strings.Split(strings.TrimSuffix(base, ")"), ",")
	b := reg(parts[0])
	a := address{rex: b >> 3, mod: b & 7}
	if len(parts) > 1 || b&7 == 4 {
		index, scale := byte(4), byte(0)
		if len(parts) > 1 {
			index = reg(parts[1])
			if index == 4 || len(parts) > 3 {
				fail("invalid index")
			}
			a.rex |= (index >> 3) << 1
		}
		if len(parts) == 3 {
			switch parts[2] {
			case "1":
			case "2":
				scale = 1
			case "4":
				scale = 2
			case "8":
				scale = 3
			default:
				fail("invalid scale")
			}
		}
		a.mod = 4
		a.tail = append(a.tail, scale<<6|(index&7)<<3|b&7)
	}
	var d int64
	if disp != "" {
		var err error
		d, err = strconv.ParseInt(disp, 10, 32)
		if err != nil {
			fail("invalid displacement")
		}
	}
	switch {
	case d == 0 && b&7 != 5:
	case d >= -128 && d <= 127:
		a.mod |= 0x40
		a.tail = append(a.tail, byte(d))
	default:
		a.mod |= 0x80
		a.tail = binary.LittleEndian.AppendUint32(a.tail, uint32(d))
	}
	return a
}

func (e *encoder) modrm(a address, r byte) {
	e.emit(a.mod | (r&7)<<3)
	e.emit(a.tail...)
}

func (e *encoder) rm(prefix byte, wide bool, r byte, src string, opcode ...byte) {
	a := operand(src)
	if prefix != 0 {
		e.emit(prefix)
	}
	rex := a.rex | (r>>3)<<2
	if wide {
		rex |= 8
	}
	if rex != 0 {
		e.emit(0x40 | rex)
	}
	e.emit(opcode...)
	e.modrm(a, r)
}
