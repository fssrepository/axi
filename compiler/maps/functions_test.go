package maps

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func squared(t *testing.T, element string) Kernel {
	t.Helper()
	k, err := ParseFile("../../benchmarks/squared_difference/axi/" + element + ".axi")
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestFunctions(t *testing.T) {
	for _, element := range []string{"u32", "f32"} {
		k := squared(t, element)
		flat := mustParse(t, k.Source())
		if flat.ID() != k.ID() || len(flat.calls) != 0 || len(k.calls) != 2 {
			t.Fatal(k.Source(), k.calls)
		}
		outer, inner := k.calls[0], k.calls[1]
		if outer.First != 2 || outer.Result != 3 || inner.First != 3 || inner.Result != 3 || !slices.Equal(inner.Inputs, []int{2}) {
			t.Fatal(k.calls)
		}
		a, err := k.Build("", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		b, err := flat.Build("", "", nil)
		if err != nil || a.Implementation != b.Implementation || strings.Contains(a.code, "call") {
			t.Fatal("helper changed code", err)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "nested.s", a.Assembly())
		testutil.Run(t, dir, "as", "nested.s", "-o", "nested.o")
		record, err := Inspect(filepath.Join(dir, "nested.o"))
		if err != nil || !reflect.DeepEqual(k.calls, record.Calls) {
			t.Fatal(err)
		}
	}
	src := `fn gap(x:u32, y:u32) -> u32
   delta = sub.wrap(x,y)
map example(x:u32[n], y:u32[n]) -> unique u32[n]
   delta = gap(x,y)
   back = gap(y,x)
   out = mul.wrap(delta,back)`
	k := mustParse(t, src)
	if k.calls[0].ID != k.calls[1].ID || !slices.Equal(k.graph.Nodes[1].Inputs, []int{1, 0}) {
		t.Fatal(k.calls)
	}
	renamed := mustParse(t, strings.ReplaceAll(src, "gap", "difference"))
	changed := mustParse(t, strings.Replace(src, "sub.wrap", "add.wrap", 1))
	if renamed.ID() != k.ID() || renamed.calls[0].ID != k.calls[0].ID || changed.ID() == k.ID() || changed.calls[0].ID == k.calls[0].ID {
		t.Fatal("unstable identity")
	}
	rust, err := k.Rust()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ImportRust(rust)
	if err != nil || back.ID() != k.ID() {
		t.Fatal("changed arithmetic", err)
	}
}

func TestInvalidFunctions(t *testing.T) {
	fn := "fn f(x:u32) -> u32\n t = mul.wrap(x,x)\n"
	for bad, want := range map[string]string{
		fn:                                  "missing exported",
		fn + fn + source:                    "duplicate function",
		source + "\n" + fn:                  "before the map",
		fn + source + "\nout = f(s,s)":      "expects 1",
		fn + source + "\nout = sub.wrap(s)": "expects 2",
		fn + source + "\nout = f(t)":        "unknown input",
		"fn f(x:u32) -> u32\ny = f(x)\n" + source:                                                        "recursive",
		"fn f(x:u32) -> u32\ny = g(x)\n" + source:                                                        "unknown operation",
		"fn f(x:u32) -> f32\n" + source:                                                                  "types must match",
		"fn f(x:u32,y:u32) -> u32\nu = add.wrap(x,x)\n" + source:                                         "does not contribute",
		fn + strings.NewReplacer("u32", "f32", "add.wrap", "add.float").Replace(source) + "\nout = f(s)": "expects u32",
		fn + source + "\nout = mul.float(s,b)":                                                           "expects f32",
		fn + source + "\n" + source:                                                                      "one exported map",
	} {
		if _, err := Parse(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: expected %q, got %v", bad, want, err)
		}
	}
	var huge strings.Builder
	huge.WriteString("fn f0(a:u32) -> u32\nx = add.wrap(a,a)\n")
	for i := 1; i < 20; i++ {
		fmt.Fprintf(&huge, "fn f%d(a:u32) -> u32\nx = f%d(a)\ny = f%d(x)\n", i, i-1, i-1)
	}
	if _, err := Parse(huge.String() + source); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatal(err)
	}
}

func TestSquaredDifferenceC(t *testing.T) {
	ref, err := filepath.Abs("../../benchmarks/squared_difference/c/check.c")
	if err != nil {
		t.Fatal(err)
	}
	for _, recipe := range []string{"scalar", "sse2-tail"} {
		dir := t.TempDir()
		for _, element := range []string{"u32", "f32"} {
			a, err := squared(t, element).Build(recipe, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			testutil.Write(t, dir, element+".s", a.Assembly())
		}
		testutil.Run(t, dir, "cc", "-O3", "-Wall", "-Wextra", "-Werror", "-ffp-contract=off", ref, "u32.s", "f32.s", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}

func TestRegisterReuse(t *testing.T) {
	src := `fn step(x:u32,y:u32) -> u32
 p = mul.wrap(x,y)
 r = sub.wrap(p,x)
map chain(a:u32[n],b:u32[n]) -> unique u32[n]
x0 = add.wrap(a,b)
`
	for i := 0; i < 32; i++ {
		src += fmt.Sprintf("x%d = step(x%d,b)\n", i+1, i)
	}
	k := mustParse(t, src+"out = xor.bits(x32,x0)")
	for _, recipe := range []string{"scalar", "sse2-tail"} {
		a, err := k.Build(recipe, "", nil)
		if err != nil || strings.Contains(a.code, "%xmm16") {
			t.Fatal(err)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "test.s", a.Assembly())
		testutil.Write(t, dir, "main.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
extern int chain(uint32_t*,size_t,uint32_t*,size_t,uint32_t*,size_t);
int main(void){
 uint32_t a[33],b[33],out[33];
 for(int i=0;i<33;i++){a[i]=UINT32_MAX-i*23;b[i]=i*2+4;}
 assert(!chain(a,33,b,33,out,33));
 for(int i=0;i<33;i++){
   uint32_t x=a[i]+b[i];
   for(int j=0;j<32;j++) x=x*b[i]-x;
   assert(out[i]==(x^(a[i]+b[i])));
 }
}`)
		testutil.Run(t, dir, "cc", "main.c", "test.s", "-o", "test")
		testutil.Run(t, dir, "./test")
	}
}
