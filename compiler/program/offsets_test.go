package program

import (
	"strings"
	"testing"

	"github.com/fssrepository/axi/compiler/internal/testutil"
)

const collectFields = `program fields
fn collect(data: []u8, out:[mut]u64, pos:u64, count:u64) -> u64 {
    while pos < len(data) {
        if count == len(out) { return 0xffffffffffffffff }
        out[count] = pos
        count++
        while pos < len(data) && data[pos] != 255 { pos++ }
        if pos < len(data) { pos++ }
    }
    return count
}`

func TestPackedOffsetGuards(t *testing.T) {
	for _, change := range [][2]string{
		{"count++", "count += 2"},
		{"out[count] = pos", "out[count] = pos + 1"},
		{"if count ==", "if count >= "},
		{"if count ==", "pos++; if count =="},
		{"if pos < len(data) { pos++ }", "if pos < len(data) { pos++; count++ }"},
		{"while pos < len(data) {", "while pos < len(data) { var scratch:[1]u64"},
		{"if count == len(out) { return 0xffffffffffffffff }", "var tmp:[128]u64; if count == len(tmp) {return count}"},
	} {
		src := strings.Replace(collectFields, change[0], change[1], 1)
		if strings.Contains(src, "var tmp") {
			src = strings.Replace(src, "out[count]", "tmp[count]", 1)
		}
		a, err := BuildProgram([]byte(src), "core-65536", "", nil)
		if err != nil || len(a.Rules) != 0 || a.Proof().OffsetGuard != "" {
			t.Fatal(src, err, a.Rules)
		}
	}
}

// End the input at an unreadable page. Exercise unaligned and short tails,
// nonzero initial offsets, every mask lane and an output limit mid-block.
func TestPackedOffsetBoundaries(t *testing.T) {
	for _, cpu := range []string{"", "avx2"} {
		a, err := BuildProgramForCPU([]byte(collectFields), "core-65536", "", nil, cpu)
		if err != nil || len(a.Rules) != 1 || a.Rules[0] != "packed-offsets" || a.Proof().OffsetGuard == "" ||
			strings.Contains(a.Code, "vpmovmskb") != (cpu == "avx2") {
			t.Fatal(cpu, err, a.Rules)
		}
		dir := t.TempDir()
		testutil.Write(t, dir, "prog.s", a.Assembly())
		testutil.Write(t, dir, "test.c", `#define _GNU_SOURCE
#include <assert.h>
#include <stdint.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>
extern uint64_t collect(const uint8_t*,size_t,uint64_t*,size_t,uint64_t,uint64_t);
int main(void) {
    if (AVX && !__builtin_cpu_supports("avx2")) return 0;
    size_t page = sysconf(_SC_PAGESIZE);
    uint8_t *base = mmap(NULL,2*page,PROT_READ|PROT_WRITE,MAP_ANONYMOUS|MAP_PRIVATE,-1,0);
    assert(base!=MAP_FAILED && !mprotect(base+page,page,PROT_NONE));
    assert(!collect(NULL,0,NULL,0,0,0));
    for (size_t n=1;n<=193;++n) {
        uint8_t *text = base+page-n;
        assert(collect(text,n,NULL,0,UINT64_MAX,7)==7);
        for (int pattern=0;pattern<5;++pattern) {
            for (size_t i=0;i<n;++i)
                text[i] = (pattern==0 || (pattern==1 && i%5==1) ||
                         (pattern==2 && i+1==n) || (pattern==3 && i%67==0)) ? 255:0;
            for (size_t slots=0;slots<=200;slots=slots*2+1) {
                for (size_t start=0;start<=3;start+=3) {
                    uint64_t a[201],b[201];
                    memset(a,0x55,sizeof a);
                    memcpy(b,a,sizeof a);
                    size_t count = slots>0 ? 1:0;
                    uint64_t actual = collect(text,n,a,slots,start,count);
                    for (size_t i=start;i<n;++i) {
                        if (i!=start && text[i-1]!=255) continue;
                        if (count==slots) { count=UINT64_MAX; break; }
                        b[count++]=i;
                    }
                    assert(actual==count && !memcmp(a,b,sizeof a));
                }
            }
        }
    }
}`)
		flag := "-DAVX=0"
		if cpu != "" {
			flag = "-DAVX=1"
		}
		testutil.Run(t, dir, "cc", "-O3", flag, "prog.s", "test.c", "-o", "check")
		testutil.Run(t, dir, "./check")
	}
}
