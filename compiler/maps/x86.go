package maps

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// SysV AMD64: rdi = left, rsi = n, rdx = right, rcx = right_count,
// r8 = output, r9 = capacity. Only caller-saved registers are used.
func (k Kernel) native(recipe string) (string, error) {
	regs, err := k.registers()
	if err != nil {
		return "", err
	}
	n, _ := strconv.ParseUint(k.graph.Length, 10, 64)
	var plan selectionPlan
	switch recipe {
	case "sse2-mask":
		plan.masks = k.selections().masks
		if len(plan.masks) == 0 {
			return "", fmt.Errorf("sse2-mask requires a comparison used only as a select condition")
		}
	case "sse2-negate":
		plan = k.selections()
		plan.hoist = !slices.Contains(regs, 13)
		if len(plan.negate) == 0 {
			return "", fmt.Errorf("sse2-negate requires opposite differences under a comparison mask")
		}
	case "scalar", "sse2-tail":
	case "sse2-exact":
		if k.graph.Length == "n" || n%8 != 0 {
			return "", fmt.Errorf("sse2-exact requires a known multiple of eight")
		}
	default:
		return "", fmt.Errorf("unknown recipe %q", recipe)
	}
	var s strings.Builder
	fmt.Fprintf(&s, ".text\n.globl %s\n.type %s,@function\n%s:\n", k.name, k.name, k.name)
	if k.graph.Length != "n" {
		fmt.Fprintf(&s, "  movabs $%d, %%rax\n  cmp %%rax, %%rsi\n  jne .Lreject\n", n)
	}
	s.WriteString(`  cmp %rcx, %rsi
  jne .Lreject
  cmp %rsi, %r9
  jb .Lreject
  test %rsi, %rsi
  jz .Ldone
  mov %rsi, %rcx
  shr $62, %rcx
  jnz .Lreject
  lea (,%rsi,4), %rcx
  mov %rcx, %r10
  neg %r10
`)
	// -bytes is the last possible start address for this nonempty span.
	for _, reg := range []string{"%rdi", "%rdx", "%r8"} {
		fmt.Fprintf(&s, "  test %[1]s, %[1]s\n  jz .Lreject\n  cmp %%r10, %[1]s\n  ja .Lreject\n", reg)
	}
	// For non-wrapping spans of the same size, unsigned (dst - src)
	// must be in [bytes, 2^64 - bytes]. Input/input overlap is legal.
	for _, reg := range []string{"%rdi", "%rdx"} {
		fmt.Fprintf(&s, "  mov %%r8, %%rax\n  sub %s, %%rax\n", reg)
		s.WriteString(`  cmp %rcx, %rax
  jb .Lreject
  cmp %r10, %rax
  ja .Lreject
`)
	}
	s.WriteString("  xor %eax, %eax\n")
	if plan.hoist {
		s.WriteString("  pcmpeqd %xmm13, %xmm13\n  pslld $31, %xmm13\n")
	}
	if recipe != "scalar" {
		if recipe != "sse2-exact" {
			s.WriteString("  mov %rsi, %rcx\n  and $-8, %rcx\n  jz .Ltail\n")
		}
		s.WriteString(".Lvector:\n")
		k.emitLane(&s, regs, plan, 0, true)
		k.emitLane(&s, regs, plan, 16, true)
		s.WriteString("  add $8, %rax\n")
		if recipe != "sse2-exact" {
			s.WriteString("  cmp %rcx, %rax\n  jb .Lvector\n  cmp %rsi, %rax\n  je .Ldone\n")
		} else {
			s.WriteString("  cmp %rsi, %rax\n  jb .Lvector\n")
		}
	}
	if recipe != "sse2-exact" {
		s.WriteString(".Ltail:\n")
		k.emitLane(&s, regs, plan, 0, false)
		s.WriteString("  inc %rax\n  cmp %rsi, %rax\n  jb .Ltail\n")
	}
	s.WriteString(".Ldone:\n  xor %eax, %eax\n  ret\n.Lreject:\n  mov $1, %eax\n  ret\n")
	fmt.Fprintf(&s, ".size %s, .-%s\n.section .note.GNU-stack,\"\",@progbits\n", k.name, k.name)
	return s.String(), nil
}

// A two-address operation can overwrite its left operand on its last read.
// Keep the original single-operation sequence for existing timing snapshots.
func (k Kernel) registers() ([]int, error) {
	if len(k.graph.Nodes) == 0 {
		return nil, fmt.Errorf("empty map")
	}
	limit := 16
	last := make([]int, len(k.graph.Nodes)+2)
	for i, n := range k.graph.Nodes {
		if n.Op == "mul.wrap" || n.Op == "lt.u32" || n.Op == "select.u32" {
			limit = 14 // XMM14 and XMM15 are scratch registers.
		}
		for _, p := range n.Inputs {
			last[p] = i
		}
	}
	if len(k.graph.Nodes) == 1 {
		return []int{0, 1, 2}, nil
	}
	regs := []int{0, 1}
	until := make([]int, limit)
	for r := range until {
		until[r] = -1
	}
	until[0], until[1] = last[0], last[1]
	for i, n := range k.graph.Nodes {
		left := n.Inputs[0]
		dst := regs[left]
		if last[left] != i {
			dst = -1
			for r, end := range until {
				if end < i {
					dst = r
					break
				}
			}
			if dst < 0 {
				return nil, fmt.Errorf("port %d needs another register (%d available, no spills)", i+2, limit)
			}
		}
		regs = append(regs, dst)
		until[dst] = last[i+2]
	}
	return regs, nil
}

func (k Kernel) emitLane(s *strings.Builder, regs []int, plan selectionPlan, offset int, vector bool) {
	move := "movd"
	if vector {
		move = "movdqu"
	}
	fmt.Fprintf(s, "  %s %d(%%rdi,%%rax,4), %%xmm0\n  %s %d(%%rdx,%%rax,4), %%xmm1\n", move, offset, move, offset)
	for i, n := range k.graph.Nodes {
		if plan.skip[i+2] {
			continue
		}
		left, right, dst := regs[n.Inputs[0]], regs[n.Inputs[1]], regs[i+2]
		if n.Op == "lt.u32" {
			// Flipping bit 31 maps unsigned order to signed order. Read both
			// operands before replacing the condition, even for lt.u32(x,x).
			if plan.hoist {
				fmt.Fprintf(s, `  movdqa %%xmm%d, %%xmm14
  pxor %%xmm13, %%xmm14
  movdqa %%xmm%d, %%xmm%d
  pxor %%xmm13, %%xmm%[3]d
  pcmpgtd %%xmm14, %%xmm%[3]d
`, left, right, dst)
				if !plan.masks[i+2] {
					fmt.Fprintf(s, "  psrld $31, %%xmm%d\n", dst)
				}
				continue
			}
			fmt.Fprintf(s, `  pcmpeqd %%xmm14, %%xmm14
  pslld $31, %%xmm14
  movdqa %%xmm14, %%xmm15
  pxor %%xmm%d, %%xmm14
  pxor %%xmm%d, %%xmm15
  pcmpgtd %%xmm14, %%xmm15
`, left, right)
			if !plan.masks[i+2] {
				s.WriteString("  psrld $31, %xmm15\n")
			}
			fmt.Fprintf(s, "  movdqa %%xmm15, %%xmm%d\n", dst)
			continue
		}
		if plan.negate[i+2] {
			// (d ^ mask) - mask is d for zero and ~d + 1 for all ones.
			fmt.Fprintf(s, `  movdqa %%xmm%d, %%xmm15
  pxor %%xmm%d, %%xmm15
  psubd %%xmm%[2]d, %%xmm15
  movdqa %%xmm15, %%xmm%[3]d
`, regs[n.Inputs[2]], left, dst)
			continue
		}
		if n.Op == "select.u32" {
			// Blend with XOR so a value can also supply the condition.
			yes, no, mask := right, regs[n.Inputs[2]], left
			if !plan.masks[n.Inputs[0]] {
				fmt.Fprintf(s, "  pxor %%xmm14, %%xmm14\n  pcmpeqd %%xmm%d, %%xmm14\n", left)
				mask = 14
				yes, no = no, yes // mask is true on zero
			}
			fmt.Fprintf(s, `  movdqa %%xmm%d, %%xmm15
  pxor %%xmm%d, %%xmm15
  pand %%xmm%d, %%xmm15
  pxor %%xmm%d, %%xmm15
  movdqa %%xmm15, %%xmm%d
`, yes, no, mask, no, dst)
			continue
		}
		if dst != left {
			fmt.Fprintf(s, "  movdqa %%xmm%d, %%xmm%d\n", left, dst)
		}
		var op string
		switch n.Op {
		case "add.wrap":
			op = "paddd"
		case "sub.wrap":
			op = "psubd"
		case "xor.bits":
			op = "pxor"
		case "add.float", "sub.float", "mul.float":
			op = n.Op[:3] + "ss"
			if vector {
				op = n.Op[:3] + "ps"
			}
		case "mul.wrap":
			// SSE2 PMULUDQ multiplies lanes 0 and 2. Multiply the odd
			// lanes separately and interleave only the low 32 bits.
			if vector {
				fmt.Fprintf(s, "  pshufd $0xf5, %%xmm%d, %%xmm14\n  pshufd $0xf5, %%xmm%d, %%xmm15\n  pmuludq %%xmm15, %%xmm14\n", dst, right)
			}
			op = "pmuludq"
		default:
			panic("unhandled checked operation " + n.Op)
		}
		fmt.Fprintf(s, "  %s %%xmm%d, %%xmm%d\n", op, right, dst)
		if vector && n.Op == "mul.wrap" {
			fmt.Fprintf(s, "  pshufd $0x88, %%xmm%[1]d, %%xmm%[1]d\n  pshufd $0x88, %%xmm14, %%xmm14\n  punpckldq %%xmm14, %%xmm%[1]d\n", dst)
		}
	}
	fmt.Fprintf(s, "  %s %%xmm%d, %d(%%r8,%%rax,4)\n", move, regs[len(regs)-1], offset)
}
