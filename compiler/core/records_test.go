package core

import (
	"fmt"
	"strings"
	"testing"
)

// Read each field once in reverse order. A linear lookup per selector
// visits n*(n+1)/2 entries, even though the source grows linearly.
func BenchmarkCompileRecord(b *testing.B) {
	for _, n := range []int{8, 512, 4096} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			var s strings.Builder
			s.WriteString("program fields\ntype Row struct {\n")
			for i := 0; i < n; i++ {
				fmt.Fprintf(&s, "field%d:u32\n", i)
			}
			s.WriteString("}\nfn sum(row:Row)->u32 {var result:u32\n")
			for i := n - 1; i >= 0; i-- {
				fmt.Fprintf(&s, "result+=row.field%d\n", i)
			}
			s.WriteString("return result}\n")
			src := []byte(s.String())
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := Compile(src); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
