package maps

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func TestModuleChanges(t *testing.T) {
	dir := t.TempDir()
	const lib = "fn local(x:u32) -> u32\n    product = mul.wrap(x,x)\nexport fn square_u32(x:u32) -> u32\n    value = local(x)\n"
	const other = "export fn square_f32(x:f32) -> f32\n    value = mul.float(x,x)\n"
	path := filepath.Join(dir, "squares.axi")
	testutil.Write(t, dir, "squares.axi", lib+other)
	for _, file := range []string{"u32.axi", "f32.axi", "metrics.axi"} {
		data, err := os.ReadFile("../../benchmarks/squared_difference/axi/" + file)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Write(t, dir, file, string(data))
	}
	compile := func(file string) Artifact {
		t.Helper()
		k, err := ParseFile(filepath.Join(dir, file+".axi"))
		if err != nil {
			t.Fatal(err)
		}
		a, err := k.Build("", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	inspect := func() []Export {
		t.Helper()
		e, err := InterfaceFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	original := compile("u32")
	floating := compile("f32")
	if original.GraphID != squared(t, "u32").ID() {
		t.Fatal("private wrapper changed graph")
	}
	before := inspect()
	if len(before) != 2 || before[1].Name != "squares.square_u32" {
		t.Fatal(before)
	}
	deps := original.Dependencies()
	if len(deps) != 3 || deps[1].Name != "squares.local" || !slices.Equal(deps[2].Callers, []string{"metrics.squared_difference_u32"}) {
		t.Fatal(deps)
	}
	check := func(code, reason string) {
		t.Helper()
		testutil.Write(t, dir, "squares.axi", code+other)
		now := inspect()
		for _, prior := range []Artifact{original, floating} {
			review, err := prior.Affected(now)
			if err != nil {
				t.Fatal(err)
			}
			expected := []Change{}
			if reason != "" && prior.Symbol == "error_u32" {
				expected = append(expected, Change{"squares.square_u32", reason, []string{"metrics.squared_difference_u32"}})
			}
			if !reflect.DeepEqual(review.Changes, expected) {
				t.Fatalf("%v, want %v", review, expected)
			}
		}
	}
	check(strings.Replace(lib, "product", "renamed", 1), "")
	check(strings.Replace(lib, "mul.wrap", "add.wrap", 1), "inlined body changed")
	after := inspect()
	if before[1].Signature != after[1].Signature || before[1].Body == after[1].Body {
		t.Fatal("did not distinguish signature and body")
	}
	updated := compile("u32")
	if updated.GraphID == original.GraphID || updated.Implementation == original.Implementation || updated.Calls[0].ID == original.Calls[0].ID {
		t.Fatal("stale transitive caller")
	}
	if compile("f32").Assembly() != floating.Assembly() {
		t.Fatal("unrelated edit affected f32")
	}
	// Check both versions against independent C expressions in different binaries.
	for _, a := range []Artifact{original, updated} {
		expr := "d*d"
		if a.GraphID == updated.GraphID {
			expr = "d+d"
		}
		testutil.Write(t, dir, "map.s", a.Assembly())
		testutil.Write(t, dir, "main.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
extern int error_u32(uint32_t*,size_t,uint32_t*,size_t,uint32_t*,size_t);
int main(void){
 uint32_t a[17], b[17], out[17];
 for(unsigned i=0;i<17;i++){a[i]=42*i;b[i]=33*i+7;}
 assert(error_u32(a,17,b,17,out,17)==0);
 for(unsigned i=0;i<17;i++){uint32_t d=a[i]-b[i];assert(out[i]==`+expr+`);}
}`)
		testutil.Run(t, dir, "cc", "-O3", "main.c", "map.s", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
	check("export fn square_u32(x:u32,y:u32) -> u32\n    result = mul.wrap(x,y)\n", "signature changed")
	if _, err := ParseFile(filepath.Join(dir, "u32.axi")); err == nil || !strings.Contains(err.Error(), "metrics.axi: line 5") || !strings.Contains(err.Error(), "expects 2 arguments") {
		t.Fatal(err)
	}
	if _, err := InterfaceFile(filepath.Join(dir, "metrics.axi")); err == nil {
		t.Fatal("interface ignored broken export")
	}
	if compile("f32").Assembly() != floating.Assembly() {
		t.Fatal("unrelated signature change affected f32")
	}
	check("", "export removed")
	if compile("f32").Assembly() != floating.Assembly() {
		t.Fatal("unrelated removal affected f32")
	}
	if _, err := ParseFile(filepath.Join(dir, "u32.axi")); err == nil || !strings.Contains(err.Error(), "unknown operation squares.square_u32") {
		t.Fatal(err)
	}
}

func TestImportBoundaries(t *testing.T) {
	dir := t.TempDir()
	const fn = "export fn twice(x:u32) -> u32\n result = add.wrap(x,x)"
	testutil.Write(t, dir, "helpers.axi", "fn hidden(x:u32) -> u32\n y = add.wrap(x,x)\n"+fn)
	testutil.Write(t, dir, "left.axi", "import right\n"+fn)
	testutil.Write(t, dir, "right.axi", "import left\n"+fn)
	testutil.Write(t, dir, "empty.axi", "fn f(x:u32) -> u32\n y = add.wrap(x,x)")
	testutil.Write(t, dir, "program.axi", source)
	if err := os.Symlink("helpers.axi", filepath.Join(dir, "link.axi")); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"import helpers\n" + source + "\nout = helpers.hidden(s)": "unknown operation",
		"import helpers\n" + source + "\nout = twice(s)":          "unknown operation",
		"import helpers\nimport helpers\n" + source:               "duplicate import",
		"import left\n" + source:                                  "left -> right -> left",
		"import ../helpers\n" + source:                            "line 1",
		"import link\n" + source:                                  "regular sibling",
		"import program\n" + source:                               "cannot contain a map",
		"import empty\n" + source:                                 "at least one export",
		"import add\n" + source:                                   "reserved",
		"import absent\n" + source:                                "absent.axi",
		source + "\nimport helpers":                               "must precede",
		fn + "\n" + source:                                        "only library functions",
	} {
		testutil.Write(t, dir, "entry.axi", text)
		if _, err := ParseFile(filepath.Join(dir, "entry.axi")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if _, err := Parse("import helpers\n" + source); err == nil {
		t.Fatal("string parse read files")
	}
}

func TestDiamondImports(t *testing.T) {
	dir := t.TempDir()
	testutil.Write(t, dir, "shared.axi", "export fn mul2(x:u32) -> u32\n result = add.wrap(x,x)")
	for _, name := range []string{"left", "right"} {
		testutil.Write(t, dir, name+".axi", "import shared\nexport fn apply(x:u32) -> u32\n y = shared.mul2(x)")
	}
	testutil.Write(t, dir, "entry.axi", `import left
import right
map entry(a:u32[n], b:u32[n]) -> unique u32[n]
l = left.apply(a)
r = right.apply(b)
t = left.apply(r)
out = add.wrap(l,t)`)
	k, err := ParseFile(filepath.Join(dir, "entry.axi"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := k.Build("", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	deps := a.Dependencies()
	if len(deps) != 3 || !slices.Equal(deps[2].Callers, []string{"left.apply", "right.apply"}) {
		t.Fatal(deps)
	}
}
