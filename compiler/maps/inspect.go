package maps

import (
	"encoding/json"
	"fmt"

	"github.com/fssrepository/axi/compiler/aim"
)

// Inspect reads one previously emitted descriptor, without compiling source
// or executing its object code. The semantic ID checks graph consistency.
// The measurements and origin of the object are still caller-supplied.
func Inspect(path string) (Artifact, error) {
	raw, err := aim.ReadAIM(path)
	if err != nil {
		return Artifact{}, err
	}
	return DecodeMap(raw)
}

func DecodeMap(raw []byte) (Artifact, error) {
	var a Artifact
	if err := json.Unmarshal(raw, &a); err != nil {
		return Artifact{}, err
	}
	if a.Schema != Schema || a.Symbol == "" || a.Target == "" || a.Recipe == "" || a.Implementation == "" {
		return Artifact{}, fmt.Errorf("incomplete or unsupported AIM record")
	}
	if err := a.Graph.validate(); err != nil {
		return Artifact{}, err
	}
	id := aim.Identity(a.Graph)
	if a.Fallback != "" {
		id = externalID(a.Graph, a.Boundary)
	}
	if a.GraphID != id {
		return Artifact{}, fmt.Errorf("graph ID mismatch")
	}
	return a, nil
}
