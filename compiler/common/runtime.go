// Package common supplies the private runtime for Axi executables.
// The compiler embeds these sources, so it needs no installation directory.
package common

import (
	_ "embed"
	"strings"
)

//go:embed linux_amd64/start.s
var start string

//go:embed linux_amd64/buffers.s
var buffers string

//go:embed linux_amd64/streams.s
var streams string

//go:embed linux_amd64/search.s
var search string

// LinuxAMD64 resolves the same calls used at the host ABI boundary.
// Private labels cannot collide with source function names.
func LinuxAMD64(code string) string {
	var rt strings.Builder
	rt.WriteString(start)
	for _, group := range []struct {
		names []string
		body  string
	}{
		{[]string{"read", "write"}, streams},
		{[]string{"realloc", "free"}, buffers},
		{[]string{"memchr"}, search},
	} {
		needed := false
		for _, name := range group.names {
			call := "  call " + name + "@PLT\n"
			if strings.Contains(code, call) {
				code = strings.ReplaceAll(code, call, "  call .Lcore_"+name+"\n")
				needed = true
			}
		}
		if needed {
			rt.WriteString(group.body)
		}
	}
	return rt.String() + code
}

// FileOperations uses the same Linux error convention for hosted and
// standalone programs. The private helpers are part of the measured code.
//
//go:embed linux_amd64/files.s
var FileOperations string
