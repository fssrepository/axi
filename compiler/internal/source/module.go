package source

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

const Identifier = `([a-zA-Z][a-zA-Z0-9_]*)`

var ImportLine = regexp.MustCompile(`^import\s+` + Identifier + `$`)
var ModuleName = regexp.MustCompile(`^` + Identifier + `$`)

func ReadSibling(dir, name string) ([]byte, error) {
	if !ModuleName.MatchString(name) {
		return nil, fmt.Errorf("invalid module name")
	}
	file := name + ".axi"
	path := filepath.Join(dir, file)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s must be a regular sibling file", file)
	}
	return os.ReadFile(path)
}
