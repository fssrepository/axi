package program

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/common"
	"github.com/fssrepository/axi/compiler/native"
)

// Executable links one complete structured program. A C-hosted measurement
// cannot establish the cost of the same recipe with a different allocator.
func Executable(src []byte, recipe, cpu string) ([]byte, error) {
	p, err := BuildProgramForCPU(src, recipe, "", nil, cpu)
	if err != nil {
		return nil, err
	}
	return p.Executable()
}

// Executable packages the already checked lowering with the same CPU features.
func (p ProgramArtifact) Executable() ([]byte, error) {
	entry := false
	for _, fn := range p.Functions {
		if fn.Name == "main" && fn.Result == "i32" && len(fn.Params) == 0 {
			entry = true
		}
	}
	if !entry {
		return nil, fmt.Errorf("standalone program requires fn main() -> i32")
	}
	text, err := native.Encode(common.LinuxAMD64(p.Code))
	if err != nil {
		return nil, err
	}
	p.Runtime = "axi-common/linux-x86_64/v1"
	p.Target = strings.Replace(p.Target, "sysv-program", "elf", 1)
	p.Implementation = aim.Identity(text)
	p.CodeBytes = uint64(len(text))
	aim, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	return native.LinuxELF(text, aim), nil
}
