package core

import (
	"fmt"
	"github.com/fssrepository/axi/compiler/evolve"
)

// Each comparison lane is all ones or zero. Extract the eight sign bits
// directly instead of packing bytes and permuting the two 128-bit halves.
func runLaneMask(b *emitter, cursor bool) {
	address := "(%rdi,%rcx,4)"
	if cursor {
		address = "(%rdi)"
	}
	for i := 0; i < 8; i++ {
		b.asm("vpcmpgtd %d%s, %%ymm0, %%ymm%d", 32*i, address, i+1)
	}
	b.asm("vmovmskps %%ymm1, %%r11d")
	for i := 1; i < 8; i++ {
		b.asm("vmovmskps %%ymm%d, %%edx", i+1)
		b.asm("shlq $%d, %%rdx", 8*i)
		b.asm("orq %%rdx, %%r11")
	}
}

// All paths leave one failure bit per element in r11, first element low.
func runMaskAVX2(b *emitter, paired, cursor bool) {
	address := "(%rdi,%rcx,4)"
	if cursor {
		address = "(%rdi)"
	}
	// Separate register banks let independent halves make progress
	// while the first comparison or pack is still in flight.
	halves := 1
	if paired {
		halves = 2
	}
	for start := 0; start < 2; start += halves {
		for step := 0; step < 9; step++ {
			for half := 0; half < halves; half++ {
				first := 1 + 5*half
				switch step {
				case 0, 1, 2, 3:
					b.asm("vpcmpgtd %d%s, %%ymm0, %%ymm%d", 128*(start+half)+32*step, address, first+step)
				case 4, 5:
					dst := first + 2*(step-4)
					b.asm("vpackssdw %%ymm%d, %%ymm%d, %%ymm%d", dst+1, dst, dst)
				case 6:
					b.asm("vpacksswb %%ymm%d, %%ymm%d, %%ymm%d", first+2, first, first)
				case 7:
					b.asm("vpermd %%ymm%d, %%ymm5, %%ymm%d", first, first)
				case 8:
					b.asm("vpmovmskb %%ymm%d, %s", first, []string{"%r11d", "%edx"}[start+half])
				}
			}
		}
	}
	b.asm("shlq $32, %%rdx")
	b.asm("orq %%rdx, %%r11")
}

func runMaskSSE2(b *emitter, width int) {
	for base := 0; base < width; base += 16 {
		for j := 1; j <= 4; j++ {
			if width == 64 {
				b.asm("movdqu %d(%%rdi,%%rcx,4), %%xmm%d", 4*base+16*(j-1), j)
				b.asm("pcmpgtd %%xmm0, %%xmm%d", j)
			} else {
				b.asm("movdqu %d(%%rdi,%%rcx,4), %%xmm%d", 4*base+16*(j-1), j+4)
				b.asm("movaps %%xmm0, %%xmm%d", j)
				b.asm("pcmpgtd %%xmm%d, %%xmm%d", j+4, j)
			}
		}
		b.asm("packssdw %%xmm2, %%xmm1")
		b.asm("packssdw %%xmm4, %%xmm3")
		b.asm("packsswb %%xmm3, %%xmm1")
		if base == 0 {
			b.asm("pmovmskb %%xmm1, %%r11d")
		} else {
			b.asm("pmovmskb %%xmm1, %%edx")
			b.asm("shlq $%d, %%rdx", base)
			b.asm("orq %%rdx, %%r11")
		}
	}
	if width == 64 {
		b.asm("notq %%r11")
	}
}

// A bit in the intersection of shifts 1, 2 and 4 starts eight matches.
// Extend eight at a time until the next group cannot fit. Finish with
// at most seven more single steps. Keep the original mask for short runs.
func (r runLoop) longRuns(b *emitter, shrink, next string) {
	eight, advance := r.top+"_eight", r.top+"_advance"
	b.asm("movq %%r11, %%rdx")
	b.asm("shrq $1, %%rdx")
	b.asm("andq %%r11, %%rdx")
	for _, shift := range []int{2, 4} {
		b.asm("movq %%rdx, %%rax")
		b.asm("shrq $%d, %%rax", shift)
		b.asm("andq %%rax, %%rdx")
	}
	b.asm("jnz %s", eight)
	b.asm("cmpq $7, %%r9")
	b.asm("jae %s", next)
	b.asm("xorl %%eax, %%eax")
	b.asm("jmp %s", shrink)
	b.mark(eight)
	b.asm("xorl %%eax, %%eax")
	b.asm("decq %%rax")
	b.mark(advance)
	b.asm("addq $8, %%rax")
	b.asm("movq %%rdx, %%r11")
	b.asm("shrq $8, %%rdx")
	b.asm("andq %%r11, %%rdx")
	b.asm("jnz %s", advance)
}

// A failed extension from k to m bounds the longest run by m-1. Only
// refine the last nonzero mask if that bound can improve the winner.
// In a mixed block two runs of length 32 would need at least 65 lanes.
// All successful 32-lane starts therefore belong to one run.
func (r runLoop) doubleRuns(b *emitter, shrink, next string, opts evolve.RunOptions) {
	rule := opts.Rule
	levels := evolve.RunLevels(rule)
	if rule == "generated-runs" {
		levels = opts.Plan.Levels()
	}
	if rule == "triple-runs" {
		// A run of three starts at two consecutive pair starts. On sparse
		// input this avoids branching separately on runs of length one and two.
		// Preserve the original mask for an exact tie-breaking scan if needed.
		b.asm("movq %%r11, %%rdx")
		b.asm("shrq $1, %%rdx")
		b.asm("andq %%r11, %%rdx")
		b.asm("movq %%rdx, %%rax")
		b.asm("shrq $1, %%rax")
		b.asm("testq %%rdx, %%rax")
		b.asm("jz %s_short", r.top)
		b.asm("movq %%rdx, %%r11")
		levels = levels[1:]
	}
	for i, k := range levels[:len(levels)-1] {
		m := levels[i+1]
		b.asm("movq %%r11, %%rdx")
		// Keep the last confirmed mask in r11. A plan may skip any
		// number of branches. Each intersection still extends by at
		// most the current length so there are no unchecked gaps.
		for n := k; n < m; {
			shift := min(n, m-n)
			prev := "%r11"
			if n != k {
				b.asm("movq %%rdx, %%rax")
				prev = "%rax"
			}
			b.asm("shrq $%d, %%rdx", shift)
			b.asm("andq %s, %%rdx", prev)
			n += shift
		}
		b.asm("jz %s_small%d", r.top, k)
		b.asm("movq %%rdx, %%r11")
	}
	b.asm("bsrq %%r11, %%rax")
	b.asm("bsfq %%r11, %%rdx")
	b.asm("subq %%rdx, %%rax")
	b.asm("addq $32, %%rax")
	b.asm("cmpq %%r9, %%rax")
	b.asm("jbe %s", next)
	b.asm("movq %%rax, %%r9")
	b.asm("leaq (%%rcx,%%rdx), %%r10")
	b.asm("jmp %s", next)
	if rule == "triple-runs" {
		b.mark(r.top + "_short")
		b.asm("cmpq $2, %%r9")
		b.asm("jae %s", next)
		b.asm("xorl %%eax, %%eax")
		b.asm("jmp %s", shrink)
	}
	for i, k := range levels[:len(levels)-1] {
		b.mark(fmt.Sprintf("%s_small%d", r.top, k))
		b.asm("cmpq $%d, %%r9", levels[i+1]-1)
		b.asm("jae %s", next)
		if rule == "quad-runs" && k == 1 {
			// A failed four-wide probe left pair starts in rax.
			// If there are any, refine from length two, else from one.
			b.asm("testq %%rax, %%rax")
			b.asm("cmovneq %%rax, %%r11")
			b.asm("setne %%al")
			b.asm("movzbq %%al, %%rax")
		} else {
			b.asm("movl $%d, %%eax", k-1)
		}
		if levels[i+1] != 32 {
			b.asm("jmp %s", shrink)
		}
	}
}
