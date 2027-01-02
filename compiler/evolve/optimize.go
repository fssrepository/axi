// Package evolve defines the optional optimization passes of the Axi compiler.
package evolve

import (
	"fmt"
	"regexp"
	"sync"
)

// Local folds match complete instructions. Loop alternatives require a
// previously checked reduction with known access patterns.
type rule struct {
	name        string
	pattern     func() *regexp.Regexp
	replacement string
}

func fold(name, pattern, replacement string) rule {
	return rule{name, sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile("(?m)^  " + pattern + "$") }), "  " + replacement}
}

var rules = [...]rule{
	{"inline-predicate", nil, ""},
	fold("increment", `leaq (-[0-9]+\(%rbp\)), %rax
  pushq %rax
  movq \(%rax\), %rax
  pushq %rax
  movabsq \$1, %rax
  movq %rax, %rcx
  popq %rax
  addq %rcx, %rax
  popq %rcx
  movq %rax, \(%rcx\)`, `incq ${1}`),
	fold("clear-pair", `leaq (-[0-9]+\(%rbp\)), %rdi
  movq \$2, %rcx
  xorl %eax, %eax
  rep stosq`, `pxor %xmm0, %xmm0
  movdqu %xmm0, ${1}`),
	fold("stack-load", `leaq (-[0-9]+\(%rbp\)), %rax
  (mov[a-z]+) \(%rax\), (%[er]ax)`, `${2} ${1}, ${3}`),
	fold("right-operand", `pushq %rax
  (movq|movabsq) (\$[0-9]+|-[0-9]+\(%rbp\)), %rax
  movq %rax, %rcx
  popq %rax`, `${1} ${2}, %rcx`),
	fold("direct-branch", `set(e|b|a|be|ae|l|g|le|ge) %al
  movzbq %al, %rax
  testq %rax, %rax
  jz (\.Lcore[0-9]+)`, `jn${1} ${2}`),
	fold("short-constant", `movabsq (\$[0-9]{1,8}), %rax`, `movl ${1}, %eax`),
	fold("indexed-load", `leaq (\(%rcx,%rax,[1248]\)), %rax
  (mov[a-z]+) \(%rax\), (%[er]ax)`, `${2} ${1}, ${3}`),
	fold("simple-store", `leaq (-[0-9]+\(%rbp\)), %rax
  pushq %rax
  ((?:movabsq|movq|movl) [^\n]+, %[er]ax)
  popq %rcx
  movq %rax, \(%rcx\)`, `${2}
  movq %rax, ${1}`),
	fold("skip-dead-jump", `jmp (\.Lcore[0-9]+)
  jmp \.Lcore[0-9]+`, `jmp ${1}`),
	// Every copy keeps its key comparison. Stop at zero before the next
	// load, including the three new exits inside the unrolled group.
	fold("unroll-record-shift", `(cmpl %edx, -[0-9]+\(%rsi\)
  jn[a-z]+ (\.Lcore[0-9]+)
  movdqu -16\(%rsi\), %xmm0
  movdqu %xmm0, \(%rsi\)
  subq \$16, %rsi
  decq %rax)
  jnz (\.Lcore[0-9]+)`, `${1}
  jz ${2}
  ${1}
  jz ${2}
  ${1}
  jz ${2}
  ${1}
  jnz ${3}`),
	// Only the widening reduction emits this sequence. Preserve the order
	// of every addition and mask rejected values (including NaN) to +0.
	fold("mask-filter", `ucomiss %xmm1, %xmm0
  jbe (\.Lcore[0-9]+)
  cvtss2sd %xmm0, %xmm0
  addsd %xmm0, %xmm2`, `movaps %xmm1, %xmm3
  cmpltss %xmm0, %xmm3
  andps %xmm3, %xmm0
  cvtss2sd %xmm0, %xmm0
  addsd %xmm0, %xmm2`),
	{"exact-packed-sum", nil, ""},
	{"exact-fixed-sum", nil, ""},
	{"library-byte-search", nil, ""},
	{"split-byte-search", nil, ""},
	{"packed-offsets", nil, ""},
	// Transfer a 24-byte record in two disjoint pieces. Keep both loads
	// before either store, including when a record is assigned to itself.
	fold("record-tail", `movdqu \(%rax\), %xmm0
  movdqu 8\(%rax\), %xmm1
  movdqu %xmm0, \(%rcx\)
  movdqu %xmm1, 8\(%rcx\)`, `movdqu (%rax), %xmm0
  movq 16(%rax), %xmm1
  movdqu %xmm0, (%rcx)
  movq %xmm1, 16(%rcx)`),
	{"unroll-byte-count", nil, ""},
	{"batch-byte-count", nil, ""},
	{"register-runs", nil, ""},
	{"packed-runs", nil, ""},
	{"wide-runs", nil, ""},
	{"staged-runs", nil, ""},
	{"stride-runs", nil, ""},
	{"doubling-runs", nil, ""},
	{"paired-runs", nil, ""},
	{"unroll-histogram", nil, ""},
	{"two-table-histogram", nil, ""},
	{"four-table-histogram", nil, ""},
	{"stable-counting-sort", nil, ""},
	{"window-counting-sort", nil, ""},
	{"paired-window-sort", nil, ""},
	{"edge-runs", nil, ""},
	{"triple-runs", nil, ""},
	{"cursor-runs", nil, ""},
	{"direct-run-output", nil, ""},
	{"tiered-runs", nil, ""},
	{"narrow-runs", nil, ""},
	{"probe-runs", nil, ""},
	{"align-runs", nil, ""},
	{"lane-runs", nil, ""},
	{"quad-runs", nil, ""},
	{"branch-prefix-runs", nil, ""},
	{"defer-limit-runs", nil, ""},
	{"compact-scan-runs", nil, ""},
	{"leaf-runs", nil, ""},
}

const VariantCount = 1 << len(rules)

// Backend emits target instructions only for checked sites. Recipe
// composition and ordering belong to Evolve, including during replay.
type Backend interface {
	InlinePredicates(string) string
	LibrarySearch(string, bool, bool) string
	PackedSums(string, bool, bool) string
	UnrollCounts(string) string
	BatchCounts(string) string
	PackedOffsets(string, bool) string
	RegisterRuns(string, RunOptions) (string, bool)
	GroupHistograms(string, int, int) string
	CountingSorts(string, string) string
}

// Apply a single recipe. Enumerating and measuring alternatives is
// exclusive to the offline axi-evolve command.
func Apply(p Backend, code string, mask int, avx2 bool) (string, []string, error) {
	return (Recipe{Mask: mask}).Apply(p, code, avx2)
}

func (recipe Recipe) Apply(p Backend, code string, avx2 bool) (string, []string, error) {
	mask := recipe.Mask
	if recipe == (Recipe{}) {
		return code, nil, nil
	}
	if mask < 0 || mask >= VariantCount {
		return "", nil, fmt.Errorf("unknown program variant %d", mask)
	}

	var names []string
	packed := false
	var layout, sorter string
	opts := RunOptions{AVX2: avx2}
	width, tables := 4, 1
	library, split := false, false
	for i, r := range rules {
		if mask&(1<<i) == 0 {
			continue
		}
		if runStrategies&(1<<i) != 0 {
			switch r.name {
			case "paired-runs", "edge-runs", "triple-runs":
				if !avx2 {
					continue
				}
			}
			opts.Rule = r.name
			continue
		}
		before := code
		switch r.name {
		case "library-byte-search":
			library = true
		case "split-byte-search":
			split = true
		case "branch-prefix-runs":
			opts.BranchPrefix = true
		case "defer-limit-runs":
			opts.DeferLimit = true
		case "compact-scan-runs":
			opts.CompactScan = true
		case "leaf-runs":
			opts.Direct, opts.Leaf = true, true
		case "direct-run-output":
			opts.Direct = true
		case "cursor-runs":
			opts.Cursor = avx2
		case "align-runs":
			opts.Align = true
		case "lane-runs":
			opts.Lanes = avx2
		case "stable-counting-sort", "window-counting-sort", "paired-window-sort":
			sorter = r.name
		case "unroll-histogram":
			width = 8
		case "two-table-histogram":
			tables, layout = 2, r.name
		case "four-table-histogram":
			tables, layout = 4, r.name
		case "batch-byte-count":
			code = p.BatchCounts(code)
		case "unroll-byte-count":
			code = p.UnrollCounts(code)
		case "packed-offsets":
			code = p.PackedOffsets(code, avx2)
		case "inline-predicate":
			code = p.InlinePredicates(code)
		case "exact-packed-sum":
			code = p.PackedSums(code, avx2, false)
			packed = true
		case "exact-fixed-sum":
			if avx2 && !packed {
				code = p.PackedSums(code, true, true)
			}
		default:
			code = r.pattern().ReplaceAllString(code, r.replacement)
		}
		if before != code {
			names = append(names, r.name)
		}
	}
	if sorter != "" {
		if sorted := p.CountingSorts(code, sorter); sorted != code {
			code = sorted
			names = append(names, sorter)
		}
	}
	if width > 4 || tables > 1 {
		if grouped := p.GroupHistograms(code, tables, width); grouped != code {
			code = grouped
			if width > 4 {
				names = append(names, "unroll-histogram")
			}
			if layout != "" {
				names = append(names, layout)
			}
		}
	}
	if recipe.Runs.steps != 0 {
		opts.Rule = "generated-runs"
		opts.Plan = recipe.Runs
	}
	code, names = opts.apply(p, code, names)
	// Keep the original all-sites recipe stable. The split bit toggles
	// calls for scans that consume their delimiter, independent of scans
	// that stop on the matching byte.
	if library || split {
		optimized := p.LibrarySearch(code, library, library != split)
		if optimized != code {
			rule := "library-byte-search"
			if split {
				rule = "library-consume-byte"
				if library {
					rule = "library-locate-byte"
				}
			}
			names = append(names, rule)
			code = optimized
		}
	}
	return code, names, nil
}
