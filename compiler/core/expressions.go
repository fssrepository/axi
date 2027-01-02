package core

import (
	"go/ast"
	"go/token"
)

var suffix = map[int]string{1: "b", 2: "w", 4: "l", 8: "q"}
var low = map[int]string{1: "%al", 2: "%ax", 4: "%eax", 8: "%rax"}
var extend = map[string]string{"u8": "movzbq", "i8": "movsbq", "u16": "movzwq", "i16": "movswq", "i32": "movslq", "i64": "movq", "u64": "movq", "f64": "movq"}

func (e *emitter) load(t string, addr string) {
	if t == "u32" || t == "f32" {
		if addr == "%rax" {
			addr = "%eax"
		}
		e.asm("movl %s, %%eax", addr)
	} else {
		e.asm("%s %s, %%rax", extend[t], addr)
	}
}

func (e *emitter) normalize(t string) {
	if widths[t] < 8 {
		e.load(t, low[widths[t]])
	}
}

func (e *emitter) length(x local, reg string) {
	if x.count < 0 {
		e.asm("movq %d(%%rbp), %s", x.offset+8, reg)
	} else {
		e.asm("movq $%d, %s", x.count, reg)
	}
}

func (e *emitter) base(x local, reg string) {
	op := "leaq"
	if x.count < 0 {
		op = "movq"
	}
	e.asm("%s %d(%%rbp), %s", op, x.offset, reg)
}

func (e *emitter) fieldAddress(v *ast.SelectorExpr, read, write bool) Field {
	// Preserve the existing direct frame access for a local record.
	id, direct := v.X.(*ast.Ident)
	var x local
	if direct {
		_, x = e.variable(id)
		if x.count != 0 {
			e.fail(v, "index the record array before selecting a field")
		}
	} else {
		x.typ = e.address(v.X, read, write)
	}
	record := e.records[x.typ]
	if record == nil {
		e.fail(v, "expected a record, got %s", x.typ)
	}
	field, ok := e.lookupField(x.typ, v.Sel.Name)
	if !ok {
		e.fail(v, "unknown field %s", v.Sel.Name)
	}
	if direct {
		e.asm("leaq %d(%%rbp), %%rax", x.offset+field.Offset)
	} else if field.Offset != 0 {
		e.asm("addq $%d, %%rax", field.Offset)
	}
	return field
}

// An embedded array address may involve calls or a checked outer index.
// Materialize it once before evaluating an index or slice endpoints.
func (e *emitter) arrayBase(n ast.Expr, read, write bool) (string, local, bool) {
	if sel, ok := n.(*ast.SelectorExpr); ok {
		field := e.fieldAddress(sel, read, write)
		if field.Count == 0 {
			e.fail(sel, "expected an array field")
		}
		return arrayName(sel), local{typ: field.Type, count: field.Count}, true
	}
	name, x := e.variable(n)
	if x.count == 0 {
		e.fail(n, "expected an array or slice")
	}
	if x.count < 0 {
		if read {
			note(&e.Reads, name)
		}
		if write {
			if x.readOnly {
				e.fail(n, "cannot write through read-only slice %s", name)
			}
			note(&e.Writes, name)
		}
	}
	return name, x, false
}

func (e *emitter) address(n ast.Expr, read, write bool) string {
	switch v := n.(type) {
	case *ast.CallExpr:
		if write || e.returnedRecord(v) == "" {
			e.fail(n, "expected a readable record result")
		}
		return e.spillRecord(v)
	case *ast.Ident:
		_, x := e.variable(n)
		if x.typ == "File" {
			e.fail(n, "a File cannot be copied or used as a descriptor")
		}
		if x.callback != nil {
			e.fail(n, "a callback can only be called or forwarded")
		}
		if x.count != 0 {
			e.fail(n, "expected a single value")
		}
		e.base(x, "%rax")
		return x.typ
	case *ast.SelectorExpr:
		field := e.fieldAddress(v, read, write)
		if field.Count != 0 {
			e.fail(v, "index the array field or pass a view")
		}
		return field.Type
	case *ast.IndexExpr:
		name, x, embedded := e.arrayBase(v.X, read, write)
		if embedded {
			e.push()
		}
		e.checkedIndex(v, name, x)
		if embedded {
			e.pop("%rcx")
		} else {
			e.base(x, "%rcx")
		}
		stride := e.stride(x.typ)
		switch stride {
		case 1, 2, 4, 8:
			e.asm("leaq (%%rcx,%%rax,%d), %%rax", stride)
		default:
			e.asm("imulq $%d, %%rax", stride)
			e.asm("addq %%rcx, %%rax")
		}
		return x.typ
	}
	e.fail(n, "expected a variable, field or indexed element")
	return ""
}

func (e *emitter) assign(lhs ast.Expr, op token.Token, rhs ast.Expr) {
	// Write a large result directly only if the destination stays private.
	if name, ok := lhs.(*ast.Ident); ok && op == token.ASSIGN {
		v := e.find(name.Name)
		if r := e.records[v.typ]; v.count == 0 && r != nil && r.Size > 16 {
			if call, ok := ast.Unparen(rhs).(*ast.CallExpr); ok && e.returnedRecord(call) == v.typ && !passesField(call, name.Name) {
				e.callInto(call, v.offset)
				return
			}
		}
	}
	t := e.address(lhs, op != token.ASSIGN, true)
	e.push()
	if e.records[t] != nil {
		if op != token.ASSIGN {
			e.fail(lhs, "record assignment requires =")
		}
		e.copyRecord(t, rhs)
		return
	}
	if op != token.ASSIGN {
		e.load(t, "(%rax)")
		e.push()
	}
	e.expr(rhs, t)
	if op != token.ASSIGN {
		// The compound assignment tokens parallel ADD through AND_NOT.
		e.binary(lhs, token.ADD+(op-token.ADD_ASSIGN), t)
	}
	e.pop("%rcx")
	e.asm("mov%s %s, (%%rcx)", suffix[widths[t]], low[widths[t]])
}

func (e *emitter) integer(n ast.Expr) string {
	t := e.expr(n, "")
	if floating(t) {
		e.fail(n, "expected integer expression")
	}
	return t
}

func (e *emitter) expr(n ast.Expr, want string) string {
	t := e.value(n, want)
	if floating(t) {
		e.UsesFloat = true
	}
	if e.records[t] != nil {
		e.fail(n, "use a field or a typed record assignment")
	}
	if t == "void" || (want != "" && t != want) {
		e.fail(n, "expected %s value, got %s", want, t)
	}
	return t
}

func (e *emitter) value(n ast.Expr, want string) string {
	switch v := n.(type) {
	case *ast.ParenExpr:
		return e.expr(v.X, want)
	case *ast.BasicLit:
		if v.Kind == token.FLOAT || floating(want) {
			return e.floatLiteral(v, want)
		}
		x := e.number(n)
		if want == "" {
			want = "i64"
		}
		bits := 8 * widths[want]
		if want[0] == 'i' {
			bits--
		}
		if x>>bits != 0 {
			e.fail(n, "literal out of range for %s", want)
		}
		e.asm("movabsq $%d, %%rax", x)
		return want
	case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
		if id, ok := v.(*ast.Ident); ok && (id.Name == "true" || id.Name == "false") {
			if id.Name == "true" {
				e.asm("movl $1, %%eax")
			} else {
				e.asm("xorl %%eax, %%eax")
			}
			return "u32"
		}
		t := e.address(n, true, false)
		if e.records[t] != nil {
			e.fail(n, "use a field or a typed record assignment")
		}
		e.load(t, "(%rax)")
		return t
	case *ast.CallExpr:
		return e.call(v)
	case *ast.UnaryExpr:
		if v.Op == token.NOT {
			want = ""
		}
		if v.Op == token.SUB {
			if lit, ok := v.X.(*ast.BasicLit); ok && lit.Kind == token.INT {
				if want == "" {
					want = "i64"
				}
				if want[0] == 'i' && e.number(lit) == uint64(1)<<(8*widths[want]-1) {
					e.asm("movabsq $%d, %%rax", e.number(lit))
					e.normalize(want)
					return want
				}
			}
		}
		t := e.expr(v.X, want)
		if floating(t) {
			switch v.Op {
			case token.SUB:
				e.asm("btcq $%d, %%rax", widths[t]*8-1)
			case token.ADD:
			default:
				e.fail(n, "unsupported floating-point operator %s", v.Op)
			}
			return t
		}
		switch v.Op {
		case token.NOT:
			e.asm("testq %%rax, %%rax")
			e.truth("e")
			return "u32"
		case token.SUB:
			e.asm("negq %%rax")
		case token.XOR:
			e.asm("notq %%rax")
		case token.ADD:
		default:
			e.fail(n, "unsupported unary operation")
		}
		e.normalize(t)
		return t
	case *ast.BinaryExpr:
		if v.Op == token.LAND || v.Op == token.LOR {
			done := e.newLabel()
			e.integer(v.X)
			e.asm("testq %%rax, %%rax")
			if v.Op == token.LAND {
				// Keep this value-producing edge distinct from a statement branch.
				// The join reads %rax even when the right operand is skipped.
				e.asm("je %s", done)
			} else {
				e.asm("jnz %s", done)
			}
			e.integer(v.Y)
			e.mark(done)
			e.asm("testq %%rax, %%rax")
			e.truth("ne")
			return "u32"
		}
		if v.Op.Precedence() == 3 {
			want = ""
		}
		t := e.expr(v.X, want)
		e.push()
		e.expr(v.Y, t)
		return e.binary(n, v.Op, t)
	}
	e.fail(n, "unsupported expression")
	return ""
}

func (e *emitter) truth(cc string) { e.asm("set%s %%al", cc); e.asm("movzbq %%al, %%rax") }

func (e *emitter) binary(n ast.Expr, op token.Token, t string) string {
	e.asm("movq %%rax, %%rcx")
	e.pop("%rax")
	if floating(t) {
		return e.floatBinary(n, op, t)
	}
	signed := t[0] == 'i'
	switch op {
	case token.ADD, token.SUB, token.MUL, token.AND, token.OR, token.XOR:
		inst := map[token.Token]string{token.ADD: "add", token.SUB: "sub", token.MUL: "imul", token.AND: "and", token.OR: "or", token.XOR: "xor"}
		e.asm("%sq %%rcx, %%rax", inst[op])
	case token.QUO, token.REM:
		if signed {
			e.asm("cqto")
			e.asm("idivq %%rcx")
		} else {
			e.asm("xorl %%edx, %%edx")
			e.asm("divq %%rcx")
		}
		if op == token.REM {
			e.asm("movq %%rdx, %%rax")
		}
	case token.SHL, token.SHR:
		e.asm("cmpq $%d, %%rcx", 8*widths[t])
		e.asm("jae %s", e.trap)
		instr := "shl"
		if op == token.SHR {
			instr = "shr"
			if signed {
				instr = "sar"
			}
		}
		e.asm("%sq %%cl, %%rax", instr)
	case token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ:
		cc := conditionCode(op, signed)
		e.asm("cmpq %%rcx, %%rax")
		e.truth(cc)
		return "u32"
	default:
		e.fail(n, "unsupported operator %s", op)
	}
	e.normalize(t)
	return t
}

func (e *emitter) call(call *ast.CallExpr) string { return e.callInto(call, 0) }

func (e *emitter) callInto(call *ast.CallExpr, destination int) string {
	id, ok := call.Fun.(*ast.Ident)
	if !ok || call.Ellipsis.IsValid() {
		e.fail(call, "expected direct call")
	}
	name := id.Name
	if e.fileOperation(call) {
		return e.fileCall(call, name)
	}
	if name == "grow" {
		e.fail(call, "test grow directly in an if or loop condition")
	}
	if name == "len" || widths[name] > 0 {
		if len(call.Args) != 1 {
			e.fail(call, "expected one argument to %s", name)
		}
		n := call.Args[0]
		if name == "len" {
			_, x, _ := e.arrayBase(n, false, false)
			e.length(x, "%rax")
			return "u64"
		}
		if lit, ok := n.(*ast.BasicLit); ok && (lit.Kind == token.INT || floating(name)) {
			return e.expr(n, name)
		}
		from := e.expr(n, "")
		e.convert(from, name)
		return name
	}
	fn := e.callable(name)
	if name == "readBytes" || name == "writeBytes" {
		fn = e.stream(call, name)
	}
	if fn == nil || len(fn.Params) != len(call.Args) {
		e.fail(call, "unknown function or wrong argument count for %s", name)
	}
	space := e.arguments(call, fn, e.layout(fn, call), destination)
	v := e.find(name)
	if v.callback != nil {
		note(&e.Indirect, name)
		e.asm("movq %d(%%rbp), %%r11", v.offset)
		e.asm("testq %%r11, %%r11")
		e.asm("jz %s", e.trap)
		e.asm("call *%%r11")
	} else {
		note(&e.Calls, name)
		e.asm("call %s", fn.Name)
	}
	if space != 0 {
		e.asm("addq $%d, %%rsp", space)
		e.depth -= space / 8
	}
	if floating(fn.Result) {
		e.asm("movq %%xmm0, %%rax")
	} else if v.callback != nil && widths[fn.Result] != 0 {
		// Foreign functions need only supply the declared low bits.
		e.normalize(fn.Result)
	}
	return fn.Result
}

func conditionCode(op token.Token, signed bool) string {
	cc := map[token.Token]string{token.EQL: "e", token.NEQ: "ne", token.LSS: "b", token.GTR: "a", token.LEQ: "be", token.GEQ: "ae"}
	if signed {
		cc[token.LSS] = "l"
		cc[token.GTR] = "g"
		cc[token.LEQ] = "le"
		cc[token.GEQ] = "ge"
	}
	return cc[op]
}
