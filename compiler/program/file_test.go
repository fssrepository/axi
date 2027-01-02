package program

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const fileExercise = `program filetest
fn cycle(path: []u8) -> i32 {
    var f: File
    var b: [3]u8
    if closeFile(f) != -9 || readBytes(f,b) != -9 {return 1}
    if createFile(f,path) != 0 {return 2}
    if openRead(f,path) != -16 {return 3}
    b[1]=65
    b[2]=66
    if writeBytes(f,b[1:]) != 2 || closeFile(f) != 0 {return 4}
    if closeFile(f) != -9 || createFile(f,path) != -17 {return 5}
    if openRead(f,path) != 0 || writeBytes(f,b) != -9 {return 6}
    if readBytes(f,b) != 2 || b[0]!=65 || b[1]!=66 {return 7}
    if readBytes(f,b) != 0 {return 8}
    return 0
}
fn repeat(path: []u8) -> i32 {
    for i:=u64(0); i<100; i++ {
        var f: File
        var tmp: [owned]u8
        if !grow(tmp,3) {return 9}
        if openRead(f,path) != 0 {return 10}
        if i<99 {continue}
        break
    }
    return 0
}
`

func TestFileCleanup(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-1048575"} {
		a, err := BuildProgram([]byte(fileExercise), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if f := a.Proof().Functions[0]; len(f.Files) != 1 || f.Files[0].Name != "f" || len(f.FileOps) != 5 {
			t.Fatal(f)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <fcntl.h>
#include <stdint.h>
#include <unistd.h>
extern int32_t cycle(const uint8_t*,size_t),repeat(const uint8_t*,size_t);
int main(void){
    const uint8_t path[]={'t'};
    close(0);
    assert(cycle(path,1)==0 && repeat(path,1)==0);
    int fd=open("t", O_RDONLY);
    assert(fd==0);
    char bytes[3];
    assert(read(fd,bytes,3)==2 && bytes[0]=='A' && bytes[1]=='B');
    assert(!close(fd));
}`)
		testutil.Run(t, dir, "cc", "prog.s", "test.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		bin := standalone(t, []byte(fileExercise+`
fn main()->i32 {
 var p:[1]u8
 p[0]=116
 status:=cycle(p)
 if status!=0 {return status}
 return repeat(p)
}
`), recipe, "")
		cmd := exec.Command(bin)
		cmd.Dir = t.TempDir()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", recipe, err, out)
		}
		if data, err := os.ReadFile(filepath.Join(cmd.Dir, "t")); err != nil || string(data) != "AB" {
			t.Fatal(err, data)
		}
	}
}

func TestFileDiagnostics(t *testing.T) {
	for _, bad := range []string{
		"f=0", "copy:=f", "var g:File=f", "var g:[2]File", "closeFile(f)", "openRead(f,path)",
		"createFile(f,path)", "n:=openRead(0,path)", "n:=readBytes(f,path)", "n:=writeBytes(f,f)",
		"n:=closeFile(f,path)", "n:=i32(f)", "n:=openRead(f,0)", "n:=len(f)", "if grow(f,1) {}",
	} {
		if _, err := BuildProgram([]byte("program bad\nfn foo(path:[]u8){var f:File;"+bad+"}"), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestFileCount(t *testing.T) {
	path := "../../benchmarks/file_count/axi/cli.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, recipe := range []string{"core-0", "core-262144", "core-524288", "core-1048575"} {
		bin := standalone(t, src, recipe, "")
		run := func(path string, exit int, expected string) {
			t.Helper()
			cmd := exec.Command(bin)
			cmd.Dir = dir
			cmd.Stdin = strings.NewReader(path)
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != exit || string(out) != expected {
				t.Fatalf("%s path length %d: %v %q expected %d %q", recipe, len(path), err, out, exit, expected)
			}
		}
		run("", 2, "")
		run("missing", 2, "")
		run(".", 21, "")
		run(strings.Repeat("x", 4096), 36, "")
		const name = "a path\nwith a newline"
		for _, n := range []int{0, 1, 15, 16, 17, 63, 64, 65, 2047, 2048, 2049, 4095, 16383, 16384, 16385, 65539} {
			payload := bytes.Repeat([]byte{'\n'}, n)
			if err := os.WriteFile(filepath.Join(dir, name), payload, 0600); err != nil {
				t.Fatal(err)
			}
			run(name, 0, strconv.Itoa(n)+"\n")
		}
		run(name+"\x00tail", 22, "")
	}
}

func TestByteCountGuard(t *testing.T) {
	const src = `program count
fn check(data:[]u8) -> u64 {
    var count:u64
    var i:u64
    while i<len(data) {
        if data[i]==255 { count++ }
        i++
    }
    return count*65536+i
}
`
	for _, recipe := range []string{"core-0", "core-262144", "core-524288", "core-1048575"} {
		a, err := BuildProgram([]byte(src), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if (a.Proof().CountGuard != "") != (recipe == "core-524288" || recipe == "core-1048575") {
			t.Fatal(a.Proof())
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "check.c", `#define _GNU_SOURCE
#include <assert.h>
#include <stdint.h>
#include <sys/mman.h>
#include <unistd.h>
extern uint64_t check(const uint8_t *, size_t);
int main(void) {
    size_t page = (size_t)sysconf(_SC_PAGESIZE);
    uint8_t *p = mmap(NULL, 3 * page, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    assert(p != MAP_FAILED);
    uint8_t *end = p + 2 * page;
    assert(!mprotect(end, page, PROT_NONE));
    assert(check(NULL, 0) == 0);
    size_t total = 0;
    for (size_t n = 1; n <= 2 * page; ++n) {
        end[-(long)n] = n % 17 ? 255 : 0;
        total += n % 17 != 0;
        assert(check(end-n, n) == total*65536+n);
    }
    assert(!munmap(p, 3 * page));
}`)
		testutil.Run(t, dir, "cc", "prog.s", "check.c", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}
