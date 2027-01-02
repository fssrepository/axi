package aim

import (
	"debug/elf"
	"fmt"
	"os"
	"strings"
)

// IsELF also recognizes executables without an extension.
func IsELF(path string) bool {
	if strings.HasSuffix(path, ".axi") {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	var id [4]byte
	n, err := f.Read(id[:])
	return err == nil && n == len(id) && string(id[:]) == elf.ELFMAG
}

// ReadAIM reads metadata without executing object code.
func ReadAIM(path string) ([]byte, error) {
	var raw []byte
	var err error
	if strings.HasSuffix(path, ".o") || IsELF(path) {
		f, openErr := elf.Open(path)
		if openErr != nil {
			return nil, openErr
		}
		defer f.Close()
		section := f.Section(".axi.aim")
		if section == nil || section.Flags&elf.SHF_ALLOC != 0 {
			return nil, fmt.Errorf("missing or allocated AIM section")
		}
		raw, err = section.Data()
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	return raw, nil
}
