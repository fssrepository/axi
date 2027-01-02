package program

import (
	"os/exec"
	"strings"
	"testing"
)

// Use different names, a nonzero key offset and live loop outputs.
const insertionSource = `program insertions
type Entry struct {serial:u64; tag:u32; value:i32}
fn insert(a:[mut]Entry, pos:u64)->u64 {
 var saved:Entry
 while pos<len(a) {
  var k:u64=pos
  saved=a[k]
  while k>0 && a[k-1].value>saved.value {
   a[k]=a[k-1]
   k--
  }
  a[k]=saved
  pos++
 }
 return pos+saved.serial
}
fn main()->i32 {
 var a:[64]Entry
 for i:=u64(0);i<len(a);i++ {
  a[i].serial=i
  a[i].value=i32(i%4)
 }
 if insert(a,4)!=127 {return 1}
 for j:=u64(0);j<len(a);j++ {
  if a[j].serial!=(j%16)*4+j/16 {return 2}
 }
 // The skipped prefix is unsorted. The original loop only inserts
 // the last item, which is already the largest.
 a[0].value=2
 if insert(a,63)!=127 || a[0].value!=2 {return 3}
 if insert(a,65)!=65 {return 4}
 // A late miss must leave the entire input available for insertion.
 a[63].value=-2147483648
 if insert(a,0)!=127 || a[0].serial!=63 {return 5}
 return 0
}`

func TestEvolvedStableSort(t *testing.T) {
	src := []byte(insertionSource)
	base, err := Prepare(src, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, recipe := range []string{"core-0", "core-1073741824", "core-2147483648", "core-4294967296", "core-8589934591"} {
		a, err := base.Build(recipe, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		single, err := BuildProgram(src, recipe, "", nil)
		if err != nil || a.Assembly() != single.Assembly() {
			t.Fatal(recipe, "shared search input differs from isolated build", err)
		}
		if (recipe == "core-0") != (a.Proof().SortGuard == "") {
			t.Fatal(recipe, a.Rules)
		}
		if err := exec.Command(standalone(t, src, recipe, "")).Run(); err != nil {
			t.Fatal(recipe, err)
		}
	}
}

func TestSortDoesNotChangeOtherLoops(t *testing.T) {
	for _, change := range [][2]string{
		{">saved.value", ">=saved.value"},
		{">saved.value", "<saved.value"},
		{"var k:u64=pos", "var k:u64=0"},
		{"pos++", "pos+=2"},
		{"pos++", "a[0].tag++;pos++"},
		{"var saved:Entry", "var large:[50000]u8;var saved:Entry"},
	} {
		src := strings.Replace(insertionSource, change[0], change[1], 1)
		a, err := BuildProgram([]byte(src), "core-4294967296", "", nil)
		if err != nil || len(a.Rules) != 0 {
			t.Fatal(change, a.Rules, err)
		}
	}
}
