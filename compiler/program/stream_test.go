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

func TestViewRules(t *testing.T) {
	const header = `program views
fn pair(a:[]u8,b:[mut]u8){}
fn total(data:[]u64)->u64 {
    var sum:u64
    for i:=u64(0);i<len(data);i++{sum+=data[i]}
    return sum
}
`
	for _, bad := range []string{
		"fn f(a:[]u8) {readBytes(0,a[:])}",
		"fn f(a:[mut]u8) {pair(a[1:],a[:1])}",
		"fn f(a:[]u64) {writeBytes(1,a)}",
		"fn f(a:[]u64) {total(a[0:1:2])}",
		"fn f(a:[]u64) {total(a[i64(0):])}",
		"fn f(a:[]u64) {var b:u64=a[1:]}",
		"fn f(a:[]u8) {writeBytes(1,a)}\nfn write() {}",
	} {
		if _, err := BuildProgram([]byte(header+bad), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	a, err := BuildProgram([]byte(header+`
fn range_sum(data:[]u64, lo:u64, hi:u64) -> u64 {return total(data[lo:hi])}
`), "core-32767", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	testutil.Write(t, dir, "prog.s", a.Assembly())
	testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>
extern uint64_t range_sum(const uint64_t*,size_t,uint64_t,uint64_t);
int main(void){
    uint64_t data[]={4,5,6,7};
    assert(range_sum(data,4,1,3)==11 && range_sum(data,4,4,4)==0);
    assert(range_sum(NULL,0,0,0)==0);
    for (int i=0;i<2;++i){
        pid_t pid=fork();
        assert(pid>=0);
        if (!pid) {range_sum(data,4,2,i?5:1); _exit(0);}
        int status;
        assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
    }
}`)
	testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-o", "check")
	testutil.Run(t, dir, "./check")
}

// Force partial transfers and errors independently of pipe scheduling.
// The linker wraps references in the executable only, leaving libc alone.
const streamFaults = `#include <assert.h>
#include <stdlib.h>
#include <unistd.h>
#include <string.h>
static int mode(char c) {const char *v=getenv("AXI_FAULT"); return v && v[0]==c;}
extern ssize_t __real_read(int,void*,size_t);
extern ssize_t __real_write(int,const void*,size_t);
extern void *__real_realloc(void*,size_t);

extern void __real_free(void*);
static size_t live;
static int allocations;
static void check_cleanup(void){assert(!live);}
void *__wrap_realloc(void *old,size_t bytes) {
    if (!allocations) assert(!atexit(check_cleanup));
    ++allocations;
    if ((allocations==1 && mode('f')) || (allocations==2 && mode('a'))) return NULL;
    if (mode('m') && bytes>65536) return NULL;
    int fresh=!old;
    void *p=__real_realloc(old,bytes);
    if (p && fresh) ++live;
    return p;
}
void *__wrap_malloc(size_t bytes){return __wrap_realloc(NULL,bytes);}
void __wrap_free(void *p){if (p) {assert(live);--live;} __real_free(p);}
ssize_t __wrap_read(int fd,void *buf,size_t n) {
    static int reads;
    if (mode('r') || (mode('e') && reads++)) return -1;
    return __real_read(fd,buf,mode('s') && n>3 ? 3 : n);
}
ssize_t __wrap_write(int fd,const void *buf,size_t n) {
    if (mode('w')) return -1;
    if (mode('z')) return 0;
    return __real_write(fd,buf,mode('s') && n>1 ? 1 : n);
}`

func TestOffsetsCommand(t *testing.T) {
	base := "../../benchmarks/line_index/"
	dir := t.TempDir()
	for _, file := range []string{"cli/main.c"} {
		b, err := os.ReadFile(base + file)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Write(t, dir, filepath.Base(file), string(b))
	}
	testutil.Write(t, dir, "faults.c", streamFaults)
	path := base + "axi/cli.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	var dense strings.Builder
	for i := 0; i < 8193; i++ {
		dense.WriteString(strconv.Itoa(i))
		dense.WriteByte('\n')
	}
	for _, name := range []string{"C", "core-0", "core-32767", "core-32768", "core-49152", "core-131071"} {
		files := []string{"main.c"}
		if name != "C" {
			a, err := BuildProgram(src, name, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(a.Proof().Functions[1].Streams) != 1 || a.Proof().Functions[1].Streams[0] != "read" {
				t.Fatal(a.Proof())
			}
			want := map[string]int{"core-0": 0, "core-32767": 2, "core-32768": 1, "core-49152": 1, "core-131071": 1}
			if strings.Count(a.Code, "call memchr@PLT") != want[name] {
				t.Fatal(name, a.Rules)
			}
			if name == "core-32768" && !strings.Contains(a.Code, "movl $10, %esi\n  call memchr@PLT") {
				t.Fatal("expected only the delimiter search")
			}
			if name == "core-49152" && !strings.Contains(a.Code, "movl $0, %esi\n  call memchr@PLT") {
				t.Fatal("expected only the NUL search")
			}
			testutil.Write(t, dir, "cli.s", a.Assembly())
			files = []string{"cli.s"}
		}
		testutil.Run(t, dir, "cc", append(files, "-O3", "faults.c", "-Wl,--wrap=write,--wrap=read,--wrap=free,--wrap=malloc,--wrap=realloc", "-o", name)...)
		for _, tc := range []struct {
			fault, input, output string
			status               int
		}{
			{"", "", "", 0},
			{"", "one\n\nthree", "0\n4\n5\n", 0},
			{"", "a\r\n\xff\n", "0\n3\n", 0},
			{"", strings.Repeat("x", 4096), "0\n", 0},
			{"", strings.Repeat("x", 65536) + "\ny", "0\n65537\n", 0},
			{"s", strings.Repeat("z", 125) + "\nend", "0\n126\n", 0},
			{"", "ok\n\x00bad", "", 1},
			{"", strings.Repeat("\n", 8193), dense.String(), 0},
			{"m", strings.Repeat("x", 1<<20), "0\n", 0},
			{"e", "\x00", "", 2},
			{"f", "ok\n", "", 1},
			{"a", strings.Repeat("\n", 4097), "", 1},
			{"", strings.Repeat("x", 4095) + "\ny", "0\n4096\n", 0},
			{"", strings.Repeat("x", 4095) + "\n", "0\n", 0},
			{"", strings.Repeat("x", 4096) + "\n\ny", "0\n4097\n4098\n", 0},
			{"", strings.Repeat("ok\n", 4096) + "\x00", "", 1},
			{"s", "ab\n\nxy\nz", "0\n3\n4\n7\n", 0},
			{"r", "ok\n", "", 2},
			{"w", "ok\n", "", 3},
			{"z", "ok\n", "", 3},
		} {
			cmd := exec.Command(filepath.Join(dir, name))
			cmd.Env = append(os.Environ(), "AXI_FAULT="+tc.fault)
			cmd.Stdin = strings.NewReader(tc.input)
			out, err := cmd.CombinedOutput()
			if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.status || !bytes.Equal(out, []byte(tc.output)) {
				t.Fatalf("%s fault %q input length %d: %v, got %q", name, tc.fault, len(tc.input), err, out)
			}
		}
	}
}
