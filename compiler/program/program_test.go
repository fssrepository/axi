package program

import (
	"debug/elf"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func TestRejectInvalidProgram(t *testing.T) {
	for _, src := range []string{
		"fn f(x: u32) -> u64 { return x }",
		"fn f(x: u8) -> u8 { return 256 }",
		"fn f(x: i16) -> i16 { if x { return 1 } }",
		"fn f(a: []u32) { a[0] = 4 }",
		"fn g(a: [mut]u32) {}\nfn f(a: []u32) { g(a) }",
		"fn g(a: []u32, b: [mut]u32) {}\nfn f() { var x: [4]u32; g(x,x) }",
		"fn f() {var a: [4]u32; a[4]=1}",
		"fn f() {var a: [16384]u64}",
		"fn f() {missing()}",
		"fn f() {break}",
		"fn f() {var a: u32; a=2; var a: u32}",
		"fn f(x: u32) {if x {var y: u32}; y=0}",
		"fn f(x: u64) {x = 0.1}",
		"fn f(x: []u64) {var y: i32; f(y)}",
	} {
		if _, err := BuildProgram([]byte("program invalid\n"+src), "", "", nil); err == nil {
			t.Errorf("accepted %q", src)
		}
	}
}

func TestCoreExecution(t *testing.T) {
	src := []byte(`program arithmetic
fn factorial(n: u64) -> u64 {
    if n <= 1 {return 1}
    return n * factorial(n - 1)
}
fn fill(items: [mut]i16) {
    for i := u64(0); i < len(items); i++ {
        if i == 2 {continue}
        if i >= 6 {break}
        items[i] = i16(i) * 3
    }
}
fn sample() -> i64 {
    var a: [8]i16
    fill(a)
    var s: i64 = 0
    var i: u64 = 0
    while i < len(a) {s += i64(a[i]); i++}
    return s
}
fn narrow(x: u8, y: i8) -> i32 {
    x += 3
    y -= 3
    return i32(x) + i32(y)
}
fn bitops(a: u32, b: u32) -> u32 {
    return ((a ^ b) << 3) | ((a & 255) >> 2)
}
fn divrem(a: i32, b: i32) -> i32 {
    return (a/b)*10 + (a%b)
}
fn safe(a: []u32) -> u32 {
    return len(a) == 0 || (a[0] != 0 && 100 / i64(a[0]) > 1)
}
fn get(a: []u32, index: i64) -> u32 {return a[index]}
`)
	for _, recipe := range []string{"core-0", "core-1023"} {
		dir := t.TempDir()
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Run(t, dir, "as", "--64", "prog.s", "-o", "prog.o")
		f, err := elf.Open(filepath.Join(dir, "prog.o"))
		if err != nil {
			t.Fatal(err)
		}
		data, err := f.Section(".axi.aim").Data()
		f.Close()
		var record ProgramArtifact
		if err != nil || json.Unmarshal(data, &record) != nil || record.Implementation != a.Implementation || record.Code != "" {
			t.Fatal("invalid embedded metadata", err)
		}
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>
extern uint64_t factorial(uint64_t);
extern int64_t sample(void);
extern int32_t narrow(uint8_t,int8_t),divrem(int32_t,int32_t);
extern uint32_t bitops(uint32_t,uint32_t),safe(const uint32_t*,uint64_t),get(const uint32_t*,uint64_t,int64_t);
int main(void){
    assert(factorial(10)==3628800);
    assert(sample()==39);
    assert(narrow(255,-128)==127);
    assert(divrem(-19,4)==-43);
    uint32_t x=0x800000f1u,y=42;
    assert(bitops(x,y)==(((x^y)<<3)|((x&255)>>2)));
    uint32_t a[]={0,7};
    assert(safe(0,0)&&!safe(a,1)&&safe(a+1,1));
    for(int i=-1;i<=2;i+=3) {
        pid_t pid=fork();
        assert(pid>=0);
        if(!pid){get(a,2,i); _exit(0);}
        int status;
        assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
    }
}`)
		testutil.Run(t, dir, "cc", "test.c", "prog.o", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}

func TestProgramEvidence(t *testing.T) {
	dir := t.TempDir()
	testutil.Write(t, dir, "helpers.axi", "module helpers\nfn twice(x: i32) -> i32 {return x+x}\n")
	entry := []byte("program test\nimport helpers\nfn inc(a: [mut]i32) {a[0] = twice(a[0])}\n")
	path := filepath.Join(dir, "main.axi")
	src, ok, err := ProgramSource(path, entry)
	if err != nil || !ok {
		t.Fatal(err)
	}
	a, err := BuildProgram(src, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	first := a.Functions[0]
	if !slices.Equal(first.Writes, []string{"a"}) || !slices.Equal(first.Reads, []string{"a"}) || !slices.Equal(first.Calls, []string{"twice"}) {
		t.Fatal(first)
	}
	v := 1.0
	s := aim.Snapshot{Target: a.Target, GraphID: a.GraphID, Scope: "test", Change: "unit test", Trials: []aim.Trial{{Recipe: a.Recipe, Implementation: a.Implementation, Passed: true, Costs: aim.Costs{Execution: &v}}}}
	if _, err = BuildProgram(src, "", s.Scope, &s); err != nil {
		t.Fatal(err)
	}
	if _, err = BuildProgram(src, "", "other", &s); err == nil {
		t.Fatal("wrong scope accepted")
	}
	update := strings.Replace(string(src), "x+x", "x-x", 1)
	if _, err = BuildProgram([]byte(update), "", s.Scope, &s); err == nil {
		t.Fatal("changed module reused evidence")
	}
	if err = os.Symlink(filepath.Join(dir, "helpers.axi"), filepath.Join(dir, "link.axi")); err != nil {
		t.Fatal(err)
	}
	if _, _, err = ProgramSource(path, []byte("program test\nimport link")); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestRecordSlices(t *testing.T) {
	const types = `program layout
type Entry struct { tag: u8; key: i32; flag: u16 }
type Other struct { tag: u8; key: i32; flag: u16 }
fn mutate(a: [mut]Entry) { a[0].key++ }
fn pair(a: []Entry, b: [mut]Entry) {}
`
	for _, bad := range []string{
		"fn f(a: []Entry) { a[0].key = 1 }",
		"fn f(a: []Entry) { a[0] = a[1] }",
		"fn f(a: []Entry) { mutate(a) }",
		"fn f(a: [mut]Entry) { pair(a, a) }",
		"fn f(a: [mut]Entry, b: []Other) { a[0] = b[0] }",
		"fn f(a: [mut]Entry) { a[0] += a[1] }",
		"fn f(a: []Entry) { x := a[0] }",
		"fn f() { var a: [2]Entry; a[2].key = 1 }",
	} {
		if _, err := BuildProgram([]byte(types+bad), "", "", nil); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	src := []byte(types + `
fn transfer(a: [mut]Entry, b: []Entry, i: u64) {
    var scratch: [2]Entry
    var item: Entry
    scratch[1] = b[i]
    item = scratch[1]
    item.key += 1
    a[0] = scratch[0]
    a[1] = item
    a[1].flag += 2
}
fn shorter(x: u64, y: u64) -> u32 { return x < y && y != 0 }
`)
	for _, recipe := range []string{"core-0", "core-32", "core-1023"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		r := a.Records["Entry"]
		if r.Size != 12 || r.Alignment != 4 || r.Fields[1].Offset != 4 || r.Fields[2].Offset != 8 {
			t.Fatal(r)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
typedef struct { uint8_t tag; int32_t key; uint16_t flag; } Entry;
extern void transfer(Entry*, uint64_t, const Entry*, uint64_t, uint64_t);
extern uint32_t shorter(uint64_t, uint64_t);
int main(void) {
    Entry a[2] = {{1,2,3}}, b[2] = {{0}, {255,-5,9}};
    transfer(a, 2, b, 2, 1);
    assert(!a[0].tag && !a[0].key && !a[0].flag);
    assert(a[1].tag==255 && a[1].key==-4 && a[1].flag==11);
    assert(b[1].key==-5 && b[1].flag==9);
    assert(!shorter(3,2) && shorter(2,3));
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-o", "test")
		testutil.Run(t, dir, "./test")
	}
}

func TestRecordShift(t *testing.T) {
	src := `program shift
type Event struct { data: u64; priority: u32; seq: u32 }
fn insert(events: [mut]Event, pos: u64) -> u64 {
    var saved: Event
    saved = events[pos]
    while pos > 0 && events[pos-1].priority < saved.priority {
        events[pos] = events[pos-1]
        pos--
    }
    events[pos] = saved
    return pos + saved.data
}`
	for _, bad := range []string{
		strings.Replace(src, "[mut]", "[]", 1),
		strings.ReplaceAll(src, ".priority", ".missing"),
	} {
		if _, err := BuildProgram([]byte(bad), "core-2047", "", nil); err == nil {
			t.Fatal("invalid shift", bad)
		}
	}
	// The same operations with an extra statement exercise the generic path.
	for _, recipe := range []string{"core-0", "core-1024", "core-2047", "generic"} {
		input, mask := src, recipe
		if recipe == "generic" {
			input, mask = strings.Replace(src, "pos--", "pos--; saved.data += 0", 1), "core-2047"
		}
		a, err := BuildProgram([]byte(input), mask, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(a.Rules, "unroll-record-shift") != (recipe == "core-1024" || recipe == "core-2047") ||
			!slices.Equal(a.Functions[0].Reads, []string{"events"}) || !slices.Equal(a.Functions[0].Writes, []string{"events"}) {
			t.Fatal(recipe, a.Rules, a.Functions[0])
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>
typedef struct { uint64_t data; uint32_t priority, seq; } Event;
extern uint64_t insert(Event*, uint64_t, uint64_t);
int main(void) {
    for (unsigned n=1; n<=17; n++) for (unsigned start=0; start<n; start++) {
        Event a[17];
        for (unsigned i=0; i<n; i++) a[i]=(Event){i+100, i<start ? UINT32_MAX : 0, i};
        a[n-1].priority=UINT32_MAX;
        assert(insert(a,n,n-1)==n-1+100+start);
        for (unsigned i=0; i<n; i++) {
            unsigned id=i<start ? i : i==start ? n-1 : i-1;
            assert(a[i].seq==id && a[i].data==id+100);
            assert(a[i].priority==(i<=start ? UINT32_MAX : 0));
        }
    }
    pid_t pid=fork();
    assert(pid>=0);
    if (!pid) { Event a[2]={{0}}; insert(a,1,1); _exit(0); }
    int status;
    assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-o", "test")
		testutil.Run(t, dir, "./test")
	}
}

func TestBoundsEvidence(t *testing.T) {
	src := []byte(`program bounds
fn load(a: []u32, i:u64) -> u32 {
    if i < len(a) { return a[i] }
    return 17
}
fn different(a: []u32, b:[]u32, i:u64) -> u32 {
    if i < len(a) { return b[i] }
    return a[i]
}
fn changed(a: []u32, i:u64) -> u32 {
    if i < len(a) {
        if i == 0 {i++}
        return a[i]
    }
    return 0
}
fn constant() -> u32 {
    var a:[3]u32
    a[2] = 7
    return a[2]
}
fn sum(a: []u32) -> u32 {
    var total:u32
    for i := u64(0); i < len(a); i++ { total += a[i] }
    return total
}
fn modified(a: []u32, i:u64) -> u32 {
    while i < len(a) { i += 1; return a[i] }
    return 0
}`)
	for _, recipe := range []string{"core-0", "core-8191"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		checks := a.Proof()
		if checks.Equivalence != "unproven" || checks.Validation != nil || len(checks.Assumptions) != 1 {
			t.Fatal(checks)
		}
		for i, want := range [][]string{{"static"}, {"runtime", "runtime"}, {"runtime"}, {"static", "static"}, {"static"}, {"runtime"}} {
			if len(checks.Functions[i].Bounds) != len(want) {
				t.Fatal(checks)
			}
			for j, mode := range want {
				if checks.Functions[i].Bounds[j].Evidence != mode {
					t.Fatal(checks.Functions[i])
				}
			}
		}
		// Exercise both sides of the guard and one mutation that must trap.
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>
extern uint32_t load(const uint32_t*,uint64_t,uint64_t);
extern uint32_t changed(const uint32_t*,uint64_t,uint64_t);
extern uint32_t constant(void);
extern uint32_t sum(const uint32_t*,uint64_t);
int main(void) {
    uint32_t x[2]={42,13};
    assert(load(x,1,0)==42 && load(NULL,0,0)==17 && load(x,2,UINT64_MAX)==17);
    assert(sum(NULL,0)==0 && sum(x,2)==55);
    assert(constant()==7 && changed(x,2,0)==13);
    pid_t pid=fork();
    assert(pid>=0);
    if (!pid) {changed(x,1,0); _exit(0);}
    int status;
    assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-o", "test")
		testutil.Run(t, dir, "./test")
	}
}
