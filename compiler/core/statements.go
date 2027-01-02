package core

import (
	"fmt"
	"go/ast"
	"go/token"
	"slices"
	"strings"
)

type local struct {
	callback *Signature
	typ      string
	readOnly bool
	owned    bool
	offset   int
	count    int // -1 for a slice or owned buffer, positive for a fixed array
}

type emitter struct {
	insertions map[*ast.ForStmt]insertion
	resultSlot int
	afterIf    map[*ast.IfStmt]string
	guards     []indexGuard
	minimums   []lengthGuard
	owners     []local
	loopOwners int
	*compiler
	*Function
	out                   strings.Builder
	scopes                []map[string]local
	depth                 int
	end, trap, stop, step string
}

var argRegs = []string{"%rdi", "%rsi", "%rdx", "%rcx", "%r8", "%r9"}

func (c *compiler) emitFunction(fn *Function, code *strings.Builder) {
	e := &emitter{compiler: c, Function: fn}
	if c.collect {
		e.afterIf = make(map[*ast.IfStmt]string)
	}
	e.end, e.trap = e.newLabel(), e.newLabel()
	e.enter()
	e.parameters()
	returns := e.statements(fn.body.List)
	if !returns && fn.Result != "void" {
		c.fail(fn.body, "missing return in %s", fn.Name)
	}
	if !returns {
		e.release(0, false)
	}
	if e.depth != 0 {
		panic("unbalanced evaluation stack")
	}
	fn.Frame = (fn.Frame + 15) &^ 15
	fmt.Fprintf(code, ".globl %[1]s\n.type %[1]s,@function\n%[1]s:\n  pushq %%rbp\n  movq %%rsp, %%rbp\n  subq $%[2]d, %%rsp\n", fn.Name, fn.Frame)
	code.WriteString(e.out.String())
	fmt.Fprintf(code, "%s:\n  leave\n  ret\n%s:\n  ud2\n.size %[3]s, .-%[3]s\n", e.end, e.trap, fn.Name)
}

func (e *emitter) asm(format string, args ...any) { fmt.Fprintf(&e.out, "  "+format+"\n", args...) }

func (e *emitter) newLabel() string { e.label++; return fmt.Sprintf(".Lcore%d", e.label) }

func (e *emitter) mark(label string) { e.out.WriteString(label + ":\n") }

func (e *emitter) push() { e.asm("pushq %%rax"); e.depth++ }

func (e *emitter) pop(reg string) { e.asm("popq %s", reg); e.depth-- }

func (e *emitter) enter() { e.scopes = append(e.scopes, map[string]local{}) }

func (e *emitter) exit() { e.scopes = e.scopes[:len(e.scopes)-1] }

func (e *emitter) reserve(n ast.Node, size int) int {
	e.Frame += (size + 7) &^ 7
	if e.Frame > 65536 {
		e.fail(n, "frame larger than 64 KiB")
	}
	return -e.Frame
}

func (e *emitter) bind(n ast.Node, name string, v local) {
	if e.find(name).typ != "" || e.functions[name] != nil || e.records[name] != nil {
		e.fail(n, "duplicate or shadowed name %s", name)
	}
	e.scopes[len(e.scopes)-1][name] = v
}

func (e *emitter) allocate(n ast.Node, name string, v local, size int) local {
	v.offset = e.reserve(n, size)
	e.bind(n, name, v)
	return v
}

func (e *emitter) find(name string) local {
	for i := len(e.scopes) - 1; i >= 0; i-- {
		if v, ok := e.scopes[i][name]; ok {
			return v
		}
	}
	return local{}
}

func (e *emitter) variable(n ast.Expr) (string, local) {
	id, ok := n.(*ast.Ident)
	if !ok {
		e.fail(n, "expected a variable")
	}
	v := e.find(id.Name)
	if v.typ == "" {
		e.fail(id, "unknown variable %s", id.Name)
	}
	return id.Name, v
}

func (e *emitter) block(b *ast.BlockStmt) bool {
	e.enter()
	defer e.exit()
	before := len(e.owners)
	returned := e.statements(b.List)
	if !returned {
		e.release(before, false)
	}
	e.owners = e.owners[:before]
	return returned
}

func (e *emitter) statements(list []ast.Stmt) bool {
	before := len(e.minimums)
	defer func() { e.minimums = e.minimums[:before] }()
	returned := false
	for i := 0; i < len(list); i++ {
		s := list[i]
		if returned {
			e.fail(s, "unreachable statement")
		}
		if len(list)-i >= 3 && e.recordShift(list[i:i+3]) {
			i += 2
			continue
		}
		if loop, ok := s.(*ast.ForStmt); ok {
			if i >= 1 && e.reduction(loop, list[:i]) {
				continue
			}
			if n := e.byteScan(loop, list[i+1:]); n > 0 {
				i += n - 1
				continue
			}
		}
		returned = e.statement(s)
	}
	return returned
}

func (e *emitter) statement(s ast.Stmt) bool {
	switch n := s.(type) {
	case *ast.EmptyStmt:
	case *ast.BlockStmt:
		return e.block(n)
	case *ast.ReturnStmt:
		if e.Result == "void" {
			if len(n.Results) != 0 {
				e.fail(n, "unexpected result")
			}
		} else {
			if len(n.Results) != 1 {
				e.fail(n, "one result required")
			}
			if e.records[e.Result] != nil {
				e.returnRecord(n.Results[0])
				e.asm("jmp %s", e.end)
				return true
			}
			e.expr(n.Results[0], e.Result)
		}
		e.release(0, e.Result != "void")
		if floating(e.Result) {
			e.asm("movq %%rax, %%xmm0")
		}
		e.asm("jmp %s", e.end)
		return true
	case *ast.DeclStmt:
		d := n.Decl.(*ast.GenDecl)
		if d.Tok != token.VAR || len(d.Specs) != 1 {
			e.fail(n, "expected one variable")
		}
		v := d.Specs[0].(*ast.ValueSpec)
		if len(v.Names) != 1 || v.Type == nil || len(v.Values) > 1 {
			e.fail(v, "expected one typed variable")
		}
		name := e.name(v.Names[0])
		if named(v.Type, "File") {
			e.declareFile(v, name)
			return false
		}
		x := local{}
		size := 8
		if a, ok := v.Type.(*ast.ArrayType); ok {
			if named(a.Len, "owned") {
				e.declareBuffer(v, name, a)
				return false
			}
			x.typ, x.count = e.fixedArray(a)
			size = x.count * e.stride(x.typ)
		} else if id, ok := v.Type.(*ast.Ident); ok && e.records[id.Name] != nil {
			x.typ = id.Name
			size = e.stride(x.typ)
		} else {
			x.typ = e.scalar(v.Type)
		}
		if len(v.Values) > 0 {
			if x.count != 0 {
				e.fail(v, "arrays start zeroed")
			}
			if e.records[x.typ] != nil {
				e.initRecord(v, name, x.typ, v.Values[0])
				return false
			}
			e.expr(v.Values[0], x.typ)
			x = e.allocate(n, name, x, size)
			e.asm("movq %%rax, %d(%%rbp)", x.offset)
		} else {
			e.zeroed(n, name, x, size)
		}
	case *ast.AssignStmt:
		if len(n.Lhs) != 1 || len(n.Rhs) != 1 {
			e.fail(n, "expected single assignment")
		}
		if n.Tok == token.DEFINE {
			id, ok := n.Lhs[0].(*ast.Ident)
			if !ok {
				e.fail(n, "expected a name")
			}
			if call, ok := ast.Unparen(n.Rhs[0]).(*ast.CallExpr); ok {
				if t := e.returnedRecord(call); t != "" {
					e.initRecord(n, e.name(id), t, call)
					return false
				}
			}
			typ := e.expr(n.Rhs[0], "")
			x := e.allocate(n, e.name(id), local{typ: typ}, 8)
			e.asm("movq %%rax, %d(%%rbp)", x.offset)
		} else {
			e.assign(n.Lhs[0], n.Tok, n.Rhs[0])
		}
	case *ast.IncDecStmt:
		op := token.ADD_ASSIGN
		if n.Tok == token.DEC {
			op = token.SUB_ASSIGN
		}
		e.assign(n.X, op, &ast.BasicLit{ValuePos: n.Pos(), Kind: token.INT, Value: "1"})
	case *ast.IfStmt:
		if n.Init != nil {
			e.fail(n, "if initializer unsupported")
		}
		other, done := e.newLabel(), e.newLabel()
		e.condition(n.Cond, other)
		left := e.guardedBlock(n.Cond, n.Body)
		e.asm("jmp %s", done)
		e.mark(other)
		right := n.Else != nil && e.statement(n.Else)
		e.mark(done)
		if e.collect {
			e.afterIf[n] = done
		}
		if left && n.Else == nil {
			e.afterLengthExit(n.Cond)
		}
		return left && right
	case *ast.ForStmt:
		if e.prefixCopy(n) {
			return false
		}
		e.enter()
		defer e.exit()
		if n.Init != nil {
			e.statement(n.Init)
		}
		if e.histogram(n) {
			return false
		}
		oldStop, oldStep, oldOwners := e.stop, e.step, e.loopOwners
		e.loopOwners = len(e.owners)
		e.stop, e.step = e.newLabel(), e.newLabel()
		top := e.newLabel()
		e.Loops++
		e.mark(top)
		if n.Cond != nil {
			e.condition(n.Cond, e.stop)
		}
		e.guardedBlock(n.Cond, n.Body)
		if e.collect {
			e.noteOffsetLoop(n, top)
			e.noteRun(n, top, e.stop)
			e.noteSort(n, top, e.stop)
		}
		e.mark(e.step)
		if n.Post != nil {
			e.statement(n.Post)
		}
		e.asm("jmp %s", top)
		e.mark(e.stop)
		e.stop, e.step, e.loopOwners = oldStop, oldStep, oldOwners
	case *ast.BranchStmt:
		if e.stop == "" || n.Label != nil || (n.Tok != token.BREAK && n.Tok != token.CONTINUE) {
			e.fail(n, "expected break or continue inside loop")
		}
		e.release(e.loopOwners, false)
		label := e.stop
		if n.Tok == token.CONTINUE {
			label = e.step
		}
		e.asm("jmp %s", label)
	case *ast.ExprStmt:
		call, ok := n.X.(*ast.CallExpr)
		if !ok {
			e.fail(n, "expected a function call")
		}
		if e.fileOperation(call) {
			e.fail(call, "use the result of %s", call.Fun)
		}
		e.call(call)
	default:
		e.fail(s, "unsupported statement")
	}
	return false
}

func (e *emitter) condition(n ast.Expr, other string) {
	if e.growthCondition(n, other) {
		return
	}
	e.integer(n)
	e.asm("testq %%rax, %%rax")
	e.asm("jz %s", other)
}

func note(list *[]string, name string) {
	if !slices.Contains(*list, name) {
		*list = append(*list, name)
	}
}

func (e *emitter) zeroed(n ast.Node, name string, x local, size int) {
	x = e.allocate(n, name, x, size)
	e.asm("leaq %d(%%rbp), %%rdi", x.offset)
	e.asm("movq $%d, %%rcx", (size+7)/8)
	e.asm("xorl %%eax, %%eax")
	e.asm("rep stosq")
}
