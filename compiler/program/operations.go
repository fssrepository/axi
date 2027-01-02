package program

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/evolve"
)

const OperationSchema = "axi.evolve.operations/v1"

type Knowledge struct {
	Schema     string             `json:"schema"`
	Operations []aim.OperationUse `json:"operations"`
}

func ReadKnowledge(path string) (Knowledge, error) {
	var k Knowledge
	data, err := os.ReadFile(path)
	if err != nil {
		return k, err
	}
	if err = json.Unmarshal(data, &k); err != nil {
		return k, err
	}
	if k.Schema != OperationSchema {
		return k, fmt.Errorf("unknown operation schema in %s", path)
	}
	return k, nil
}

// Only the project's versioned index is consulted. No per-program results
// or source trees are scanned during compilation.
func ProjectKnowledge(source string) (Knowledge, error) {
	if path := os.Getenv("AXI_KNOWLEDGE"); path != "" {
		if path == "off" {
			return Knowledge{}, nil
		}
		return ReadKnowledge(path)
	}
	path, err := filepath.Abs(source)
	if err != nil {
		return Knowledge{}, err
	}
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		k, err := ReadKnowledge(filepath.Join(dir, "evolve", "operations.json"))
		if !os.IsNotExist(err) {
			return k, err
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); !os.IsNotExist(err) || dir == filepath.Dir(dir) {
			return Knowledge{}, nil
		}
	}
}

// Learn only from the actual checked winner of a matching source snapshot.
// A single measured entry can contribute at most one vote for each target.
func (base Prepared) Learn(s *aim.Snapshot, entry string) (aim.OperationUse, error) {
	var empty aim.OperationUse
	var op string
	for _, fn := range base.base.Functions {
		if fn.Name == entry {
			sites := fn.OperationSites()
			if len(sites) != 1 {
				return empty, nil
			}
			op = sites[0]
		}
	}
	if op == "" {
		return empty, nil
	}
	a, err := base.Build("", s.Scope, s)
	if err != nil {
		return empty, err
	}
	if a.Validation == nil || a.Validation.Checked == 0 || a.Costs.Execution == nil || *a.Costs.Execution <= 0 {
		return empty, nil
	}
	faster := false
	for _, t := range a.Candidates {
		if t.Recipe == "core-0" && t.Rejected == "" && t.Costs.Execution != nil && *t.Costs.Execution > *a.Costs.Execution {
			faster = true
		}
		if t.Recipe == a.Recipe {
			for _, ratio := range t.ControlRatios {
				if !(ratio > 0 && ratio < 1) {
					return empty, nil
				}
			}
		}
	}
	if !faster {
		return empty, nil
	}
	names, recipe := evolve.OperationRules(op, a.Rules)
	if recipe == (evolve.Recipe{}) {
		return empty, nil
	}
	// Reproduce the isolated passes before sharing. A global fold may have
	// been required for the donor to emit a particular specialization.
	isolated, err := base.Build(recipe.String(), "", nil)
	if err != nil {
		return empty, err
	}
	if !slices.Equal(names, isolated.Rules) {
		return empty, nil
	}
	return aim.OperationUse{Operation: op, Target: a.Target, Rules: names, SourceGraph: a.GraphID, SourceRecipe: a.Recipe, SourceScope: s.Scope}, nil
}

// Independent donor graphs vote for a rule set. Timing values from
// different workloads are deliberately incomparable. Break ties by recipe.
func (base Prepared) Reuse(k Knowledge) (ProgramArtifact, error) {
	type vote struct {
		source aim.OperationUse
		count  int
		recipe evolve.Recipe
	}
	var recipe evolve.Recipe
	var used []aim.OperationUse
	sites := map[string]bool{}
	for _, fn := range base.base.Functions {
		for _, op := range fn.OperationSites() {
			sites[op] = true
		}
	}
	for _, op := range []string{evolve.StableSort, evolve.LongestRun} {
		if !sites[op] {
			continue
		}
		votes := map[evolve.Recipe]*vote{}
		seen := map[string]bool{}
		for _, u := range k.Operations {
			if u.Target != base.base.Target || u.Operation != op || u.SourceGraph == "" || seen[u.SourceGraph] {
				continue
			}
			names, m := evolve.OperationRules(op, u.Rules)
			if m == (evolve.Recipe{}) || !slices.Equal(names, u.Rules) {
				continue
			}
			seen[u.SourceGraph] = true
			if votes[m] == nil {
				votes[m] = &vote{source: u, recipe: m}
			}
			votes[m].count++
		}
		var best *vote
		for _, v := range votes {
			if best == nil || v.count > best.count || v.count == best.count && v.recipe.Compare(best.recipe) < 0 {
				best = v
			}
		}
		if best != nil {
			recipe.Mask |= best.recipe.Mask
			if op == evolve.LongestRun {
				recipe.Runs = best.recipe.Runs
			}
			used = append(used, best.source)
		}
	}
	if recipe == (evolve.Recipe{}) {
		return base.Build("", "", nil)
	}
	a, err := base.Build(recipe.String(), "", nil)
	if err != nil {
		return a, err
	}
	for _, u := range used {
		applied, _ := evolve.OperationRules(u.Operation, a.Rules)
		if len(applied) > 0 {
			u.Rules = applied
			a.Reused = append(a.Reused, u)
		}
	}
	if len(a.Reused) == 0 {
		return base.Build("", "", nil)
	}
	a.Policy = "operation-reuse/v1"
	a.Reason = "checked operation match, unmeasured in this program"
	return a, nil
}

func BuildFile(path string, src []byte, recipe, scope string, s *aim.Snapshot, cpu string) (ProgramArtifact, error) {
	if recipe != "" || s != nil || scope != "" {
		return BuildProgramForCPU(src, recipe, scope, s, cpu)
	}
	k, err := ProjectKnowledge(path)
	if err != nil {
		return ProgramArtifact{}, err
	}
	if len(k.Operations) == 0 {
		return BuildProgramForCPU(src, "", "", nil, cpu)
	}
	base, err := Prepare(src, cpu)
	if err != nil {
		return ProgramArtifact{}, err
	}
	return base.Reuse(k)
}
