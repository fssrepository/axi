package aim

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
)

// ReadSnapshot selects the requested target before the usual graph, scope
// and implementation checks. Older single-target snapshots remain readable.
func ReadSnapshot(path, cpu string) (Snapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Snapshot{}, err
	}
	var header struct {
		Schema string `json:"schema"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return Snapshot{}, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if header.Schema == "" {
		var single Snapshot
		err := decoder.Decode(&single)
		return single, err
	}
	if header.Schema != "axi.evolve.selection/v1" {
		return Snapshot{}, fmt.Errorf("unknown selection schema %q", header.Schema)
	}
	var file struct {
		Schema  string              `json:"schema"`
		Targets map[string]Snapshot `json:"targets"`
	}
	if err := decoder.Decode(&file); err != nil {
		return Snapshot{}, err
	}
	if cpu == "" {
		cpu = "x86-64"
	}
	selected, ok := file.Targets[cpu]
	if !ok {
		return Snapshot{}, fmt.Errorf("%s has no selection for %s", path, cpu)
	}
	return selected, nil
}
