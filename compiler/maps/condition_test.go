package maps

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const choiceMap = "map choose(a:u32[n], b:u32[n]) -> unique u32[n]\n"

func TestConditionGraph(t *testing.T) {
	for _, bad := range []string{
		"r = lt.u32(a,b,a)", "r = select.u32(a,b)", "r = select.u32(a,b,missing)",
		"r = select.u32(a,b,a,b)", "r = add.wrap(a,b,a)",
	} {
		if _, err := Parse(choiceMap + bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if _, err := Parse(strings.ReplaceAll(choiceMap, "u32", "f32") + "r = lt.u32(a,b)"); err == nil {
		t.Fatal("accepted floating point comparison")
	}
	k := mustParse(t, choiceMap+"c = lt.u32(a,b)\nr = select.u32(c,a,b)")
	if mustParse(t, k.Source()).ID() != k.ID() {
		t.Fatal("lost condition on round trip")
	}
	if k.ID() == mustParse(t, choiceMap+"c = lt.u32(a,b)\nr = select.u32(c,a,a)").ID() {
		t.Fatal("ignored third operand")
	}
	a, err := k.Build("sse2-mask", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	impact, err := a.Impact(1)
	if err != nil || !slices.Equal(impact.Consumers, []int{2, 3}) {
		t.Fatal(impact, err)
	}
	for _, body := range []string{"r = lt.u32(a,b)", "c = lt.u32(a,b)\nr = select.u32(c,c,b)", "c = lt.u32(a,b)\ns = select.u32(c,b,a)\nr = add.wrap(c,s)"} {
		if _, err := mustParse(t, choiceMap+body).Build("sse2-mask", "", nil); err == nil {
			t.Fatal("unsafe mask", body)
		}
	}
}

func TestConditionsAgainstC(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		body, reference string
		mask            bool
	}{
		{"r = lt.u32(a,b)", "x < y", false},
		{"c = lt.u32(a,a)\nr = add.wrap(c,b)", "y", false},
		{"r = select.u32(a,a,b)", "x ? x : y", false},
		{"r = select.u32(a,b,a)", "x ? y : x", false},
		{"c = lt.u32(a,b)\nr = select.u32(c,c,b)", "x < y ? 1u : y", false},
		{"c = lt.u32(a,b)\nu = select.u32(c,a,b)\nv = select.u32(c,b,a)\nr = sub.wrap(v,u)", "x < y ? y - x : x - y", true},
		{"c = lt.u32(a,b)\nd = lt.u32(b,a)\nu = select.u32(c,b,a)\nv = select.u32(d,d,c)\nr = add.wrap(u,v)", "(x < y ? y : x) + (x != y)", false},
		{"c = lt.u32(a,b)\nd = lt.u32(b,a)\nu = select.u32(c,b,a)\nv = select.u32(d,b,a)\nw = add.wrap(u,v)\nr = add.wrap(w,c)", "x+y+(x<y)", true},
	}
	var checks strings.Builder
	args := []string{"-Wall", "-Werror", "test.c", "-o", "check"}
	for i, example := range cases {
		for _, recipe := range []string{"scalar", "sse2-tail", "sse2-mask", "sse2-exact"} {
			if recipe == "sse2-mask" && !example.mask {
				continue
			}
			name := fmt.Sprintf("f%d%s", i, strings.ReplaceAll(recipe, "-", ""))
			src := strings.Replace(choiceMap, "choose", name, 1) + example.body
			if recipe == "sse2-exact" {
				src = strings.ReplaceAll(src, "[n]", "[32]")
			}
			a, err := mustParse(t, src).Build(recipe, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			testutil.Write(t, dir, name+".s", a.Assembly())
			args = append(args, name+".s")
			fmt.Fprintf(&checks, "extern kernel %s; assert(!%s(a,32,b,32,out,32));\n", name, name)
			fmt.Fprintf(&checks, "for(int i=0;i<32;i++){uint32_t x=a[i],y=b[i]; (void)x; assert(out[i]==(%s));}\n", example.reference)
		}
	}
	testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
typedef int kernel(const uint32_t*,size_t,const uint32_t*,size_t,uint32_t*,size_t);
int main(void){
  const uint32_t edges[] = {0, 1, 2, 0x7fffffffu, 0x80000000u, UINT32_MAX};
  uint32_t a[32],b[32],out[32];
  for(int j=0;j<6;j++){
    for(int i=0;i<32;i++){a[i]=edges[i%6]; b[i]=edges[j];}
`+checks.String()+"}}\n")
	testutil.Run(t, dir, "cc", args...)
	testutil.Run(t, dir, "./check")
}

func TestConditionalNegation(t *testing.T) {
	head := choiceMap + "c = lt.u32(a,b)\nu = sub.wrap(b,a)\nv = sub.wrap(a,b)\n"
	for _, tail := range []string{"s = select.u32(c,u,v)\nr = add.wrap(s,u)", "s = select.u32(c,u,v)\nr = add.wrap(s,c)", "s = select.u32(c,u,u)\nr = add.wrap(s,v)"} {
		if _, err := mustParse(t, head+tail).Build("sse2-negate", "", nil); err == nil {
			t.Fatal(tail)
		}
	}
	if _, err := mustParse(t, head+"r = select.u32(c,u,v)").Build("sse2-negate", "", nil); err != nil {
		t.Fatal(err)
	}
}
