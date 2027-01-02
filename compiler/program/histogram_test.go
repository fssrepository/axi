package program

import (
	"os/exec"
	"strings"
	"testing"
)

const seededCounters = `program seeded
type State struct {tag:u64; counts:[257]u64; end:u64}
fn count(a:[]u8,i:u64)->State {
 var s:State
 s.tag=41
 s.counts[255]=18446744073709551615
 s.counts[256]=19
 while i<len(a) {s.counts[a[i]]++;i++}
 s.end=i
 return s
}
fn main()->i32 {
 var a:[1031]u8
 for j:=u64(0);j<len(a);j++ {a[j]=255}
 a[1029]=3
 out:=count(a,2)
 if out.counts[255]!=1027 || out.counts[3]!=1 || out.end!=1031 {return 1}
 if out.counts[256]!=19 || out.tag!=41 {return 2}
 skipped:=count(a,1032)
 if skipped.end!=1032 || skipped.counts[255]!=18446744073709551615 {return 3}
 return 0
}`

func TestHistogramAlternatives(t *testing.T) {
	for _, recipe := range []string{"core-0", "core-134217728", "core-268435456", "core-402653184", "core-536870912", "core-671088640", "core-1073741823"} {
		src := []byte(seededCounters)
		a, err := BuildProgram(src, recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		proof := a.Proof()
		if (proof.HistogramGuard != "") != (recipe != "core-0" && recipe != "core-134217728") {
			t.Fatal(recipe, a.Rules)
		}
		for _, b := range proof.Functions[0].Bounds {
			if b.Evidence != "static" {
				t.Fatal(b)
			}
		}
		if err := exec.Command(standalone(t, src, recipe, "")).Run(); err != nil {
			t.Fatal(recipe, err)
		}
	}
}

func TestHistogramRestrictions(t *testing.T) {
	for _, change := range [][2]string{
		{"s.counts[a[i]]++", "s.counts[a[i]]--"},
		{"s.counts[a[i]]++", "s.counts[a[i]]++;s.tag=s.counts[255]"},
		{"i<len(a)", "i<=len(a)"},
		{"a[i]", "a[i+1]"},
		{"var s:State", "var extra:[60000]u8;var s:State"},
	} {
		src := strings.Replace(seededCounters, change[0], change[1], 1)
		a, err := BuildProgram([]byte(src), "core-536870912", "", nil)
		if err != nil || len(a.Rules) != 0 {
			t.Fatal(change, a.Rules, err)
		}
	}
}
