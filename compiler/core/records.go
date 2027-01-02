package core

import (
	"go/ast"
	"go/token"
)

// Fields retain declaration order. Round the stride to the largest
// field alignment so every element of an array has the same layout.
type Field struct {
	Name   string `json:"name"`
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Count  int    `json:"count,omitempty"`
}

type Record struct {
	Size      int     `json:"size"`
	Alignment int     `json:"alignment"`
	Fields    []Field `json:"fields"`
}

func align(n, alignment int) int { return (n + alignment - 1) &^ (alignment - 1) }

// Collect names first so layout never depends on module order. Resolve
// children once and reject cycles before checking any function signature.
func (c *compiler) declareRecords(decls []ast.Decl) {
	bodies := map[string]*ast.StructType{}
	var names []string
	for _, decl := range decls {
		d, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		if d.Tok != token.TYPE || len(d.Specs) != 1 {
			c.fail(d, "expected one record type")
		}
		spec := d.Specs[0].(*ast.TypeSpec)
		body, ok := spec.Type.(*ast.StructType)
		if !ok || spec.TypeParams != nil || spec.Assign.IsValid() {
			c.fail(d, "expected a struct")
		}
		name := c.name(spec.Name)
		if len(body.Fields.List) == 0 || c.records[name] != nil {
			c.fail(d, "empty or duplicate record %s", name)
		}
		names = append(names, name)
		bodies[name] = body
		c.records[name] = &Record{}
	}
	c.fields = make(map[string]map[string]int, len(names))
	for _, name := range names {
		c.layoutRecord(name, bodies)
	}
}

func (c *compiler) layoutRecord(name string, bodies map[string]*ast.StructType) {
	r := c.records[name]
	if r.Size != 0 {
		return
	}
	body := bodies[name]
	if r.Alignment != 0 {
		c.fail(body, "recursive record %s", name)
	}
	r.Alignment = 1
	size := 0
	r.Fields = make([]Field, 0, len(body.Fields.List))
	seen := make(map[string]int, len(body.Fields.List))
	c.fields[name] = seen
	for _, decl := range body.Fields.List {
		field := Field{Name: c.fieldName(decl, seen)}
		if a, ok := decl.Type.(*ast.ArrayType); ok {
			field.Type, field.Count = c.fixedArray(a)
		} else {
			field.Type = c.elementType(decl.Type)
		}
		width, alignment := widths[field.Type], widths[field.Type]
		if child := c.records[field.Type]; child != nil {
			c.layoutRecord(field.Type, bodies)
			width, alignment = child.Size, child.Alignment
		}
		r.Alignment = max(r.Alignment, alignment)
		field.Offset = align(size, alignment)
		r.Fields = append(r.Fields, field)
		size = field.Offset + width*max(field.Count, 1)
		if size > 65536 {
			c.fail(body, "record %s exceeds 64 KiB", name)
		}
	}
	r.Size = align(size, r.Alignment)
}

// Reuse the duplicate-name check as a compile-time index. AIM and the
// ABI still see fields in declaration order.
func (c *compiler) lookupField(t, name string) (Field, bool) {
	i, ok := c.fields[t][name]
	if !ok {
		return Field{}, false
	}
	return c.records[t].Fields[i], true
}

func (c *compiler) fixedArray(a *ast.ArrayType) (string, int) {
	if a.Len == nil {
		c.fail(a, "fixed arrays require a length")
	}
	n := c.number(a.Len)
	if n == 0 || n > 65536 {
		c.fail(a, "invalid array length")
	}
	return c.elementType(a.Elt), int(n)
}

func (c *compiler) elementType(n ast.Expr) string {
	if id, ok := n.(*ast.Ident); ok && c.records[id.Name] != nil {
		return id.Name
	}
	return c.scalar(n)
}

func (c *compiler) stride(t string) int {
	if r := c.records[t]; r != nil {
		return r.Size
	}
	return widths[t]
}

// The destination address is already saved on the stack. Resolve the
// source once before the first store, including any index expression.
func (e *emitter) copyRecord(t string, rhs ast.Expr) {
	if actual := e.address(ast.Unparen(rhs), true, false); actual != t {
		e.fail(rhs, "expected record %s, got %s", t, actual)
	}
	e.pop("%rcx")
	e.copyBytes(t)
}

func (e *emitter) initRecord(n ast.Node, name, t string, rhs ast.Expr) {
	if actual := e.address(ast.Unparen(rhs), true, false); actual != t {
		e.fail(rhs, "expected record %s, got %s", t, actual)
	}
	v := e.allocate(n, name, local{typ: t}, e.stride(t))
	e.base(v, "%rcx")
	e.copyBytes(t)
}

func (e *emitter) copyBytes(t string) {
	n := e.records[t].Size
	if n >= 16 && n <= 32 {
		// Read both ends before writing. Even a partial tail stays in bounds.
		e.asm("movdqu (%%rax), %%xmm0")
		if n > 16 {
			e.asm("movdqu %d(%%rax), %%xmm1", n-16)
		}
		e.asm("movdqu %%xmm0, (%%rcx)")
		if n > 16 {
			e.asm("movdqu %%xmm1, %d(%%rcx)", n-16)
		}
	} else {
		e.asm("movq %%rcx, %%rdi")
		e.asm("movq %%rax, %%rsi")
		e.asm("movq $%d, %%rcx", n)
		e.asm("rep movsb")
	}
}
