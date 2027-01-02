package program

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const composition = `program composition
fn prefix(x:[]u8)->u64 { return size(x[:other(x)]) }
fn suffix(x:[]u8)->u64 { return size(x[forward(x):]) }
fn other(a:[]u8)->u64 { return len(a)-forward(a) }
fn forward(b:[]u8)->u64 { return zeros(b) }
fn size(x:[]u8)->u64 {return len(x)}
fn zeros(data:[]u8)->u64 {
    var count:u64
    var i:u64
    while i<len(data) {
        if data[i]==0 {count++}
        i++
    }
    return count
}
fn main()->i32 {
 var data:[2053]u8
 if prefix(data)!=0 || suffix(data)!=0 {return 1}
 data[2048]=1
 if prefix(data)!=1 || suffix(data)!=1 {return 2}
 if prefix(data[:0])!=0 || suffix(data[:0])!=0 {return 3}
 return 0
}
`

func TestLengthComposition(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-262144", "core-524288", "core-1048575"} {
		a, err := BuildProgram([]byte(composition), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		f := a.Proof().Functions
		if f[0].Bounds[0].From != "other" || f[1].Bounds[0].From != "forward" ||
			f[2].ResultBound.Rule != "remaining/v1" || f[2].ResultBound.From != "forward" ||
			f[3].ResultBound.From != "zeros" || f[4].ResultBound.Rule != "length/v1" ||
			*f[5].ResultBound.Match != 0 || f[5].ResultBound.Postcondition != "0 <= result <= len(data)" {
			t.Fatal(f)
		}
		if strings.Contains(strings.Split(a.Code, ".globl other")[0], "  ja ") {
			t.Fatal("unnecessary view guard")
		}
		bin := standalone(t, []byte(composition), recipe, "")
		if err := exec.Command(bin).Run(); err != nil {
			t.Fatal(recipe, err)
		}
	}
}

func TestLengthInvalidation(t *testing.T) {
	for _, change := range [][2]string{
		{"count++", "count+=2"},
		{"var count:u64", "var count:u64=1"},
		{"return count", "return count+1"},
		{"if data[i]==0 {count++}", "if data[i]==0 {count++};count++"},
		{"return zeros(b)", "return forward(b)"},
		{"return zeros(b)", "return other(b)"},
	} {
		src := strings.Replace(composition, change[0], change[1], 1)
		a, err := BuildProgram([]byte(src), "core-1048575", "", nil)
		if err != nil {
			t.Fatal(change, err)
		}
		for _, f := range a.Proof().Functions[:2] {
			if f.Bounds[0].Evidence != "runtime" || f.Bounds[0].From != "" {
				t.Fatal(change, f)
			}
		}
		if !strings.Contains(strings.Split(a.Code, ".globl other")[0], "  ja ") {
			t.Fatal("guard removed", change)
		}
	}
}

func TestLengthBoundary(t *testing.T) {
	for _, src := range []string{
		"fn check(x:[]u8,y:[]u8)->u64 {return size(x[:zeros(y)])}",
		"fn check(x:[]u8)->u64 {return size(x[1:zeros(x)])}",
		"fn check(x:[]u8)->u64 {return size(x[:zeros(x)+1])}",
		"fn check(x:[]u8)->u8 {return x[zeros(x)]}",
		"fn check(x:[]u8,cb:fn([]u8)->u64)->u64 {return size(x[:cb(x)])}",
	} {
		a, err := BuildProgram([]byte(composition+src), "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		f := a.Functions[len(a.Functions)-1]
		if len(f.Bounds) != 1 || f.Bounds[0].Evidence != "runtime" {
			t.Fatal(src, f)
		}
	}
}

// A changed imported function can invalidate the parent's proof without
// changing either signature. The rebuilt executable must trap on the bad view.
func TestChangedImportRestoresGuard(t *testing.T) {
	dir := t.TempDir()
	entry := filepath.Join(dir, "main.axi")
	raw := []byte(`program app
import measure
fn size(a:[]u8)->u64 {return len(a)}
fn main()->i32 {
 var a:[4]u8
 return i32(size(a[:measure(a)]))-4
}
`)
	previous := ""
	for _, body := range []string{"len(x)", "len(x)+1"} {
		if err := os.WriteFile(filepath.Join(dir, "measure.axi"), []byte("module measure\nfn measure(x:[]u8)->u64 {return "+body+"}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		src, _, err := ProgramSource(entry, raw)
		if err != nil {
			t.Fatal(err)
		}
		a, err := BuildProgram(src, "", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if a.GraphID == previous {
			t.Fatal("stale source identity")
		}
		previous = a.GraphID
		cmd := exec.Command(standalone(t, src, "core-1048575", ""))
		err = cmd.Run()
		guard := a.Proof().Functions[1].Bounds[0]
		if body == "len(x)" {
			if err != nil || guard.From != "measure" {
				t.Fatal(err, guard)
			}
		} else if err == nil || cmd.ProcessState == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGILL || guard.Evidence != "runtime" {
			t.Fatal(err, guard)
		}
	}
}

func TestEquivalentCountLoops(t *testing.T) {
	const original = "var i:u64\n    while i<len(data) {\n        if data[i]==0 {count++}\n        i++\n    }"
	for _, recipe := range []string{"core-0", "core-262144", "core-524288", "core-1048575"} {
		base, err := BuildProgram([]byte(composition), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, header := range []string{"for i:=u64(0);i<len(data);i++", "var i:u64; for ;i<len(data);i++"} {
			src := strings.Replace(composition, original, header+" { if data[i]==0 {count++} }", 1)
			a, err := BuildProgram([]byte(src), recipe, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if src == composition || a.GraphID == base.GraphID || a.Code != base.Code || a.Functions[0].Bounds[0].From != "other" || a.Functions[5].ResultBound == nil {
				t.Fatal(recipe, header, a.Proof())
			}
			bin := standalone(t, []byte(src), recipe, "")
			if err := exec.Command(bin).Run(); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, header := range []string{"for i:=u64(1);i<len(data);i++", "for i:=u64(0);i<len(data);i+=2", "for i:=u64(0);i<=len(data);i++"} {
		src := strings.Replace(composition, original, header+" {if data[i]==0 {count++}}", 1)
		a, err := BuildProgram([]byte(src), "", "", nil)
		if err != nil || a.Functions[5].ResultBound != nil || a.Functions[0].Bounds[0].From != "" {
			t.Fatal(header, err)
		}
	}
	bad := strings.Replace(composition, original, "for i:=u64(0);i<len(data);i++ {if data[i]==0 {count++}};count+=i", 1)
	if _, err := BuildProgram([]byte(bad), "", "", nil); err == nil {
		t.Fatal("loop-local index escaped")
	}
}

func TestEarlyLengthExit(t *testing.T) {
	src := []byte(`program exits
fn write(a:[mut]u64,b:[]u64)->u64 {
    if len(a)<2 {return 0}
    a[0]=1
    a[1]=b[1]
    return a[2]
}
fn skipped(a:[]u64,flag:u32)->u64 {
    if flag {if len(a)<3 {return 0}}
    return a[2]
}
fn falls(a:[]u64)->u64 {
    if len(a)<2 {if len(a)==0 {return 7}}
    return a[1]
}
fn late(a:[]u64,i:u64)->u64 {
    while i<len(a) {i++;x:=a[i];i++}
    return 0
}`)
	a, err := BuildProgram(src, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][]string{{"static", "static", "runtime", "runtime"}, {"runtime"}, {"runtime"}, {"runtime"}} {
		bounds := a.Proof().Functions[i].Bounds
		if len(bounds) != len(want) {
			t.Fatal(bounds)
		}
		for j, w := range want {
			if bounds[j].Evidence != w {
				t.Fatal(i, j, bounds)
			}
		}
	}
	for _, recipe := range []string{"core-0", "core-8388607"} {
		a, err = BuildProgram([]byte(runsExample(t)), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		bounds := a.Proof().Functions[0].Bounds
		if len(bounds) != 3 {
			t.Fatal(bounds)
		}
		for _, b := range bounds {
			if b.Evidence != "static" {
				t.Fatal(b)
			}
		}
		if strings.Contains(a.Code, "jae .Lcore2\n") {
			t.Fatal("unnecessary trap branch")
		}
	}
}
