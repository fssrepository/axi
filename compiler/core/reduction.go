package core

import (
	"fmt"
	"go/ast"
	"go/token"
	"strings"
)

// A zero-initialized local can be declared before a loop or in its
// initializer. Only recognize an explicit type and a literal zero.
func zeroLocal(s ast.Stmt) (name, typ string) {
	switch d := s.(type) {
	case *ast.DeclStmt:
		decl, ok := d.Decl.(*ast.GenDecl)
		if !ok || decl.Tok != token.VAR || len(decl.Specs) != 1 {
			return "", ""
		}
		spec, ok := decl.Specs[0].(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || len(spec.Values) > 1 {
			return "", ""
		}
		id, ok := spec.Type.(*ast.Ident)
		if !ok {
			return "", ""
		}
		if len(spec.Values) > 0 && !constant(spec.Values[0], "0") {
			lit, ok := spec.Values[0].(*ast.BasicLit)
			if !ok || !floating(id.Name) || lit.Value != "0.0" {
				return "", ""
			}
		}
		return spec.Names[0].Name, id.Name
	case *ast.AssignStmt:
		if d.Tok != token.DEFINE || len(d.Lhs) != 1 || len(d.Rhs) != 1 {
			return "", ""
		}
		id, ok := d.Lhs[0].(*ast.Ident)
		cast, call := d.Rhs[0].(*ast.CallExpr)
		if ok && call && named(cast.Fun, "u64") && !cast.Ellipsis.IsValid() && len(cast.Args) == 1 && constant(cast.Args[0], "0") {
			return id.Name, "u64"
		}
	}
	return "", ""
}

// The sum must immediately precede the index declaration. The index
// declared inside a for header stays local to that loop.
func reductionInputs(n *ast.ForStmt, prev []ast.Stmt) (total, idx, typ string) {
	init := n.Init
	if init == nil {
		if len(prev) < 2 {
			return "", "", ""
		}
		init = prev[len(prev)-1]
		prev = prev[:len(prev)-1]
	}
	if len(prev) == 0 {
		return "", "", ""
	}
	idx, t := zeroLocal(init)
	if t != "u64" {
		return "", "", ""
	}
	total, typ = zeroLocal(prev[len(prev)-1])
	return total, idx, typ
}

func indexed(n ast.Expr, array, index string) bool {
	x, ok := n.(*ast.IndexExpr)
	return ok && named(x.X, array) && named(x.Index, index)
}

// A single conditional followed by one increment has the same step
// whether written in the for header or at the end of the body.
func loopIncrement(n *ast.ForStmt) *ast.Ident {
	step := n.Post
	if step == nil && len(n.Body.List) == 2 {
		step = n.Body.List[1]
	} else if step == nil || len(n.Body.List) != 1 {
		return nil
	}
	inc, ok := step.(*ast.IncDecStmt)
	if !ok || inc.Tok != token.INC {
		return nil
	}
	idx, _ := inc.X.(*ast.Ident)
	return idx
}

// The proof rules and both lowerings must agree on the exact loop shape.
func loopInput(n *ast.ForStmt, idx string) *ast.Ident {
	if step := loopIncrement(n); step == nil || step.Name != idx {
		return nil
	}
	cond, ok := n.Cond.(*ast.BinaryExpr)
	if !ok || cond.Op != token.LSS || !named(cond.X, idx) {
		return nil
	}
	length, ok := cond.Y.(*ast.CallExpr)
	if !ok || !named(length.Fun, "len") || len(length.Args) != 1 || length.Ellipsis.IsValid() {
		return nil
	}
	a, _ := length.Args[0].(*ast.Ident)
	return a
}

func reductionShape(n *ast.ForStmt, idx string) (*ast.Ident, *ast.BinaryExpr, ast.Stmt) {
	a := loopInput(n, idx)
	if a == nil {
		return nil, nil, nil
	}
	branch, ok := n.Body.List[0].(*ast.IfStmt)
	if !ok || branch.Init != nil || branch.Else != nil || len(branch.Body.List) != 1 {
		return nil, nil, nil
	}
	test, ok := branch.Cond.(*ast.BinaryExpr)
	if !ok {
		return nil, nil, nil
	}
	return a, test, branch.Body.List[0]
}

// Carry the accumulator and index in registers for a side-effect-free
// byte count or a threshold test followed by an ordered widening sum.
func (e *emitter) reduction(n *ast.ForStmt, previous []ast.Stmt) bool {
	total, idx, typ := reductionInputs(n, previous)
	sum := e.find(total)
	if idx == "" || (typ != "f64" && typ != "u64") || sum.typ != typ || sum.count != 0 {
		return false
	}
	a, test, body := reductionShape(n, idx)
	if a == nil {
		return false
	}
	data := e.find(a.Name)
	if data.count == 0 || (sum.typ == "f64" && data.typ != "f32") || (sum.typ == "u64" && data.typ != "u8") {
		return false
	}
	if data.typ == "u8" {
		value := e.countValue(a.Name, idx, total, test, body)
		if value == nil {
			return false
		}
		if n.Init != nil {
			e.enter()
			defer e.exit()
			e.zeroed(n.Init, e.name(n.Init.(*ast.AssignStmt).Lhs[0].(*ast.Ident)), local{typ: "u64"}, 8)
		}
		return e.byteCount(n, a.Name, idx, total, value)
	}
	if n.Init != nil {
		return false
	}
	i := e.find(idx)
	if test.Op != token.GTR || !indexed(test.X, a.Name, idx) {
		return false
	}
	limit, ok := test.Y.(*ast.Ident)
	if !ok {
		return false
	}
	threshold := e.find(limit.Name)
	if threshold.typ != "f32" || threshold.count != 0 {
		return false
	}
	add, ok := body.(*ast.AssignStmt)
	if !ok || add.Tok != token.ADD_ASSIGN || len(add.Lhs) != 1 || len(add.Rhs) != 1 || !named(add.Lhs[0], total) {
		return false
	}
	cast, ok := add.Rhs[0].(*ast.CallExpr)
	if !ok || !named(cast.Fun, "f64") || len(cast.Args) != 1 || cast.Ellipsis.IsValid() || !indexed(cast.Args[0], a.Name, idx) {
		return false
	}

	if data.count < 0 {
		note(&e.Reads, a.Name)
	}
	e.UsesFloat = true
	e.bound(n, a.Name, idx, "guarded", "zero start, skip empty input and stop at length, with complete groups only for packed loads")
	e.Loops++
	loop, skip, done := e.newLabel(), e.newLabel(), e.newLabel()
	if e.collect {
		e.reductions = append(e.reductions, loop)
	}
	e.length(data, "%rcx")
	e.asm("testq %%rcx, %%rcx")
	e.asm("jz %s", done)
	e.base(data, "%rdi")
	e.asm("movss %d(%%rbp), %%xmm1", threshold.offset)
	e.asm("pxor %%xmm2, %%xmm2")
	e.asm("xorl %%eax, %%eax")
	// For nonempty input, index 0 is valid. Only an increment followed
	// by an unsigned comparison can reach the next load.
	e.mark(loop)
	e.asm("movss (%%rdi,%%rax,4), %%xmm0")
	e.asm("ucomiss %%xmm1, %%xmm0")
	e.asm("jbe %s", skip)
	e.asm("cvtss2sd %%xmm0, %%xmm0")
	e.asm("addsd %%xmm0, %%xmm2")
	e.mark(skip)
	e.asm("incq %%rax")
	e.asm("cmpq %%rcx, %%rax")
	e.asm("jb %s", loop)
	e.asm("movq %%rax, %d(%%rbp)", i.offset)
	e.asm("movsd %%xmm2, %d(%%rbp)", sum.offset)
	e.mark(done)
	return true
}

// For 2^k <= n < 2^(k+1), accepted positive normal f32 values with
// exponents in [E, E+28-k] have sums that fit in 24+(28-k)+(k+1)=53
// binary digits in units of 2^(E-23). All partial sums are exact in f64.
// Check the maximum while accumulating. If the bound fails, discard the
// speculative result and execute the original loop from index zero.
func (p Program) PackedSums(code string, avx2, fixed bool) string {
	lanes, body := "4", packedSSE
	if avx2 {
		lanes, body = "32", packedAVX()
	}
	prefix := strings.Replace(packedGuard, "@width", lanes, 1) + body + packedExit
	if fixed {
		prefix = fixedAVX() + packedExit
	}
	for _, fn := range p.Functions {
		for _, loop := range fn.reductions {
			label := "\n" + loop + ":\n"
			back := "\n  jb " + loop + "\n"
			code = strings.Replace(code, back, back+loop+"_finish:\n", 1)
			code = strings.Replace(code, label, strings.ReplaceAll(prefix, "@loop", loop)+label, 1)
		}
	}
	return code
}

// xmm1 is the threshold. xmm2, rax start at zero. rcx is the full count.
// The tail continues in order from the exact prefix, even if its own
// exponents exceed the bound. Only complete vectors are loaded.
const packedGuard = `
  movq %rcx, %rdx
  andq $-@width, %rdx
  jz @loop
  bsrq %rcx, %r8
  cmpl $28, %r8d
  ja @loop
  movd %xmm1, %r9d
  shrl $23, %r9d
  testl %r9d, %r9d
  jz @loop
  cmpl $255, %r9d
  jae @loop
  addl $29, %r9d
  subl %r8d, %r9d
  cmpl $255, %r9d
  ja @loop
  shll $23, %r9d
  movd %r9d, %xmm6
`

const packedSSE = `  shufps $0, %xmm6, %xmm6
  shufps $0, %xmm1, %xmm1
  pxor %xmm4, %xmm4
  pxor %xmm5, %xmm5
@loop_pack:
  movups (%rdi,%rax,4), %xmm0
  movaps %xmm1, %xmm3
  cmpltps %xmm0, %xmm3
  andps %xmm3, %xmm0
  maxps %xmm0, %xmm5
  cvtps2pd %xmm0, %xmm3
  addpd %xmm3, %xmm2
  movhlps %xmm0, %xmm0
  cvtps2pd %xmm0, %xmm0
  addpd %xmm0, %xmm4
  addq $4, %rax
  cmpq %rdx, %rax
  jb @loop_pack
  cmpleps %xmm5, %xmm6
  movmskps %xmm6, %r8d
  testl %r8d, %r8d
  jnz @loop_restart
  addpd %xmm4, %xmm2
  movhlps %xmm2, %xmm0
  addsd %xmm0, %xmm2
`

// Accepted lanes contain positive normal values, infinity or zero. Their
// unsigned bit patterns have the same ordering as their numeric values.
func packedAVX() string {
	var body strings.Builder
	body.WriteString(`  vbroadcastss %xmm6, %ymm6
  vbroadcastss %xmm1, %ymm1
  vxorpd %ymm2, %ymm2, %ymm2
  vxorpd %ymm4, %ymm4, %ymm4
  vpxor %ymm5, %ymm5, %ymm5
  vxorpd %ymm8, %ymm8, %ymm8
  vxorpd %ymm9, %ymm9, %ymm9
  vpxor %ymm10, %ymm10, %ymm10
  .p2align 5
@loop_pack:
`)
	// Alternate accumulator registers across groups to break the running
	// dependency. Each load consumes eight inputs, four loads per iteration.
	for j := 0; j < 4; j++ {
		low, high, maximum := 2, 4, 5
		if j%2 == 1 {
			low, high, maximum = 8, 9, 10
		}
		fmt.Fprintf(&body, `  vmovups %d(%%rdi,%%rax,4), %%ymm0
  vcmplt_oqps %%ymm0, %%ymm1, %%ymm3
  vandps %%ymm3, %%ymm0, %%ymm0
  vpmaxud %%ymm0, %%ymm%[2]d, %%ymm%[2]d
  vcvtps2pd %%xmm0, %%ymm3
  vaddpd %%ymm3, %%ymm%[3]d, %%ymm%[3]d
  vextractf128 $1, %%ymm0, %%xmm0
  vcvtps2pd %%xmm0, %%ymm0
  vaddpd %%ymm0, %%ymm%[4]d, %%ymm%[4]d
`, 32*j, maximum, low, high)
	}
	body.WriteString(`  addq $32, %rax
  cmpq %rdx, %rax
  jb @loop_pack
  vpmaxud %ymm10, %ymm5, %ymm5
  vaddpd %ymm8, %ymm2, %ymm2
  vaddpd %ymm9, %ymm4, %ymm4
  vcmple_oqps %ymm5, %ymm6, %ymm6
  vmovmskps %ymm6, %r8d
  vaddpd %ymm4, %ymm2, %ymm2
  vextractf128 $1, %ymm2, %xmm0
  vaddpd %xmm0, %xmm2, %xmm2
  vunpckhpd %xmm2, %xmm2, %xmm0
  vaddsd %xmm0, %xmm2, %xmm2
  vzeroupper
  testl %r8d, %r8d
  jnz @loop_restart
`)
	return body.String()
}

const packedExit = `  cmpq %rcx, %rax
  je @loop_finish
  jmp @loop
@loop_restart:
  pxor %xmm2, %xmm2
  xorl %eax, %eax`

// An accepted normal f32 is a 24-bit significand times a power of two.
// With at most four places of alignment, sixteen terms fit in an unsigned
// 32-bit lane and fewer than 2^25 terms fit exactly in a binary64 sum.
// An excluded lane is zero. Its exponent difference underflows and the
// variable shift by >= 32 clears the implicit leading bit as well.
func fixedAVX() string {
	var body strings.Builder
	body.WriteString(`
  cmpq $33554432, %rcx
  jae @loop
  movq %rcx, %rdx
  andq $-128, %rdx
  jz @loop
  movd %xmm1, %r9d
  shrl $23, %r9d
  testl %r9d, %r9d
  jz @loop
  cmpl $250, %r9d
  ja @loop
  vmovd %r9d, %xmm7
  vpbroadcastd %xmm7, %ymm7
  vpbroadcastd %xmm1, %ymm1
  vpcmpeqd %ymm8, %ymm8, %ymm8
  vpsrld $9, %ymm8, %ymm8
  vpcmpeqd %ymm9, %ymm9, %ymm9
  vpsubd %ymm9, %ymm8, %ymm9
  vpxor %ymm12, %ymm12, %ymm12
  vpxor %ymm13, %ymm13, %ymm13
  vpxor %ymm14, %ymm14, %ymm14
  vpxor %ymm15, %ymm15, %ymm15
  .p2align 5
@loop_fixed:
`)
	// Signed bit order excludes all negatives. A positive NaN or infinity
	// will exceed the maximum permitted encoding and force a full restart.
	for i := 0; i < 16; i++ {
		fmt.Fprintf(&body, `  vmovdqu %d(%%rdi,%%rax,4), %%ymm0
  vpcmpgtd %%ymm1, %%ymm0, %%ymm2
  vpand %%ymm2, %%ymm0, %%ymm0
  vpmaxud %%ymm0, %%ymm%[2]d, %%ymm%[2]d
  vpsrld $23, %%ymm0, %%ymm2
  vpsubd %%ymm7, %%ymm2, %%ymm2
  vpand %%ymm8, %%ymm0, %%ymm0
  vpor %%ymm9, %%ymm0, %%ymm0
`, i*32, 13+i%2)
		if i < 2 {
			fmt.Fprintf(&body, "  vpsllvd %%ymm2, %%ymm0, %%ymm%d\n", 10+i)
		} else {
			fmt.Fprintf(&body, "  vpsllvd %%ymm2, %%ymm0, %%ymm0\n  vpaddd %%ymm0, %%ymm%[1]d, %%ymm%[1]d\n", 10+i%2)
		}
	}
	body.WriteString(`  vpaddd %ymm10, %ymm11, %ymm10
  vpsrlq $32, %ymm10, %ymm11
  vpblendd $170, %ymm15, %ymm10, %ymm10
  vpaddq %ymm11, %ymm10, %ymm10
  vpaddq %ymm10, %ymm12, %ymm12
  addq $128, %rax
  cmpq %rdx, %rax
  jb @loop_fixed
  vpmaxud %ymm13, %ymm14, %ymm13
  leal 5(%r9), %r8d
  shll $23, %r8d
  decl %r8d
  vmovd %r8d, %xmm0
  vpbroadcastd %xmm0, %ymm0
  vpcmpgtd %ymm0, %ymm13, %ymm0
  vpmovmskb %ymm0, %r8d
  vextracti128 $1, %ymm12, %xmm0
  vpaddq %xmm12, %xmm0, %xmm0
  vpsrldq $8, %xmm0, %xmm2
  vpaddq %xmm2, %xmm0, %xmm0
  vmovq %xmm0, %r10
  vzeroupper
  testl %r8d, %r8d
  jnz @loop_restart
  addq $873, %r9
  shlq $52, %r9
  movq %r9, %xmm0
  cvtsi2sdq %r10, %xmm2
  mulsd %xmm0, %xmm2
`)
	return body.String()
}
