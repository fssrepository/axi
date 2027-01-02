package program

import (
	"fmt"
	"path/filepath"
	"strings"

	sourceutil "github.com/fssrepository/axi/compiler/internal/source"
)

// Program units share a namespace. An entry names its complete set of parts
// before any declarations. Include the names as well as contents in the ID.
func ProgramSource(path string, raw []byte) ([]byte, bool, error) {
	lines := strings.Split(string(raw), "\n")
	var modules []string
	found := false
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		if !found {
			if strings.Fields(line)[0] != "program" {
				return nil, false, nil
			}
			found = true
			continue
		}
		m := sourceutil.ImportLine.FindStringSubmatch(line)
		if m == nil {
			break
		}
		modules = append(modules, m[1])
		lines[i] = "// " + line
	}
	if !found || len(modules) == 0 {
		return raw, found, nil
	}
	seen := map[string]bool{}
	for _, name := range modules {
		if seen[name] {
			return nil, true, fmt.Errorf("duplicate import %s", name)
		}
		seen[name] = true
		data, err := sourceutil.ReadSibling(filepath.Dir(path), name)
		if err != nil {
			return nil, true, err
		}
		header, body, _ := strings.Cut(string(data), "\n")
		if strings.TrimSpace(header) != "module "+name {
			return nil, true, fmt.Errorf("expected module %s in %s.axi", name, name)
		}
		lines = append(lines, "// module "+name, body)
	}
	return []byte(strings.Join(lines, "\n")), true, nil
}
