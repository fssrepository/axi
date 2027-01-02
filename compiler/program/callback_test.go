package program

import (
	"os"
	"os/exec"
	"slices"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const callbacks = `
fn post(t:Totals,v:i32)->Totals {
    if v>=0 {t.amounts.credits+=u64(v)} else {t.amounts.debits+=u64(-i64(v))}
    t.entries++
    return t
}
fn forward(x:[]i32, state:Totals, accept:fn(Totals,i32)->Totals)->Totals {
    return tally(x,state,accept)
}
fn run(x:[]i32)->Totals {
    var start:Totals
    return forward(x,start,post)
}
fn narrow(action:fn()->i8)->i64 {return i64(action())}
fn scale(x:f64)->f64{return x*3.0}
fn via(x:f64,action:fn(f64)->f64)->f64 {return action(x)+0.25}
fn writeOne(a:[mut]u64){a[0]=42}
fn fill(a:[mut]u64,writer:fn([mut]u64)){writer(a)}
fn invoke(a:u64,b:u64,c:u64,d:u64,e:u64,f:u64,cb:fn(f64)->f64)->f64 {
    return cb(f64(a+b+c+d+e+f))
}
fn example()->i32 {
    var x:[4]i32
    x[0]=2
    x[1]=-14
    x[2]=5
    x[3]=-1
    t:=run(x)
    if t.amounts.credits!=7 || t.amounts.debits!=15 || t.entries!=4 {return 1}
    if via(1.25,scale)!=4.0 {return 2}
    var a:[1]u64
    fill(a,writeOne)
    if a[0]!=42 {return 3}
    if invoke(1,2,3,4,5,6,scale)!=63.0 {return 4}
    return 0
}
`

func TestCallbacks(t *testing.T) {
	raw, err := os.ReadFile("../../benchmarks/ledger/axi/ledger.axi")
	if err != nil {
		t.Fatal(err)
	}
	src := append(raw, callbacks...)
	for _, recipe := range []string{"core-0", "core-131071", "core-262143"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(a.Functions[0].Indirect, []string{"update"}) || !slices.Equal(a.Functions[3].References, []string{"post"}) ||
			len(a.Proof().Functions[0].Callbacks) != 1 {
			t.Fatal(a.Proof())
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "check.c", `#include <assert.h>
#include <stdint.h>
#include <signal.h>
#include <sys/wait.h>
#include <unistd.h>
typedef struct { uint64_t credits, debits; } Amounts;
typedef struct { Amounts amounts; uint64_t entries; } Totals;
typedef Totals update(Totals,int32_t);
extern Totals forward(const int32_t*,size_t,Totals,update*);
extern double via(double,double(*)(double));
extern int32_t example(void);
extern int64_t narrow(int8_t (*)(void));
static int8_t negative(void){return -120;}
static unsigned calls;
static Totals count(Totals t,int32_t v) {
    t.amounts.credits+=(uint32_t)v;
    t.entries+=++calls;
    return t;
}
static double twice(double x){return x*2.0;}
int main(void){
    assert(example()==0);
    assert(narrow(negative)==-120);
    int32_t x[]={1,2,3};
    Totals initial={{20,30},40};
    Totals y=forward(x,3,initial,count);
    assert(y.amounts.credits==26 && y.amounts.debits==30 && y.entries==46 && calls==3);
    assert(via(7.5,twice)==15.25);
    assert(forward(NULL,0,initial,NULL).entries==40);
    pid_t pid=fork();
    assert(pid>=0);
    if(!pid){via(1.0,NULL);_exit(0);}
    int status;
    assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
}`)
		testutil.Run(t, dir, "cc", "-O3", "prog.s", "check.c", "-o", "check")
		testutil.Run(t, dir, "./check")
		bin := standalone(t, append(src, "\nfn main()->i32{return example()}\n"...), recipe, "")
		if err := exec.Command(bin).Run(); err != nil {
			t.Fatal(recipe, err)
		}
	}
}

func TestCallbackDiagnostics(t *testing.T) {
	const header = `program bad
fn visit(a:[]u32, action:fn([]u32)->u32)->u32 {return action(a)}
fn mutate(a:[mut]u32)->u32 {a[0]=1;return 0}
fn mismatch(a:[]u32)->i32 {return 1}
`
	for _, bad := range []string{
		"fn f(a:[]u32){visit(a,mutate)}",
		"fn f(a:[]u32){visit(a,mismatch)}",
		"fn f(a:[]u32){visit(a,0)}",
		"fn f(a:[]u32,cb:fn([mut]u32)->u32){visit(a,cb)}",
		"fn f(cb:fn(i32)->i32){cb=0}",
		"fn f(cb:fn(i32)->i32)->u64{return u64(cb)}",
		"fn f(cb:fn(i32)->i32){cb(1,2)}",
		"fn f(cb:fn(i32)->i32){cb(u32(1))}",
		"fn f(cb:fn([mut]u8),a:[]u8){cb(a)}",
		"fn f(cb:fn([]u8,[mut]u8),a:[mut]u8){cb(a,a)}",
	} {
		if _, err := BuildProgram([]byte(header+bad), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}
