package program

import (
	"os"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func TestBufferRestrictions(t *testing.T) {
	for _, src := range []string{
		"fn f(b: [owned]u8) {}",
		"fn f(b: [mut]u8) {if grow(b,1) {return}}",
		"fn f() {var b:[1]u8; if grow(b,2) {return}}",
		"fn f() {var b:[owned]u32 = 1}",
		"fn f() {var b:[owned]u32; grow(b,1)}",
		"fn f() {var b:[owned]u32; b[0]=grow(b,2)}",
		"fn f() {var b:[owned]u32; if grow(b,i64(2)) {return}}",
		"fn f() {var b:[owned]u32; var c:[owned]u32; b=c}",
		"fn f() -> u32 {var b:[owned]u32; return b}",
		"fn f() {var b:[owned]u8; g(b,b)}\nfn g(a: []u8, b:[mut]u8) {}",
		"fn f() {var b:[owned]u8; g(b,grow(b,2))}\nfn g(a: []u8, b:u32) {}",
		"fn f() {var b:[owned]u8}\nfn free() {}",
		"fn f() {var b:[owned]u8}\nfn realloc() {}",
	} {
		if _, err := BuildProgram([]byte("program bad\n"+src), "", "", nil); err == nil {
			t.Errorf("accepted %s", src)
		}
	}
}

func TestOwnedBuffers(t *testing.T) {
	src := []byte(`program buffers
type Row struct { flag: u8; value: u64 }
fn set(a:[mut]Row) { a[0].value=37 }
fn readrow(a:[]Row) -> u64 { return a[0].value }
fn probe(n:u64) -> u64 {
 var a:[owned]Row
 if len(a)!=0 {return 1}
 if !grow(a,0) {return 2}
 if !grow(a,2) {return 3}
 set(a)
 if !grow(a,1) {return 4}
 if grow(a,n) {
    if len(a)!=n || a[n-1].flag!=0 || a[n-1].value!=0 {return 5}
    return readrow(a)+n
 }
 if len(a)!=2 {return 6}
 return readrow(a)
}
fn nested() -> f64 {
 var outer:[owned]f64
 if !grow(outer,1) {return 0.0}
 outer[0]=4.5
 for i:=u64(0); i<5; i++ {
   var inner:[owned]u8
   if !grow(inner,11) {return 0.0}
   if i==0 {continue}
   if i==2 {break}
   inner[5]=77
 }
 return outer[0]
}
fn implicit_exit() {
 var a:[owned]u8
 if grow(a,3) {a[2]=1}
}
fn trap() -> u8 {
 var a:[owned]u8
 if !grow(a,2) {return 1}
 return a[2]
}`)
	for _, recipe := range []string{"core-0", "core-16383"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		proof := a.Proof()
		if len(proof.Functions[2].Buffers) != 1 || proof.Functions[2].Buffers[0].Stride != 16 || len(proof.Functions[3].Buffers) != 2 || !strings.Contains(strings.Join(proof.Assumptions, " "), "realloc") {
			t.Fatal(proof)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <stdlib.h>
#include <sys/wait.h>
#include <signal.h>
#include <unistd.h>
extern uint64_t probe(uint64_t);
extern double nested(void);
extern void implicit_exit(void);
extern uint8_t trap(void);
void *__real_realloc(void *,size_t);
void __real_free(void *);
static unsigned calls, fail, live;
void *__wrap_realloc(void *old,size_t bytes) {
  assert(bytes>0);
  if (++calls==fail) return NULL;
  int fresh=!old;
  void *p=__real_realloc(old,bytes);
  assert(p);
  live+=fresh;
  return p;
}
void __wrap_free(void *p) {
  if (p) {assert(live);--live;}
  __real_free(p);
}
int main(void) {
  fail=1;
  assert(probe(9)==3 && !live && calls==1);
  calls=0; fail=2;
  assert(probe(9)==37 && !live && calls==2);
  calls=fail=0;
  assert(probe(UINT64_MAX)==37 && !live && calls==1);
  assert(probe(9)==46 && !live && calls==3);
  assert(nested()==4.5 && !live && calls==7);
  fail=calls+2;
  assert(nested()==0 && !live);
  implicit_exit();
  assert(!live);
  pid_t pid=fork();
  assert(pid>=0);
  if (!pid) {trap(); _exit(0);}
  int status;
  assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-Wl,--wrap=realloc,--wrap=free", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}

func TestSearchAndPrefixCopy(t *testing.T) {
	src := []byte(`program sequences
fn locate(data: []u8, from:u64) -> u64 {
    while from < len(data) && data[from] != 255 { from++ }
    return from
}
fn transfer(src:[]u32, dst:[mut]u32, n:u64) {
    for i:=u64(0); i<n; i++ { dst[i]=src[i] }
}
fn count_effects(text:[]u8) -> u64 {
    var count:u64
    var i:u64
    while i < len(text) && text[i] != 255 { count++; i++ }
    return count
}`)
	for _, recipe := range []string{"core-0", "core-32767"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(a.Code, "rep movsb") || strings.Count(a.Code, "call memchr@PLT") != map[string]int{"core-0": 0, "core-32767": 1}[recipe] {
			t.Fatal(a.Code)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#define _GNU_SOURCE
#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/mman.h>
#include <sys/wait.h>
#include <unistd.h>
extern uint64_t locate(const uint8_t*,size_t,uint64_t);
extern uint64_t count_effects(const uint8_t*,size_t);
extern void transfer(const uint32_t*,size_t,uint32_t*,size_t,size_t);
int main(void){
    const uint8_t data[]={0,255,1,2,255,3};
    assert(locate(NULL,0,0)==0 && locate(data,6,UINT64_MAX)==UINT64_MAX);
    assert(locate(data,6,0)==1 && locate(data,6,1)==1 && locate(data,6,2)==4);
    assert(locate(data,6,5)==6 && count_effects(data,6)==1);
    uint32_t src[]={42,18,9};
    uint32_t *dst=mmap(NULL,12,PROT_WRITE|PROT_READ,MAP_ANONYMOUS|MAP_SHARED,-1,0);
    assert(dst!=MAP_FAILED);
    transfer(NULL,0,NULL,0,0);
    transfer(src,3,dst,3,1);
    assert(dst[0]==42 && dst[1]==0);
    for (int i=0;i<2;++i){
        dst[0]=dst[1]=0;
        pid_t pid=fork();
        assert(pid>=0);
        if (!pid) {transfer(src,2+i,dst,3-i,3); _exit(0);}
        int status;
        assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
        assert(dst[0]==42 && dst[1]==18 && dst[2]==0);
    }
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "test.c", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}

func TestLineIndexAllocationFailures(t *testing.T) {
	const base = "../../benchmarks/line_index/"
	path := base + "axi/lines.axi"
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	src, _, err := ProgramSource(path, raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, recipe := range []string{"core-0", "core-32767", "core-65536", "core-131071"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		for _, name := range []string{"lines.c", "packed.c"} {
			c, err := os.ReadFile(base + "c/" + name)
			if err != nil {
				t.Fatal(err)
			}
			testutil.Write(t, dir, name, string(c))
		}
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
typedef uint64_t scan(const unsigned char*,size_t,uint64_t*,size_t);
extern scan line_index,reference,packed;
void *__real_realloc(void *,size_t);
void __real_free(void *);
static unsigned calls, fail, live;
void *__wrap_realloc(void *old,size_t bytes) {
    if (++calls==fail) return NULL;
    if (!old) ++live;
    return __real_realloc(old,bytes);
}
void __wrap_free(void *p) {
    if (p) {assert(live);--live;}
    __real_free(p);
}
int main(void) {
    unsigned char input[65];
    memset(input,'\n',65);
    scan *programs[]={reference,packed,line_index};
    for (int i=0;i<3;++i) for (fail=1;fail<=5;++fail) {
        uint64_t out[65]={0};
        calls=0;
        assert(programs[i](input,65,out,65)==UINT64_MAX);
        assert(calls==fail && !live);
        for (size_t j=0;j<65;++j) assert(out[j]==0);
    }
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "lines.c", "packed.c", "test.c", "-Wl,--wrap=realloc,--wrap=free", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}
