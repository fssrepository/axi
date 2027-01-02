package core

import (
	"go/ast"
	"strings"

	"github.com/fssrepository/axi/compiler/evolve"
)

const VariantCount = evolve.VariantCount

func (p Program) Optimize(mask int) (string, []string, error) {
	return p.OptimizeForCPU(mask, false)
}

func (p Program) OptimizeForCPU(mask int, avx2 bool) (string, []string, error) {
	return evolve.Apply(p, p.Code, mask, avx2)
}

// A direct comparison of two parameters has no effects or other dependencies.
// Reload only their declared widths. The ABI leaves narrow high bits unspecified.
func (p Program) InlinePredicates(code string) string {
	for _, fn := range p.Functions {
		if len(fn.Params) != 2 || fn.Params[0].Type != "i32" || fn.Params[1].Type != "i32" || fn.Result != "u32" || len(fn.body.List) != 1 {
			continue
		}
		ret, ok := fn.body.List[0].(*ast.ReturnStmt)
		if !ok || len(ret.Results) != 1 {
			continue
		}
		cmp, ok := ret.Results[0].(*ast.BinaryExpr)
		if !ok || cmp.Op.Precedence() != 3 {
			continue
		}
		a, left := cmp.X.(*ast.Ident)
		b, right := cmp.Y.(*ast.Ident)
		if !left || !right || a.Name != fn.Params[0].Name || b.Name != fn.Params[1].Name {
			continue
		}
		cc := conditionCode(cmp.Op, true)
		code = strings.ReplaceAll(code, "  call "+fn.Name+"\n", "  cmpl %esi, %edi\n  set"+cc+" %al\n  movzbq %al, %rax\n")
	}
	return code
}

// OperationSites reports only loops whose typed effects the existing
// emitters recognize. Multiple sites in the measured entry are ambiguous.
func (fn *Function) OperationSites() []string {
	var ops []string
	for range fn.sorts {
		ops = append(ops, evolve.StableSort)
	}
	for range fn.runs {
		ops = append(ops, evolve.LongestRun)
	}
	return ops
}
