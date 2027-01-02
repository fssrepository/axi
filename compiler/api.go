// Package axi exposes the compiler API shared by the command line tools.
package axi

import (
	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/maps"
	"github.com/fssrepository/axi/compiler/program"
)

type Costs = aim.Costs
type Trial = aim.Trial
type Validation = aim.Validation
type HistoryRef = aim.HistoryRef
type Snapshot = aim.Snapshot
type Selection = aim.Selection
type Profile = aim.Profile
type Assessment = aim.Assessment
type Decision = aim.Decision
type Usage = aim.Usage
type Overhead = aim.Overhead
type Projection = aim.Projection

type Kernel = maps.Kernel
type Artifact = maps.Artifact
type Boundary = maps.Boundary
type Descriptor = maps.Descriptor
type Region = maps.Region
type Impact = maps.Impact
type Export = maps.Export
type Dependency = maps.Dependency
type Change = maps.Change
type Review = maps.Review
type Call = maps.Call
type Rewrite = maps.Rewrite

type ProgramArtifact = program.ProgramArtifact
type ProgramProof = program.ProgramProof
type FunctionChecks = program.FunctionChecks

const Schema = maps.Schema
const ProgramSchema = program.ProgramSchema

func Parse(source string) (Kernel, error)         { return maps.Parse(source) }
func ParseFile(path string) (Kernel, error)       { return maps.ParseFile(path) }
func InterfaceFile(path string) ([]Export, error) { return maps.InterfaceFile(path) }
func ImportRust(source string) (Kernel, error)    { return maps.ImportRust(source) }
func DecodeMap(raw []byte) (Artifact, error)      { return maps.DecodeMap(raw) }
func ReadAIM(path string) ([]byte, error)         { return aim.ReadAIM(path) }
func IsELF(path string) bool                      { return aim.IsELF(path) }
func Inspect(path string) (Artifact, error)       { return maps.Inspect(path) }
func BuildProgram(src []byte, recipe, scope string, snapshot *Snapshot) (ProgramArtifact, error) {
	return program.BuildProgram(src, recipe, scope, snapshot)
}
func BuildProgramForCPU(src []byte, recipe, scope string, snapshot *Snapshot, cpu string) (ProgramArtifact, error) {
	return program.BuildProgramForCPU(src, recipe, scope, snapshot, cpu)
}
func ProgramSource(path string, raw []byte) ([]byte, bool, error) {
	return program.ProgramSource(path, raw)
}
func Executable(src []byte, recipe, cpu string) ([]byte, error) {
	return program.Executable(src, recipe, cpu)
}
