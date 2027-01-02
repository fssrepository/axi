package program

import (
	"os/exec"
	"syscall"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const arrayFields = `program arrayfields
type Frame struct {tag:u8; rows:[2]Pair; serial:u64}
type Pair struct {samples:[2]f32; counts:[2]u32}
type Two struct {values:[2]u64}
fn shift(p:Pair)->Pair {p.samples[1]+=p.samples[0]; p.counts[0]++; return p}
fn swap(t:Two)->Two {
 var out:Two
 out.values[0]=t.values[1]
 out.values[1]=t.values[0]
 return out
}
fn add(a:[mut]u32) {a[0]+=7}
fn next(c:[mut]u64)->u64 {c[0]++; return 1}
fn first(a:[]u32)->u32 {return a[0]}
fn update(frames:[mut]Frame,c:[mut]u64,p:Pair)->u32 {
 frames[1].rows[0]=shift(p)
 add(frames[next(c)].rows[0].counts[next(c):])
 return first(frames[1].rows[0].counts[1:])
}
fn copy(dst:[mut]u32,p:Pair,n:u64) {
 for i:=u64(0);i<n;i++ {dst[i]=p.counts[i]}
}
fn frame(a:[]u32)->Frame {var f:Frame; f.rows[1].counts[0]=a[1]; return f}
fn check()->i32 {
 var a:[2]Frame
 var c:[1]u64
 var p:Pair
 p.counts[1]=17
 p.samples[0]=3.5
 if update(a,c,p)!=24 || c[0]!=2 || p.counts[1]!=17 {return 1}
 if a[1].rows[0].samples[1]!=3.5 || shift(p).counts[0]!=1 {return 2}
 if len(a[next(c)].rows)!=2 || c[0]!=3 {return 3}
 var f:Frame=a[1]
 f=frame(f.rows[0].counts)
 if f.rows[1].counts[0]!=24 || f.rows[0].counts[1]!=0 {return 4}
 var dst:[2]u32
 copy(dst,a[1].rows[0],2)
 if dst[1]!=24 || dst[0]!=1 {return 5}
 return 0
}
`

func TestRecordArrayABI(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-134217727"} {
		a, err := BuildProgram([]byte(arrayFields), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		f := a.Records["Frame"]
		if f.Size != 48 || f.Fields[1].Offset != 4 || f.Fields[1].Count != 2 || f.Fields[2].Offset != 40 {
			t.Fatal(f)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "fields.s", a.Assembly())
		testutil.Write(t, dir, "driver.c", `#include <assert.h>
#include <stddef.h>
#include <stdint.h>
typedef struct {float samples[2];uint32_t counts[2];} Pair;
typedef struct {uint8_t tag;Pair rows[2];uint64_t serial;} Frame;
typedef struct {uint64_t values[2];} Two;
static_assert(sizeof(Frame)==48 && offsetof(Frame,rows)==4 && offsetof(Frame,serial)==40);
extern Pair shift(Pair);
extern Two swap(Two);
extern uint32_t update(Frame*,size_t,uint64_t*,size_t,Pair);
extern int32_t check(void);
int main(void) {
 Pair p={{1.5f,4.0f},{9,12}}, q=shift(p);
 assert(q.samples[0]==1.5f && q.samples[1]==5.5f && q.counts[0]==10 && q.counts[1]==12);
 Two t=swap((Two){{3,UINT64_MAX}});
 assert(t.values[0]==UINT64_MAX && t.values[1]==3);
 Frame f[2]={0};
 f[1].serial=UINT64_MAX;
 uint64_t c=0;
 assert(update(f,2,&c,1,p)==19 && c==2);
 assert(f[1].serial==UINT64_MAX && f[1].rows[0].counts[1]==19 && f[1].rows[1].counts[1]==0);
 assert(check()==0);
}`)
		testutil.Run(t, dir, "cc", "-O3", "fields.s", "driver.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		if err := exec.Command(standalone(t, []byte(arrayFields+"fn main()->i32 {return check()}"), recipe, "")).Run(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecordArrayBounds(t *testing.T) {
	src := []byte(`program bounds
type Row struct {a:[256]u8; b:[2]u8}
fn read(r:Row,i:u64,k:u8)->u8 {
 if i<len(r.a) {return r.a[i]+r.a[k]+r.b[i]+r.b[k]}
 return 0
}
fn main()->i32 {var r:Row;return i32(read(r,2,1))}
`)
	a, err := BuildProgram(src, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	bounds := a.Proof().Functions[0].Bounds
	if len(bounds) != 4 || bounds[0].Evidence != "static" || bounds[1].Evidence != "static" || bounds[2].Evidence != "runtime" || bounds[3].Evidence != "runtime" {
		t.Fatal(bounds)
	}
	cmd := exec.Command(standalone(t, src, "core-134217727", ""))
	if err := cmd.Run(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.Sys().(syscall.WaitStatus).Signal() != syscall.SIGILL {
		t.Fatal(err)
	}
}

func TestRejectInvalidRecordArrays(t *testing.T) {
	for _, bad := range []string{
		"type Bad struct {a:[0]u8}", "type Bad struct {a:[owned]u8}", "type Bad struct {a:[]u8}",
		"type Bad struct {a:[8193]u64}", "type Bad struct {a:[2]Bad}",
		"fn bad(p:Pair){p.counts[2]=1}", "fn bad(p:Pair){p.counts++}",
		"fn bad(p:Pair){p.counts=p.counts}", "fn bad(a:[]Pair){a[0].counts[1]++}",
		"fn bad(a:[]Pair){add(a[0].counts)}", "fn bad(p:Pair){add(shift(p).counts)}",
		"fn both(a:[]Pair,b:[mut]u32){};fn bad(a:[mut]Pair){both(a,a[0].counts[:])}",
		"fn bad(a:[mut]Pair,j:u64){var p:Pair;p=a[j];while j>0 && a[j-1].counts>p.counts {a[j]=a[j-1];j--};a[j]=p}",
	} {
		if _, err := BuildProgram([]byte(arrayFields+bad), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
