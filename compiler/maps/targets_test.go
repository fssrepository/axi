package maps

import (
	"debug/elf"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

func TestNativeAndEmbeddedAIM(t *testing.T) {
	dir := t.TempDir()
	for _, length := range []string{"7", "8", "9", "n"} {
		name := "sum" + length
		k := mustParse(t, strings.NewReplacer("sum", name, "[n]", "["+length+"]").Replace(composed))
		a, err := k.Build("", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		testutil.Write(t, dir, name+".s", a.Assembly())
		testutil.Run(t, dir, "as", "--64", name+".s", "-o", name+".o")
		record, err := Inspect(filepath.Join(dir, name+".o"))
		if err != nil || record.GraphID != a.GraphID || record.Implementation != a.Implementation {
			t.Fatal(err)
		}
		obj, err := elf.Open(filepath.Join(dir, name+".o"))
		if err != nil {
			t.Fatal(err)
		}
		section := obj.Section(".axi.aim")
		if section == nil || section.Flags&elf.SHF_ALLOC != 0 {
			t.Fatal("bad AIM section")
		}
		raw, err := section.Data()
		if err != nil {
			t.Fatal(err)
		}
		obj.Close()
		expected, _ := json.Marshal(a)
		if string(raw) != string(expected) {
			t.Fatal("AIM differs from plan")
		}
	}
	testutil.Write(t, dir, "check.c", `#include <assert.h>
#include <stdint.h>
#include <stddef.h>
typedef int map(uint32_t*,size_t,uint32_t*,size_t,uint32_t*,size_t);
extern map sum7,sum8,sum9,sumn;
int main(void){
  map *f[] = {sum7,sum8,sum9,sumn};
  uint32_t a[33],b[33],out[33];
  for(int j=0;j<4;j++) for(int n=0;n<33;n++){
    for(int i=0;i<33;i++){a[i]=UINT32_MAX-i; b[i]=i*11;out[i]=99;}
    int valid=j==3 || n==j+7;
    assert(f[j](a,n,b,n,out,n)==!valid);
    for(int i=0;i<33;i++) assert(out[i]==(valid && i<n? 2*a[i]+3*b[i]:99));
  }
}`)
	testutil.Run(t, dir, "cc", "check.c", "sum7.o", "sum8.o", "sum9.o", "sumn.o", "-o", "check")
	testutil.Run(t, dir, "./check")
}

func TestRustTarget(t *testing.T) {
	if _, err := exec.LookPath("rustc"); err != nil {
		t.Skip("requires rustc")
	}
	dir := t.TempDir()
	squares, err := squared(t, "u32").Rust()
	if err != nil {
		t.Fatal(err)
	}
	rust, err := mustParse(t, source).Rust()
	if err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, dir, "test.rs", squares+rust+`
fn main(){
 let mut out=[99;4];
 assert!(axi_sum(&[1,u32::MAX,7],&[2,1,0],&mut out));
 assert_eq!(out,[3,0,7,99]);
 assert!(!axi_sum(&[0],&[],&mut out));
 assert_eq!(out,[3,0,7,99]);
 assert!(axi_error_u32(&[0,65536,3],&[1,0,9],&mut out));
 assert_eq!(out,[1,0,36,99]);
}`)
	testutil.Run(t, dir, "rustc", "test.rs")
	testutil.Run(t, dir, "./test")
}

func TestVerilogTarget(t *testing.T) {
	for _, tool := range []string{"iverilog", "vvp"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip("requires Icarus Verilog")
		}
	}
	dir := t.TempDir()
	verilog, err := mustParse(t, composed+"\nw = xor.bits(u, a)\nd = sub.wrap(w,a)\np = mul.wrap(d,b)").Verilog()
	if err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, dir, "test.v", verilog+`
module test;
reg [31:0] a,b;
wire [31:0] result;
axi_lane lane(a,b,result);
integer i;
initial begin
 for(i=0;i<256;i=i+1) begin
   a=32'hffffffff-i; b=i*11; #1;
   if(result !== ((((2*a+3*b)^a)-a)*b)) $fatal(1,"wrong sum");
 end
end
endmodule`)
	testutil.Run(t, dir, "iverilog", "-o", "test", "test.v")
	testutil.Run(t, dir, "vvp", "test")
}

func TestNativeFloatResidual(t *testing.T) {
	dir := t.TempDir()
	k := mustParse(t, strings.NewReplacer("u32", "f32", "wrap", "float").Replace(source))
	a, err := k.Build("", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	testutil.Write(t, dir, "sum.s", a.Assembly())
	testutil.Write(t, dir, "check.c", `#include <assert.h>
#include <stddef.h>
#include <string.h>
extern int sum(const float*,size_t,const float*,size_t,float*,size_t);
int main(void){
  float a[]={1.5f,-1.0f,-0.0f,0.0f,16777216.0f,0.25f,8.0f,3.0f,-2.5f};
  float b[]={0.5f,1.0f,-0.0f,-0.0f,1.0f,-0.5f,3.0f,2.0f,0.5f};
  float expected[]={2.0f,0.0f,-0.0f,0.0f,16777216.0f,-0.25f,11.0f,5.0f,-2.0f};
  float out[9];
  for(size_t n=1;n<=9;n++){
    memset(out,0xff,sizeof(out));
    assert(sum(a,n,b,n,out,n)==0);
    assert(memcmp(out,expected,n*sizeof(float))==0);
  }
}`)
	testutil.Run(t, dir, "cc", "check.c", "sum.s", "-o", "check")
	testutil.Run(t, dir, "./check")
}
