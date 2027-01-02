package program

import (
	"os/exec"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const stackProgram = `program stackargs
type Big struct { a:u64; b:u64; c:u64 }
type Two struct { a:u64; b:u64 }
type Mixed struct { value:f64; n:u64 }

fn change(x:Big, d:u64) -> Big {
    x.a += d
    x.c += x.a
    return x
}
fn owned(x:Big) -> Big {
    var buf:[owned]Big
    if !grow(buf,1) {return x}
    buf[0]=change(x,7)
    return buf[0]
}
fn combine(a:u64,b:u64,c:u64,d:u64,e:u64, x:Two, last:u64, more:u64)->u64 {
    x.a += last
    return a+b*2+c*3+d*4+e*5+x.a*6+x.b*7+more*8
}
fn spill(a:u64,b:u64,c:u64,d:u64,e:u64, data:[]u64)->u64 {
    return a+b+c+d+e+len(data)+data[1]
}
fn many(a:f64,b:f64,c:f64,d:f64,e:f64,f:f64,g:f64,h:f64,i:f64,m:Mixed,n:u64)->f64 {
    return a+b+c+d+e+f+g+h+i+m.value+f64(m.n+n)
}
fn nested(x:Big, y:Big, n:u64) -> Big {
    var copy:Big=owned(change(x,n))
    copy.b+=y.c
    return copy
}
fn check() -> u64 {
    var t:Two
    t.a=6
    t.b=7
    var m:Mixed
    m.value=10.5
    m.n=11
    var x:Big
    x.a=1
    x.b=2
    x.c=3
    var data:[2]u64
    data[1]=5
    if combine(1,2,3,4,5,t,8,9)!=260 || t.a!=6 {return 1}
    if spill(1,2,3,4,5,data)!=22 {return 2}
    if many(1,2,3,4,5,6,7,8,9,m,12)!=78.5 {return 3}
    result:=nested(x,change(x,2),3)
    if result.a!=11 || result.b!=8 || result.c!=18 || x.a!=1 {return 4}
    if u64(4)+change(x,3).c!=11 {return 5}
    return 0
}
`

func TestStackArguments(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-131071", "core-262143"} {
		a, err := BuildProgram([]byte(stackProgram), recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if a.Functions[0].StackBytes != 24 || a.Functions[2].StackBytes != 24 || a.Functions[3].StackBytes != 8 {
			t.Fatal("incorrect stack layout")
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "check.c", `#include <assert.h>
#include <stdint.h>
typedef uint64_t U;
typedef struct {U a,b,c;} Big;
typedef struct {U a,b;} Two;
typedef struct {double value; U n;} Mixed;
extern Big change(Big,U),nested(Big,Big,U);
extern U combine(U,U,U,U,U,Two,U,U),spill(U,U,U,U,U,const U*,U),check(void);
extern double many(double,double,double,double,double,double,double,double,double,Mixed,U);
int main(void){
    Big x={1,2,3}, y={7,8,9};
    U data[]={3,5};
    assert(check()==0);
    for(U i=0;i<1000;++i){
        Big result=change(x,i);
        assert(result.a==1+i && result.b==2 && result.c==4+i);
        result=nested(x,y,i);
        assert(result.a==8+i && result.b==11 && result.c==12+2*i);
        assert(combine(1,2,3,4,5,(Two){6,7},8,i)==188+8*i);
        assert(spill(1,2,3,4,i,data,2)==17+i);
        assert(many(1,2,3,4,5,6,7,8,9,(Mixed){10.5,11},i)==66.5+i);
    }
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "check.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		bin := standalone(t, []byte(stackProgram+"\nfn main()->i32{return i32(check())}\n"), recipe, "")
		if err := exec.Command(bin).Run(); err != nil {
			t.Fatal(recipe, err)
		}
	}
}
