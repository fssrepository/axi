package program

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func runsExample(t *testing.T) string {
	t.Helper()
	path := "../../benchmarks/runs/axi/runs.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// Exercise individual passes and combinations up to each new rule bit.
var runRecipes = []string{
	"core-0-runs-1.32", "core-68719476736-runs-1.3.5.15.31.32",
	"core-16777215", "core-16777216", "core-33554431", "core-33554432",
	"core-67108863", "core-134217727", "core-17179869183", "core-34359738367",
	"core-68719476735", "core-68719476736", "core-137438953471", "core-137438953472",
	"core-274877906944", "core-549755813887", "core-549755813888", "core-1099511627776",
	"core-2199056809984", "core-4398046511103", "core-4398046511104", "core-8796093022207",
	"core-8796093022208", "core-17592186044416", "core-35184372088832", "core-70368744177663",
	"core-70368744177664", "core-140737488355327",
}

func TestRunBlocks(t *testing.T) {
	src := runsExample(t) + `
fn main()->i32 {
 var data:[257]i32
 var out:[2]u64
 out[0]=91;out[1]=92
 if longest(data,0,out[:1])!=0 || out[0]!=91 || out[1]!=92 {return 8}
 if longest(data,0,out)!=1 || out[0]!=0 || out[1]!=257 {return 1}
 if longest(data,1,out)!=1 || out[0]!=0 || out[1]!=0 {return 2}
 for i:=u64(0);i<len(data);i++ {
     if i>=57 && i<131 || i>=145 && i<219 {data[i]=2147483647}
 }
 if longest(data,2147483647,out)!=1 || out[0]!=57 || out[1]!=74 {return 3}
 if longest(data,-2147483648,out)!=1 || out[0]!=0 || out[1]!=257 {return 4}
 if longest(data[1:],1,out)!=1 || out[0]!=56 || out[1]!=74 {return 5}
 if longest(data[:64],1,out)!=1 || out[0]!=57 || out[1]!=7 {return 6}
 for i:=u64(0);i<len(data);i++ {data[i]=0}
 for i:=u64(0);i<128;i++ {
    data[i]=1
    if longest(data,1,out)!=1 || out[0]!=i || out[1]!=1 {return 7}
    data[i]=0
 }
 return 0
}
`
	for _, recipe := range append([]string{"core-1048576", "core-2097152", "core-4194304", "core-8388607", "core-8388608"}, runRecipes...) {
		a, err := BuildProgram([]byte(src), recipe, "", nil)
		if err != nil || len(a.Rules) == 0 || (recipe != "core-1048576" && a.Proof().RunGuard == "") {
			t.Fatal(recipe, a.Rules, err)
		}
		alt := strings.Replace(src, "var i: u64 = 0\n    while i < len(values) {", "for i:=u64(0);i<len(values);i++ {", 1)
		alt = strings.Replace(alt, "        i++\n", "", 1)
		for _, text := range []string{src, alt} {
			b, err := BuildProgram([]byte(text), recipe, "", nil)
			if err != nil || len(b.Rules) == 0 || b.Rules[len(b.Rules)-1] != a.Rules[len(a.Rules)-1] {
				t.Fatal(recipe, err, b.Rules)
			}
			for _, cpu := range []string{"", "avx2"} {
				binary := standalone(t, []byte(text), recipe, cpu)
				if canRun(cpu) {
					if err := exec.Command(binary).Run(); err != nil {
						t.Fatal(recipe, cpu, err)
					}
				}
			}
		}
	}
}

func TestRunVariantRequiresExactEffects(t *testing.T) {
	original := runsExample(t)
	for _, change := range [][2]string{
		{"value >= threshold", "value > threshold"},
		{"value >= threshold", "threshold >= value"},
		{"current > best.count", "current >= best.count"},
		{"current++", "current+=2"},
		{"current = 0", "current = 1"},
		{"i + 1 - current", "i + 2 - current"},
		{"current++", "current++;best.start=17"},
		{"return value >= threshold", "var scratch:u64;return value >= threshold"},
	} {
		src := strings.Replace(original, change[0], change[1], 1)
		a, err := BuildProgram([]byte(src), "core-4194304", "", nil)
		if src == original || err != nil || len(a.Rules) != 0 {
			t.Fatal(change, a.Rules, err)
		}
	}
}

func TestRunSeedsAndExitState(t *testing.T) {
	// A nonzero seed can extend a run through the first block. The loop
	// must publish all four locals even when there are no elements.
	for _, tc := range []struct {
		seed, check string
		zero        bool
	}{
		{"", "if out[0]!=0 || out[1]!=0 || out[2]!=0 || out[3]!=0 {return 1}", true},
		{"best.start=2;best.count=3;current=3;i=5", "if out[0]!=2 || out[1]!=3 || out[2]!=3 || out[3]!=5 {return 1}", false},
	} {
		src := strings.Replace(runsExample(t), "while i < len(values)", tc.seed+"\n    while i < len(values)", 1)
		src = strings.Replace(src, "return 1", "result[2]=current;result[3]=i;return 1", 1)
		src += `
fn main()->i32 {
 var data:[139]i32
 var out:[4]u64
 if longest(data[:0],0,out)!=1 {return 2}
 ` + tc.check + `
 if longest(data,0,out)!=1 {return 3}
 if out[0]+out[1]!=139 || out[2]!=out[1] || out[3]!=139 {return 4}
 if out[0]!=` + map[bool]string{true: "0", false: "2"}[tc.zero] + ` {return 5}
 return 0
}`
		for _, recipe := range runRecipes {
			a, err := BuildProgram([]byte(src), recipe, "", nil)
			if err != nil || strings.Contains(a.Code, "xorl %r10d, %r10d") != tc.zero {
				t.Fatal(recipe, tc, err)
			}
			for _, cpu := range []string{"", "avx2"} {
				if canRun(cpu) {
					if err := exec.Command(standalone(t, []byte(src), recipe, cpu)).Run(); err != nil {
						t.Fatal(tc, cpu, err)
					}
				}
			}
		}
	}
}

func TestRunOutputRequiresExactContract(t *testing.T) {
	original := runsExample(t)
	for _, cpu := range []string{"", "avx2"} {
		const recipe = "core-68719476736"
		compile := func(src string) ProgramArtifact {
			t.Helper()
			a, err := BuildProgramForCPU([]byte(src), recipe, "", nil, cpu)
			if err != nil {
				t.Fatal(cpu, err)
			}
			return a
		}
		a := compile(original)
		_, fn, ok := strings.Cut(a.Code, "\nlongest:\n")
		body, _, end := strings.Cut(fn, ".size longest,")
		if !ok || !end || strings.Contains(body, "%rbp") || !slices.Contains(a.Rules, "direct-run-output") {
			t.Fatal(cpu, a.Rules, body)
		}
		for _, change := range [][2]string{
			{"len(result) < 2", "len(result) < 3"},
			{"return 0", "return 2"},
			{"return 1", "return 0"},
			{"result[0] = best.start", "result[0] = best.count"},
			{"result[1]", "result[0]"},
			{"return 1", "result[1]=0;return 1"},
			{"var current: u64 = 0", "var current: u64 = 1"},
			{"var i: u64 = 0", "var i: u64 = 1"},
		} {
			src := strings.Replace(original, change[0], change[1], 1)
			b := compile(src)
			if src == original || slices.Contains(b.Rules, "direct-run-output") || strings.Contains(b.Code, "_reject:") {
				t.Fatal(cpu, change, b.Rules)
			}
		}
	}
}

func TestGeneratedRunPlanEveryLength(t *testing.T) {
	// Move two equal internal runs through every possible checkpoint.
	// An off-by-one during a fused probe would lose a match or a tie.
	src := runsExample(t) + `
fn main()->i32 {
 var data:[128]i32
 var out:[2]u64
 for n:=u64(1);n<=62;n++ {
   data[n]=1
   data[n+64]=1
   if longest(data,1,out)!=1 || out[0]!=1 || out[1]!=n {return 1}
 }
 return 0
}`
	for _, recipe := range []string{"core-0-runs-1.32", "core-68719476736-runs-1.3.5.12.29.32", "core-0-runs-1.2.3.4.5.6.7.8.9.10.11.12.13.14.15.16.17.18.19.20.21.22.23.24.25.26.27.28.29.30.31.32"} {
		for _, cpu := range []string{"", "avx2"} {
			path := standalone(t, []byte(src), recipe, cpu)
			if canRun(cpu) {
				if err := exec.Command(path).Run(); err != nil {
					t.Fatal(recipe, cpu, err)
				}
			}
		}
	}
}
