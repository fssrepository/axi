package program

import (
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func TestFloatDiagnostics(t *testing.T) {
	for _, bad := range []string{
		"fn f(v:f32) -> f64 {return v}",
		"fn f(v:f32) -> f32 {return v+f64(2)}",
		"fn f(v:f64) { if v {} }",
		"fn f(v:f64) -> u32 {return !v}",
		"fn f(v:f32) -> u32 {return true && v}",
		"fn f(v:f32) -> f32 {return v%1.0}",
		"fn f(v:f32) -> f32 {return v<<1}",
		"fn f(a:[]u32) -> u32 {return a[1.2]}",
		"fn f() -> f32 {return 1e50}",
	} {
		if _, err := BuildProgram([]byte("program bad\n"+bad), "", "", nil); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
}

func TestNativeFloats(t *testing.T) {
	src := []byte(`program numeric
type Point struct { id: u32; x: f32; y: f64 }
fn mix(a:f32, b:i32, c:f64, d:[]Point, k:u64) -> f64 {
    return f64(a + f32(b)) * c - d[k].y / 2.0
}
fn composite(data:[mut]Point) -> f64 {
    data[0].x += 0.125
    return 1.0 + mix(data[0].x, -2, mix(1.0, 3, 0.25, data, 0), data, 0)
}
fn compare(a:f64,b:f64) -> u32 {
    return (a < b) | ((a <= b)<<1) | ((a == b)<<2) | ((a != b)<<3) | ((a >= b)<<4) | ((a > b)<<5)
}
fn narrow(a:f64) -> f32 {return f32(a)}
fn signbitflip(a:f32) -> f32 {return -a}
fn roundtrip(a:f32) -> f64 {return f64(a)}
fn fromwide(a:u64) -> f32 {return f32(a)}
fn wide(a:u64) -> f64 {return f64(a)}
fn tou(a:f64) -> u64 {return u64(a)}
fn toi(a:f32) -> i64 {return i64(a)}
fn byteval(a:f64) -> u8 {return u8(a)}
fn small(a:f64) -> i16 {return i16(a)}
fn precise() -> f32 {return 0x1.000001p0}
fn filtered(a: []f32, limit:f32) -> f64 {
    var total:f64 = 0.0
    var i:u64 = 0
    while i < len(a) {if a[i] > limit {total += f64(a[i])}; i++}
    return total
}
`)
	for _, recipe := range []string{"core-0", "core-2047", "core-4095"} {
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if recipe == "core-4095" && !strings.Contains(a.Code, "cmpltss") {
			t.Fatal("missing filter mask")
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#include <assert.h>
#include <math.h>
#include <signal.h>
#include <stdint.h>
#include <sys/wait.h>
#include <unistd.h>
typedef struct {uint32_t id; float x; double y;} Point;
extern double mix(float,int32_t,double,const Point*,uint64_t,uint64_t);
extern double composite(Point*,uint64_t);
extern uint32_t compare(double,double);
extern float narrow(double), signbitflip(float), fromwide(uint64_t), precise(void);
extern double roundtrip(float), wide(uint64_t), filtered(float*,uint64_t,float);
extern uint64_t tou(double);
extern int64_t toi(float);
extern uint8_t byteval(double);
extern int16_t small(double);
int main(void) {
    Point p={42,0.875f,4.0};
    assert(mix(1,3,0.25,&p,1,0)==-1.0);
    assert(composite(&p,1)==0.0 && p.x==1 && p.id==42 && p.y==4);
    double x[]={NAN,-INFINITY,-1,-0.0,0,1,INFINITY};
    for (int i=0;i<7;i++) for (int j=0;j<7;j++) {
        double a=x[i], b=x[j];
        unsigned truth=(a<b)|((a<=b)<<1)|((a==b)<<2)|((a!=b)<<3)|((a>=b)<<4)|((a>b)<<5);
        assert(compare(a,b)==truth);
    }
    assert(signbit(signbitflip(0.0f)) && !signbit(signbitflip(-0.0f)));
    assert(precise()==1.0f && narrow(0x1.000001p0)==1.0f && narrow(0x1.000003p0)==0x1.000004p0f);
    assert(roundtrip(0x1p-149f)==0x1p-149);
    for (uint64_t n=0;n<10000;n++) {
        uint64_t bits=n*0x9e3779b97f4a7c15ULL;
        assert(fromwide(bits)==(float)bits && wide(bits)==(double)bits);
    }
    assert(tou(-0.9)==0 && tou(0x1p63)==(1ULL<<63) && tou(0x1.fffffffffffffp63)==UINT64_MAX-2047);
    assert(toi(-0x1p63f)==INT64_MIN && toi(-3.9f)==-3);
    assert(byteval(255.9)==255 && small(-32768.9)==-32768);
    float samples[]={NAN,-INFINITY,-0.0f,1.0f,1.5f,2.0f};
    assert(filtered(samples,6,1)==3.5 && filtered(samples,6,NAN)==0);
    for (int i=0;i<8;i++) {
        pid_t pid=fork();
        assert(pid>=0);
        if (!pid) {
            switch(i) {
            case 0: tou(NAN); break;
            case 1: tou(0x1p64); break;
            case 2: toi(INFINITY); break;
            case 3: toi(0x1p63f); break;
            case 4: byteval(-1.0); break;
            case 5: small(32768.0); break;
            case 6: tou(-1.0); break;
            case 7: toi(NAN); break;
            }
            _exit(0);
        }
        int status;
        assert(waitpid(pid,&status,0)==pid && WIFSIGNALED(status) && WTERMSIG(status)==SIGILL);
    }
}`)
		testutil.Run(t, dir, "cc", "-O3", "-ffp-contract=off", "prog.s", "test.c", "-o", "test")
		testutil.Run(t, dir, "./test")
	}
}
