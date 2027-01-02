package core

import (
	"fmt"
	"go/ast"
	"strings"
)

// A System V eightbyte uses an SSE register only when all its fields
// are floating point. Nested records contribute each scalar at its absolute offset.
func (c *compiler) classes(t string) []bool {
	if strings.HasPrefix(t, "[]") {
		return []bool{false, false}
	}
	r := c.records[t]
	if r == nil {
		return []bool{floating(t)}
	}
	classes := make([]bool, (r.Size+7)/8)
	for i := range classes {
		classes[i] = true
	}
	c.classifyFields(r, 0, classes)
	return classes
}

func (c *compiler) classifyFields(r *Record, base int, classes []bool) {
	for _, f := range r.Fields {
		for i := 0; i < max(f.Count, 1); i++ {
			offset := base + f.Offset + i*c.stride(f.Type)
			if nested := c.records[f.Type]; nested != nil {
				c.classifyFields(nested, offset, classes)
			} else if !floating(f.Type) {
				classes[offset/8] = false
			}
		}
	}
}

// A slice crosses the boundary as two independent C arguments. An aggregate
// either fits entirely in its register banks or occupies a single stack slot.
type word struct {
	reg   string
	stack int
}
type argument struct {
	words []word
	block int // byte offset of a stack record, or -1
}
type layout struct {
	args           []argument
	stack          int
	indirectResult bool
}

func (c *compiler) layout(fn *Function, site ast.Node) layout {
	var l layout
	gp, fp := 0, 0
	if r := c.records[fn.Result]; r != nil && r.Size > 16 {
		l.indirectResult = true
		gp++ // rdi holds the caller's result address
	}
	for _, p := range fn.Params {
		a := argument{block: -1}
		record := c.records[p.Type]
		if record != nil {
			if record.Size > 16 {
				a.block = l.stack
			} else {
				g, f := gp, fp
				for _, sse := range c.classes(p.Type) {
					if sse {
						f++
					} else {
						g++
					}
				}
				if g > len(argRegs) || f > 8 {
					a.block = l.stack
				}
			}
		}
		if a.block >= 0 {
			l.stack += align(record.Size, 8)
		} else {
			for _, sse := range c.classes(p.Type) {
				var w word
				switch {
				case sse && fp < 8:
					w.reg = fmt.Sprintf("%%xmm%d", fp)
					fp++
				case !sse && gp < len(argRegs):
					w.reg = argRegs[gp]
					gp++
				default:
					w.stack = l.stack
					l.stack += 8
				}
				a.words = append(a.words, w)
			}
		}
		if l.stack > 65536 {
			c.fail(site, "stack arguments exceed 64 KiB")
		}
		l.args = append(l.args, a)
	}
	return l
}

func (e *emitter) parameters() {
	l := e.layout(e.Function, e.body)
	e.StackBytes = l.stack
	if l.indirectResult {
		e.resultSlot = e.reserve(e.body, 8)
		e.asm("movq %%rdi, %d(%%rbp)", e.resultSlot)
	}
	for i, p := range e.Params {
		a := l.args[i]
		v := local{typ: p.Type, callback: p.Callback}
		if strings.HasPrefix(p.Type, "[]") {
			v.typ, v.readOnly, v.count = p.Type[2:], !p.Mutable, -1
		}
		if a.block >= 0 {
			// The caller already copied this record into its argument area.
			v.offset = 16 + a.block
			e.bind(e.body, p.Name, v)
			continue
		}
		v = e.allocate(e.body, p.Name, v, 8*len(a.words))
		for j, w := range a.words {
			src := w.reg
			if src == "" {
				e.asm("movq %d(%%rbp), %%rax", 16+w.stack)
				src = "%rax"
			}
			e.asm("movq %s, %d(%%rbp)", src, v.offset+8*j)
		}
	}
}

// Evaluate left to right, saving register arguments below the outgoing
// area. Nested calls see the complete depth, including the alignment pad.
func (e *emitter) arguments(call *ast.CallExpr, fn *Function, l layout, destination int) int {
	space := l.stack
	if (e.depth+space/8)%2 != 0 {
		space += 8
	}
	if l.stack != 0 {
		e.asm("subq $%d, %%rsp", space)
		e.depth += space / 8
	}
	base := e.depth
	borrowed := map[string]bool{}
	for i, p := range fn.Params {
		arg := call.Args[i]
		if off := l.args[i].block; off >= 0 {
			if actual := e.address(ast.Unparen(arg), true, false); actual != p.Type {
				e.fail(arg, "expected record %s, got %s", p.Type, actual)
			}
			e.asm("leaq %d(%%rsp), %%rcx", off+8*(e.depth-base))
			e.copyBytes(p.Type)
			continue
		}
		if p.Callback != nil {
			e.callbackValue(arg, p.Callback)
		} else if strings.HasPrefix(p.Type, "[]") {
			e.view(arg, p, borrowed)
		} else if r := e.records[p.Type]; r != nil {
			e.recordInput(p.Type, arg, false)
			if r.Size > 8 {
				e.asm("movq %%rax, %%rcx")
				e.asm("movq (%%rcx), %%rax")
				e.push()
				e.asm("movq 8(%%rcx), %%rax")
			} else {
				e.asm("movq (%%rax), %%rax")
			}
		} else {
			e.expr(arg, p.Type)
		}
		e.push()
	}
	for i := len(l.args) - 1; i >= 0; i-- {
		words := l.args[i].words
		for j := len(words) - 1; j >= 0; j-- {
			w := words[j]
			switch {
			case w.reg == "":
				e.pop("%rax")
				e.asm("movq %%rax, %d(%%rsp)", w.stack+8*(e.depth-base))
			case strings.HasPrefix(w.reg, "%xmm"):
				e.pop("%rax")
				e.asm("movq %%rax, %s", w.reg)
			default:
				e.pop(w.reg)
			}
		}
	}
	if l.indirectResult {
		if destination == 0 {
			destination = e.reserve(call, e.stride(fn.Result))
		}
		e.asm("leaq %d(%%rbp), %%rdi", destination)
	}
	if l.stack == 0 && space != 0 {
		e.asm("subq $8, %%rsp")
		e.depth++
	}
	return space
}

func (c *compiler) resultRegs(t string) []string {
	integer, sse := []string{"%rax", "%rdx"}, []string{"%xmm0", "%xmm1"}
	var regs []string
	for _, fp := range c.classes(t) {
		if fp {
			regs = append(regs, sse[0])
			sse = sse[1:]
		} else {
			regs = append(regs, integer[0])
			integer = integer[1:]
		}
	}
	return regs
}

func (e *emitter) returnedRecord(call *ast.CallExpr) string {
	id, ok := call.Fun.(*ast.Ident)
	if ok {
		if fn := e.callable(id.Name); fn != nil && e.records[fn.Result] != nil {
			return fn.Result
		}
	}
	return ""
}

// Spill a returned record once, including when a field is read from a call.
func (e *emitter) spillRecord(call *ast.CallExpr) string {
	t := e.call(call)
	if e.stride(t) > 16 {
		return t // The ABI returns the destination in rax.
	}
	offset := e.reserve(call, e.stride(t))
	for i, reg := range e.resultRegs(t) {
		e.asm("movq %s, %d(%%rbp)", reg, offset+8*i)
	}
	e.asm("leaq %d(%%rbp), %%rax", offset)
	return t
}

// Leave the address of a register-sized copy in rax. The last element
// of a foreign slice can end at a page boundary. Read only its exact bytes.
// A return also has to survive release of any owner containing the value.
func (e *emitter) recordInput(t string, n ast.Expr, returning bool) {
	if actual := e.address(ast.Unparen(n), true, false); actual != t {
		e.fail(n, "expected record %s, got %s", t, actual)
	}
	size := e.stride(t)
	if size%8 == 0 && (!returning || len(e.owners) == 0) {
		return
	}
	slot := e.reserve(n, size)
	if size%8 != 0 {
		e.asm("movq $0, %d(%%rbp)", slot+size/8*8)
	}
	e.asm("movq %%rax, %%rsi")
	e.asm("leaq %d(%%rbp), %%rdi", slot)
	e.asm("movq $%d, %%rcx", size)
	e.asm("rep movsb")
	e.asm("leaq %d(%%rbp), %%rax", slot)
}

func (e *emitter) returnRecord(n ast.Expr) {
	if e.resultSlot != 0 {
		if actual := e.address(ast.Unparen(n), true, false); actual != e.Result {
			e.fail(n, "expected record %s, got %s", e.Result, actual)
		}
		e.asm("movq %d(%%rbp), %%rcx", e.resultSlot)
		e.copyBytes(e.Result)
		e.asm("movq %d(%%rbp), %%rax", e.resultSlot)
		e.release(0, true)
		return
	}
	e.recordInput(e.Result, n, true)
	e.release(0, true)
	e.asm("movq %%rax, %%rcx")
	for i, reg := range e.resultRegs(e.Result) {
		e.asm("movq %d(%%rcx), %s", i*8, reg)
	}
}
