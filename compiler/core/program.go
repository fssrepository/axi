// Package core checks Axi program units and lowers them directly to x86-64.
package core

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"regexp"
	"strconv"
	"strings"

	"github.com/fssrepository/axi/compiler/common"
)

type Parameter struct {
	Callback *Signature `json:"callback,omitempty"`
	Name     string     `json:"name"`
	Mutable  bool       `json:"mutable,omitempty"`
	Type     string     `json:"type"`
}

type Function struct {
	ResultBound *LengthBound `json:"result_bound,omitempty"`
	Files       []FileOwner  `json:"owned_files,omitempty"`
	FileOps     []string     `json:"file_operations,omitempty"`
	Indirect    []string     `json:"indirect_calls,omitempty"`
	References  []string     `json:"function_references,omitempty"`
	StackBytes  int          `json:"stack_argument_bytes,omitempty"`
	Streams     []string     `json:"streams,omitempty"`
	Buffers     []Buffer     `json:"owned_buffers,omitempty"`
	UsesFloat   bool         `json:"uses_float,omitempty"`
	Bounds      []Bound      `json:"bounds,omitempty"`
	Name        string       `json:"name"`
	Params      []Parameter  `json:"parameters"`
	Result      string       `json:"result"`
	Calls       []string     `json:"calls,omitempty"`
	Reads       []string     `json:"reads,omitempty"`
	Writes      []string     `json:"writes,omitempty"`
	Frame       int          `json:"frame_bytes"`
	Loops       int          `json:"loops"`
	body        *ast.BlockStmt
	counts      []byteCountLoop
	histograms  []string
	sorts       []recordSort
	runs        []runLoop
	reductions  []string
	scans       []byteSearch
	offsets     []offsetLoop
}

type Program struct {
	Name      string             `json:"program"`
	Records   map[string]*Record `json:"records,omitempty"`
	Functions []*Function        `json:"functions"`
	Code      string             `json:"-"`
}

type compiler struct {
	collect   bool
	file      *token.FileSet
	functions map[string]*Function
	records   map[string]*Record
	fields    map[string]map[string]int
	label     int
}

var widths = map[string]int{"f32": 4, "f64": 8, "i8": 1, "i16": 2, "i32": 4, "i64": 8, "u8": 1, "u16": 2, "u32": 4, "u64": 8}
var validName = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)

type diagnostic struct{ error }

func (c *compiler) fail(n ast.Node, msg string, args ...any) {
	panic(diagnostic{fmt.Errorf("line %d: %s", c.file.Position(n.Pos()).Line, fmt.Sprintf(msg, args...))})
}

// Reuse the standard expression and statement parser. Only punctuation and
// keywords are normalized. The Axi checker below owns types and semantics.
func syntax(src []byte) ([]byte, error) {
	var s scanner.Scanner
	f := token.NewFileSet().AddFile("", -1, len(src))
	var err error
	s.Init(f, src, func(pos token.Position, msg string) {
		if err == nil {
			err = fmt.Errorf("line %d: %s", pos.Line, msg)
		}
	}, 0)
	var out strings.Builder
	start, brackets := 0, 0
	for {
		pos, t, lit := s.Scan()
		if t == token.EOF {
			break
		}
		i := f.Offset(pos)
		if i < start {
			continue
		}
		switch {
		case t == token.IDENT && (lit == "program" || lit == "fn" || lit == "while"):
			out.Write(src[start:i])
			out.WriteString(map[string]string{"program": "package", "fn": "func", "while": "for"}[lit])
			start = i + len(lit)
		case t == token.LBRACK:
			brackets++
		case t == token.RBRACK:
			brackets--
		case t == token.COLON && brackets == 0:
			out.Write(src[start:i])
			out.WriteByte(' ')
			start = i + 1
		case t == token.SUB && i+1 < len(src) && src[i+1] == '>':
			out.Write(src[start:i])
			out.WriteString("  ")
			start = i + 2
		case t == token.PACKAGE || t == token.FUNC:
			return nil, fmt.Errorf("line %d: use program and fn declarations", f.Position(pos).Line)
		}
	}
	out.Write(src[start:])
	return []byte(out.String()), err
}

// Compile retains the checked sites required for subsequent optimization.
func Compile(src []byte) (Program, error) { return compile(src, true) }

// CompileDirect skips the discovery of optional optimization sites.
func CompileDirect(src []byte) (Program, error) { return compile(src, false) }

func compile(src []byte, collect bool) (program Program, err error) {
	// A diagnostic unwinds nested expression checks without returning partial code.
	defer func() {
		if v := recover(); v != nil {
			d, ok := v.(diagnostic)
			if !ok {
				panic(v)
			}
			program, err = Program{}, d.error
		}
	}()
	c := compiler{collect: collect, file: token.NewFileSet(), functions: map[string]*Function{}, records: map[string]*Record{}}
	raw, err := syntax(src)
	if err != nil {
		return Program{}, err
	}
	file, err := parser.ParseFile(c.file, "", raw, parser.SkipObjectResolution)
	if err != nil {
		return Program{}, err
	}
	program.Name = c.name(file.Name)
	c.declareRecords(file.Decls)
	program.Records = c.records
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			continue
		case *ast.FuncDecl:
			name := c.name(d.Name)
			if d.Body == nil || d.Recv != nil || d.Type.TypeParams != nil || c.functions[name] != nil || c.records[name] != nil {
				c.fail(d, "invalid or duplicate function %s", name)
			}
			fn := &Function{Name: name, Params: c.parameters(d.Type.Params), Result: c.resultType(d.Type.Results), body: d.Body}
			c.functions[name] = fn
			program.Functions = append(program.Functions, fn)
		default:
			c.fail(decl, "unsupported declaration")
		}
	}
	if len(program.Functions) == 0 {
		c.fail(file, "no functions")
	}
	c.deriveBounds(program.Functions)
	var code strings.Builder
	code.WriteString(".text\n")
	for _, fn := range program.Functions {
		c.emitFunction(fn, &code)
	}
	for _, fn := range program.Functions {
		if len(fn.Files) > 0 {
			code.WriteString(common.FileOperations)
			break
		}
	}
	code.WriteString(".section .note.GNU-stack,\"\",@progbits\n")
	program.Code = code.String()
	return program, nil
}

func (c *compiler) name(id *ast.Ident) string {
	switch id.Name {
	case "File", "openRead", "createFile", "closeFile", "void", "len", "grow", "readBytes", "writeBytes", "true", "false":
		c.fail(id, "invalid or reserved name %s", id.Name)
	}
	if !validName.MatchString(id.Name) || widths[id.Name] != 0 {
		c.fail(id, "invalid or reserved name %s", id.Name)
	}
	return id.Name
}

func (c *compiler) scalar(n ast.Expr) string {
	id, ok := n.(*ast.Ident)
	if !ok || widths[id.Name] == 0 {
		c.fail(n, "expected a numeric scalar type")
	}
	return id.Name
}

func (c *compiler) fieldName(field *ast.Field, seen map[string]int) string {
	if len(field.Names) != 1 || field.Tag != nil {
		c.fail(field, "expected one typed name")
	}
	name := c.name(field.Names[0])
	if _, exists := seen[name]; exists {
		c.fail(field, "duplicate %s", name)
	}
	seen[name] = len(seen)
	return name
}

func (c *compiler) parameters(list *ast.FieldList) []Parameter {
	seen := map[string]int{}
	var fields []Parameter
	for _, field := range list.List {
		name := c.fieldName(field, seen)
		p := c.parameter(field.Type)
		p.Name = name
		fields = append(fields, p)
	}
	return fields
}

func (c *compiler) number(n ast.Expr) uint64 {
	v, ok := n.(*ast.BasicLit)
	if !ok || v.Kind != token.INT {
		c.fail(n, "expected integer literal")
	}
	x, err := strconv.ParseUint(v.Value, 0, 64)
	if err != nil {
		c.fail(n, "integer out of range")
	}
	return x
}
