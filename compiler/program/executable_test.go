package program

import (
	"bytes"
	"debug/elf"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
)

func standalone(t *testing.T, src []byte, recipe, cpu string) string {
	t.Helper()
	bin, err := Executable(src, recipe, cpu)
	if err != nil {
		t.Fatal(err)
	}
	f, err := elf.NewFile(bytes.NewReader(bin))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != elf.EM_X86_64 || f.Entry != f.Section(".text").Addr {
		t.Fatal("wrong target or entry")
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC || p.Flags&elf.PF_W != 0 && p.Flags&elf.PF_X != 0 {
			t.Fatal(p.ProgHeader)
		}
	}
	file := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(file, bin, 0755); err != nil {
		t.Fatal(err)
	}
	raw, err := aim.ReadAIM(file)
	var a ProgramArtifact
	if err != nil || json.Unmarshal(raw, &a) != nil || a.Runtime == "" || a.CodeBytes != f.Section(".text").Size || strings.Contains(strings.Join(a.Proof().Assumptions, " "), "Link ") {
		t.Fatal(err, string(raw))
	}
	return file
}

func TestStandalone(t *testing.T) {
	t.Setenv("PATH", "")
	path := "../../benchmarks/line_index/axi/cli.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ recipe, cpu string }{{"core-0", ""}, {"core-131071", ""}, {"core-81920", "avx2"}} {
		file := standalone(t, src, tc.recipe, tc.cpu)
		if !canRun(tc.cpu) {
			continue
		}
		for _, test := range []struct {
			input, out string
			status     int
		}{
			{"", "", 0}, {"one\n\nthree", "0\n4\n5\n", 0}, {strings.Repeat("x", 70000) + "\ny", "0\n70001\n", 0},
			{"bad\x00data", "", 1},
		} {
			cmd := exec.Command(file)
			cmd.Stdin = strings.NewReader(test.input)
			data, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != test.status || string(data) != test.out {
				t.Fatal(tc, err, string(data))
			}
		}
	}
	for _, bad := range []string{"fn foo() {}", "fn main() {}", "fn main(n:i32)->i32{return n}"} {
		if _, err := Executable([]byte("program entry\n"+bad), "", ""); err == nil {
			t.Fatal(bad)
		}
	}
}

func canRun(cpu string) bool {
	if cpu == "" {
		return true
	}
	flags, _ := os.ReadFile("/proc/cpuinfo")
	return bytes.Contains(flags, []byte(" avx2 "))
}

func TestStandalonePrograms(t *testing.T) {
	for _, tc := range []struct{ source, body string }{
		{"filter/axi/filter", `var a:[256]f32
 for i:=u64(0);i<len(a);i++{a[i]=1.5}
 if above(a,0.125)!=384.0{return 1}`},
		{"runs/axi/runs", `var input:[4]i32
 input[1]=7
 input[2]=9
 var out:[2]u64
 if longest(input,1,out)!=1 || out[0]!=1 || out[1]!=2 {return 1}`},
		{"record_sort/axi/sort", `var rows:[16]Row
 for i:=u64(0);i<16;i++ {rows[i].key=i32(u64(15)-i)}
 stable_sort(rows)
 for i:=u64(0);i<16;i++ {if rows[i].key!=i32(i){return 1}}`},
	} {
		path := "../../benchmarks/" + tc.source + ".axi"
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		src, _, err := ProgramSource(path, raw)
		if err != nil {
			t.Fatal(err)
		}
		src = append(src, []byte("\nfn main()->i32 {\n"+tc.body+"\nreturn 0\n}")...)
		for _, conf := range []struct{ recipe, cpu string }{{"core-0", ""}, {"core-131071", ""}, {"core-131071", "avx2"}, {"core-8192", "avx2"}} {
			file := standalone(t, src, conf.recipe, conf.cpu)
			if canRun(conf.cpu) {
				if err := exec.Command(file).Run(); err != nil {
					t.Fatal(tc.source, conf, err)
				}
			}
		}
	}
}

func TestCommonGrowth(t *testing.T) {
	src := []byte(`program growth
 fn main()->i32 {
 var a:[owned]u64
 if !grow(a,2) {return 1}
 a[1]=42
 if !grow(a,50) {return 2}
 if !grow(a,5000) {return 3}
 if grow(a,1152921504606846975) {return 4}
 if a[1]!=42 || a[49]!=0 || a[4999]!=0 || len(a)!=5000 {return 5}
 var b:[1]u8
 if readBytes(-1,b)!=-1 || writeBytes(-1,b)!=-1{return 6}
 return 0
 }`)
	if err := exec.Command(standalone(t, src, "", "")).Run(); err != nil {
		t.Fatal(err)
	}
}
