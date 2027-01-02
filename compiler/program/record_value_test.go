package program

import (
	"os/exec"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const recordFunctions = `program values
type Pair struct { a:u64; b:u64 }
type Point struct { x:f64; y:f64 }
type Sample struct { value:f64; count:u32 }
type Weight struct { count:u64; value:f64 }
type Tiny struct { a:u8; b:u8; c:u8 }
type Packed struct { tag:u32; value:f32; end:u32 }

fn advance(p:Pair, n:u64) -> Pair {
    p.a += n
    p.b += p.a
    return p
}
fn steps(p:Pair) -> Pair { return advance(advance(p, 1), 2) }
fn shift(p:Point, amount:f64) -> Point {
    p.x += amount
    p.y -= amount
    return p
}
fn update(s:Sample, x:f64, n:u32) -> Sample {
    s.value += x
    s.count += n
    return s
}
fn swap(w:Weight) -> Weight {
    var s:Sample
    s.value = w.value
    var adjusted:Sample = update(s, 1.5, 2)
    w.value = adjusted.value
    w.count += u64(adjusted.count)
    return w
}
fn tail(data:[]Tiny) -> Tiny {return data[len(data)-1]}
fn partial(data:[]Packed) -> Packed {return data[0]}
fn saved(p:Pair) -> Pair {
    var a:[owned]Pair
    if !grow(a,1) {return p}
    a[0] = advance(p, 7)
    return a[0]
}
fn once(counter:[mut]u64) -> Pair {
    counter[0]++
    var p:Pair
    p.a = counter[0]
    return p
}
fn check_once(counter:[mut]u64) -> u64 {
    v := advance(once(counter), 3)
    return v.a + once(counter).a
}
`

func TestRecordValues(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-131071"} {
		a, err := BuildProgram([]byte(recordFunctions), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		first := a.Proof().Functions[0]
		if first.RecordResult != "Pair" || len(first.RecordInputs) != 1 || first.RecordInputs[0].Name != "p" {
			t.Fatal(first)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "values.s", a.Assembly())
		testutil.Write(t, dir, "driver.c", `#define _GNU_SOURCE
#include <assert.h>
#include <stdint.h>
#include <sys/mman.h>
#include <unistd.h>
typedef struct { uint64_t a,b; } Pair;
typedef struct { double x,y; } Point;
typedef struct { double value; uint32_t count; } Sample;
typedef struct { uint64_t count; double value; } Weight;
typedef struct { uint8_t a,b,c; } Tiny;
typedef struct { uint32_t tag; float value; uint32_t end; } Packed;
extern Pair steps(Pair), saved(Pair);
extern Point shift(Point,double);
extern Sample update(Sample,double,uint32_t);
extern Weight swap(Weight);
extern Tiny tail(const Tiny*,size_t);
extern Packed partial(const Packed*,size_t);
extern uint64_t check_once(uint64_t*,size_t);
int main(void) {
    for(uint64_t i=0;i<1000;++i){
        Pair p={i,21}, a=steps(p), b=saved(p);
        assert(a.a==i+3 && a.b==25+2*i && b.a==i+7 && b.b==28+i);
        Point point=shift((Point){-1.0,3.0},i);
        assert(point.x==(double)i-1 && point.y==3.0-i);
        Sample s=update((Sample){2.5,4},i,6);
        assert(s.value==i+2.5 && s.count==10);
        Weight w=swap((Weight){i,0.5});
        assert(w.count==i+2 && w.value==2.0);
    }
    uint64_t calls=0;
    assert(check_once(&calls,1)==6 && calls==2);
    size_t page=sysconf(_SC_PAGESIZE);
    char *ptr=mmap(NULL,page*2,PROT_READ|PROT_WRITE,MAP_ANONYMOUS|MAP_PRIVATE,-1,0);
    assert(ptr!=MAP_FAILED && !mprotect(ptr+page,page,PROT_NONE));
    Tiny *last=(Tiny*)(ptr+page-sizeof(Tiny));
    *last=(Tiny){31,15,7};
    Tiny t=tail(last,1);
    assert(t.a==31 && t.b==15 && t.c==7);
    Packed *end=(Packed*)(ptr+page-sizeof(Packed));
    *end=(Packed){10,2.25f,40};
    Packed r=partial(end,1);
    assert(r.tag==10 && r.value==2.25f && r.end==40);
    assert(!munmap(ptr,page*2));
}`)
		testutil.Run(t, dir, "cc", "-O3", "values.s", "driver.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		source := []byte(recordFunctions + `
fn main()->i32 {
    var p:Pair
    p.a=4
    next:=steps(p)
    if p.a!=4 || next.a!=7 || next.b!=12 || saved(next).a!=14 {return 1}
    var point:Point
    if shift(point,2.5).y != -2.5 {return 2}
    var w:Weight
    if swap(w).value != 1.5 {return 3}
    return 0
}`)
		if err := exec.Command(standalone(t, source, recipe, "")).Run(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidRecordValues(t *testing.T) {
	const types = `program invalid
type A struct {x:i32}
type B struct {x:i32}
type Large struct {x:i64; y:i64; z:i64}
fn id(a:A)->A{return a}
`
	for _, bad := range []string{
		"fn f(b:B)->A{return b}",
		"fn f(b:B){id(b)}",
		"fn f(a:A){id(a).x=4}",
		"fn f(a:A)->i32{return id(a)+1}",
		"fn f(a:A){if id(a){return}}",
		"fn f(a:A){var b:B=id(a)}",
		"fn f(a:A)->Large{return a}",
		"fn f(a:Large)->A{return a}",
		"fn f(a:Large){id(a)}",
	} {
		if _, err := BuildProgram([]byte(types+bad), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestNestedRecordLayout(t *testing.T) {
	// At offset 4 the two f32s in Axis span different ABI eightbytes.
	// The following integer shares the second, forcing it into a GPR.
	src := `program nested
type Reading struct { base:f32; point:Axis; count:u32 }
type Axis struct { x:f32; y:f32 }
type Packet struct { flag:u8; reading:Reading; serial:u64 }
fn shift(p:Reading)->Reading {
    p.point.x+=p.base
    p.point.y-=p.base
    p.count++
    return p
}
fn update(items:[mut]Packet,i:u64,p:Reading)->Axis {
    if i<len(items) {
        items[i].reading=shift(p)
        items[i].reading.point.y+=1.0
        return items[i].reading.point
    }
    return p.point
}
fn local(p:Reading)->f32 {return shift(p).point.y}
`
	for _, recipe := range []string{"core-0", "core-33554431"} {
		a, err := BuildProgram([]byte(src), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		layout := a.Records["Packet"]
		if layout.Size != 32 || layout.Alignment != 8 || layout.Fields[1].Offset != 4 || layout.Fields[2].Offset != 24 {
			t.Fatal(layout)
		}
		for _, b := range a.Proof().Functions[1].Bounds {
			if b.Evidence != "static" {
				t.Fatal(b)
			}
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "nested.s", a.Assembly())
		testutil.Write(t, dir, "driver.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
typedef struct {float x,y;} Axis;
typedef struct {float base; Axis point; uint32_t count;} Reading;
typedef struct {uint8_t flag; Reading reading; uint64_t serial;} Packet;
static_assert(sizeof(Packet)==32 && _Alignof(Packet)==8);
static_assert(offsetof(Packet,reading)==4 && offsetof(Packet,serial)==24);
extern Reading shift(Reading);
extern Axis update(Packet*,size_t,uint64_t,Reading);
extern float local(Reading);
int main(void) {
    Reading p={1.5f,{8,12},41};
    Reading q=shift(p);
    assert(q.base==1.5f && q.point.x==9.5f && q.point.y==10.5f && q.count==42);
    assert(local(p)==10.5f);
    Packet a[2]={0};
    a[1].flag=7;
    a[1].serial=UINT64_MAX;
    Axis out=update(a,2,1,p);
    assert(out.x==9.5f && out.y==11.5f && a[1].reading.count==42);
    assert(a[1].flag==7 && a[1].serial==UINT64_MAX && a[0].reading.count==0);
    assert(update(NULL,0,0,p).x==8);
}`)
		testutil.Run(t, dir, "cc", "-O3", "nested.s", "driver.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		main := src + `
fn main()->i32 {
 var a:[2]Packet
 var p:Reading
 p.base=1.5
 p.point.x=8.0
 p.point.y=12.0
 out:=update(a,1,p)
 if out.x!=9.5 || out.y!=11.5 || local(p)!=10.5 || a[1].reading.count!=1 {return 1}
 return 0
}`
		if err := exec.Command(standalone(t, []byte(main), recipe, "")).Run(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidNestedRecords(t *testing.T) {
	for _, bad := range []string{
		"type Bad struct {next:Bad}",
		"type Left struct {a:u64; right:Right};type Right struct {left:Left}",
		"type Bad struct {val:Missing}",
		"type Bad struct {storage:[]u8}",
		"fn write(items:[]Outer){items[0].inside.n++}",
		"fn overwrite(items:[]Outer,x:Inner){items[0].inside=x}",
		"fn copy(o:Outer,x:Similar){o.inside=x}",
		"fn borrow(o:Outer){get(o).inside.n=1}",
	} {
		src := `program bad
type Inner struct {n:u32}
type Similar struct {n:u32}
type Outer struct {inside:Inner}
fn get(o:Outer)->Outer{return o}
` + bad
		if _, err := BuildProgram([]byte(src), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
