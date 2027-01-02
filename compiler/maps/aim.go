package maps

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/fssrepository/axi/compiler/aim"
)

const target = "linux-x86_64-sysv-sse2/v1"

type Artifact struct {
	Selection
	Descriptor
	Graph  graph  `json:"graph"`
	Symbol string `json:"symbol"`
	code   string
}

func (k Kernel) candidate(recipe string) (Artifact, error) {
	asm, err := k.native(recipe)
	if err != nil {
		return Artifact{}, err
	}
	selection := Selection{GraphID: k.ID(), Target: target, Recipe: recipe, Implementation: aim.Identity(asm)}
	return Artifact{Selection: selection, Descriptor: k.describe(), Graph: k.graph, Symbol: k.name, code: asm}, nil
}

// Build never profiles or benchmarks. All recipes must pass the same
// structural checks, including explicit requests for a particular recipe.
func (k Kernel) Build(recipe, scope string, snapshot *Snapshot) (Artifact, error) {
	if snapshot == nil {
		if scope != "" {
			return Artifact{}, fmt.Errorf("scope requires a snapshot")
		}
		policy := "explicit/v1"
		reason := "explicit recipe"
		if recipe == "" {
			policy = "shape/v1"
			recipe = "sse2-tail"
			reason = "dynamic extent requires a tail"
			if n, err := strconv.ParseUint(k.graph.Length, 10, 64); err == nil {
				switch {
				case n < 8:
					recipe = "scalar"
					reason = "fewer than eight elements"
				case n%8 == 0:
					recipe = "sse2-exact"
					reason = "known multiple of eight"
				default:
					reason = "incomplete final group"
				}
			}
		}
		a, err := k.candidate(recipe)
		a.Decision.Policy = policy
		a.Reason = reason
		return a, err
	}
	if snapshot.Baseline != "" {
		return Artifact{}, fmt.Errorf("native snapshots cannot declare an external baseline")
	}
	if recipe != "" {
		return Artifact{}, fmt.Errorf("snapshot forbids a forced recipe")
	}
	if err := snapshot.Check(k.ID(), target, scope); err != nil {
		return Artifact{}, err
	}
	selection, decision, err := snapshot.SelectTrial(func(recipe string) (string, error) {
		code, err := k.native(recipe)
		if err != nil {
			return "", err
		}
		return aim.Identity(code), nil
	})
	if err != nil {
		return Artifact{}, err
	}
	best, err := k.candidate(selection.Recipe)
	if err != nil {
		return Artifact{}, err
	}
	best.Selection = selection
	best.Decision = decision
	return best, nil
}

func (a Artifact) Assembly() string {
	// The empty section flags keep AIM out of the loaded image.
	record, err := json.Marshal(a)
	if err != nil {
		panic(err)
	}
	var s strings.Builder
	s.WriteString(a.code)
	fmt.Fprintf(&s, ".section .axi.aim,\"\",@progbits\n.ascii %s\n", strconv.Quote(string(record)))
	return s.String()
}

type Costs = aim.Costs
type Trial = aim.Trial
type Validation = aim.Validation
type Snapshot = aim.Snapshot
type Selection = aim.Selection
type Profile = aim.Profile
type Assessment = aim.Assessment
type Decision = aim.Decision
type Usage = aim.Usage
type Overhead = aim.Overhead
type Projection = aim.Projection
