package core

import "go/ast"

type FileOwner struct {
	Name    string `json:"name"`
	Line    int    `json:"line"`
	Cleanup string `json:"cleanup"`
}

func (e *emitter) declareFile(v *ast.ValueSpec, name string) {
	if len(v.Values) != 0 {
		e.fail(v, "file owners start closed")
	}
	x := e.allocate(v, name, local{typ: "File"}, 8)
	e.asm("movq $-1, %d(%%rbp)", x.offset)
	e.owners = append(e.owners, x)
	e.Files = append(e.Files, FileOwner{name, e.file.Position(v.Pos()).Line, "close on normal scope exit if still open"})
}

// Keep descriptor numbers private. Only the owner slot crosses the runtime
// boundary. Evaluate view bounds before the helper checks the current slot.
func (e *emitter) fileOperation(call *ast.CallExpr) bool {
	id, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "openRead", "createFile", "closeFile":
		return true
	case "readBytes", "writeBytes":
		if len(call.Args) > 0 {
			arg, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
			return ok && e.find(arg.Name).typ == "File"
		}
	}
	return false
}

func (e *emitter) fileCall(call *ast.CallExpr, name string) string {
	want := 2
	if name == "closeFile" {
		want = 1
	}
	if len(call.Args) != want {
		e.fail(call, "expected %d arguments to %s", want, name)
	}
	_, x := e.variable(ast.Unparen(call.Args[0]))
	if x.typ != "File" {
		e.fail(call, "%s requires a local File owner", name)
	}
	if want == 2 {
		e.view(call.Args[1], Parameter{Type: "[]u8", Mutable: name == "readBytes"}, map[string]bool{})
		e.asm("movq %%rax, %%rdx")
		e.pop("%rsi")
	}
	note(&e.FileOps, name)
	e.base(x, "%rdi")
	if e.depth%2 != 0 {
		e.asm("subq $8, %%rsp")
	}
	e.asm("call .Lcore_%s", name)
	if e.depth%2 != 0 {
		e.asm("addq $8, %%rsp")
	}
	if name == "readBytes" || name == "writeBytes" {
		return "i64"
	}
	return "i32"
}
