package program

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/fssrepository/axi/compiler/aim"
	"github.com/fssrepository/axi/compiler/core"
	"github.com/fssrepository/axi/compiler/evolve"
)

const ProgramSchema = "axi.aim.program/v1"
const programTarget = "linux-x86_64-sysv-program/v1"

type ProgramArtifact struct {
	Schema  string `json:"schema"`
	Runtime string `json:"runtime,omitempty"`
	aim.Selection
	aim.Decision
	Rules       []string `json:"rules,omitempty"`
	Equivalence string   `json:"equivalence"`
	core.Program
}

// Program identities conservatively include the complete source. A source
// change invalidates earlier evidence even if it preserves behavior.
func BuildProgram(src []byte, recipe, scope string, snapshot *aim.Snapshot) (ProgramArtifact, error) {
	return BuildProgramForCPU(src, recipe, scope, snapshot, "")
}

// The requested instruction set is part of the target identity. Replaying a
// CPU-specific decision requires an explicit matching compilation target.
func BuildProgramForCPU(src []byte, recipe, scope string, snapshot *aim.Snapshot, cpu string) (ProgramArtifact, error) {
	base, err := prepare(src, cpu, snapshot != nil || (recipe != "" && recipe != "core-0"))
	if err != nil {
		return ProgramArtifact{}, err
	}
	return base.Build(recipe, scope, snapshot)
}

// Prepared holds one checked input for a search. Workers share the same
// read-only source facts and generate independent native implementations.
type Prepared struct {
	base ProgramArtifact
	avx2 bool
}

func Prepare(src []byte, cpu string) (Prepared, error) { return prepare(src, cpu, true) }

func prepare(src []byte, cpu string, collect bool) (Prepared, error) {
	if cpu != "" && cpu != "avx2" {
		return Prepared{}, fmt.Errorf("unsupported program CPU %q", cpu)
	}
	compile := core.Compile
	if !collect {
		compile = core.CompileDirect
	}
	p, err := compile(src)
	if err != nil {
		return Prepared{}, err
	}
	a := ProgramArtifact{Schema: ProgramSchema, Equivalence: "unproven", Program: p}
	a.Target = programTarget
	if cpu != "" {
		a.Target = "linux-x86_64-sysv-program-" + cpu + "/v1"
	}
	a.GraphID = aim.Identity(string(src))

	return Prepared{a, cpu == "avx2"}, nil
}

func (base Prepared) Build(recipe, scope string, snapshot *aim.Snapshot) (ProgramArtifact, error) {
	a := base.base
	type output struct {
		code  string
		rules []string
	}
	var checked map[string]output
	if snapshot != nil {
		checked = make(map[string]output)
	}
	resolve := func(name string) (string, error) {
		r, err := evolve.ParseRecipe(name)
		if err != nil {
			return "", err
		}
		code, rules, err := r.Apply(base.base.Program, base.base.Code, base.avx2)
		if err != nil {
			return "", err
		}
		if checked != nil {
			checked[name] = output{code, rules}
		} else {
			a.Code, a.Rules = code, rules
		}
		return aim.Identity(code), nil
	}

	var err error
	if snapshot != nil {
		if recipe != "" || snapshot.Baseline != "" {
			return ProgramArtifact{}, fmt.Errorf("program snapshots forbid forced recipes and external baselines")
		}
		if err := snapshot.Check(a.GraphID, a.Target, scope); err != nil {
			return ProgramArtifact{}, err
		}
		a.Selection, a.Decision, err = snapshot.SelectTrial(resolve)
		if err != nil {
			return ProgramArtifact{}, err
		}
		winner := checked[a.Recipe]
		a.Code, a.Rules = winner.code, winner.rules
	} else {
		if scope != "" {
			return ProgramArtifact{}, fmt.Errorf("scope requires a snapshot")
		}
		a.Policy = "explicit/v1"
		a.Reason = "explicit program recipe"
		if recipe == "" {
			recipe = "core-0"
			a.Policy = "default/v1"
			a.Reason = "direct lowering"
		}
		a.Recipe = recipe
		a.Implementation, err = resolve(recipe)
	}
	return a, err
}

func (p ProgramArtifact) Assembly() string {
	raw, err := json.Marshal(p)
	if err != nil {
		panic(err)
	}
	return p.Code + fmt.Sprintf(".section .axi.aim,\"\",@progbits\n.ascii %s\n", strconv.Quote(string(raw)))
}

// Proof reports the scope of compiler checks separately from sampled
// measurements. Reading an object only reports the embedded claims.
type ProgramProof struct {
	GraphID        string           `json:"graph_id"`
	Implementation string           `json:"implementation"`
	Target         string           `json:"target"`
	Functions      []FunctionChecks `json:"functions"`
	Assumptions    []string         `json:"caller_obligations,omitempty"`
	NumericGuard   string           `json:"numeric_guard,omitempty"`
	RunGuard       string           `json:"run_guard,omitempty"`
	SortGuard      string           `json:"sort_guard,omitempty"`
	HistogramGuard string           `json:"histogram_guard,omitempty"`
	CountGuard     string           `json:"count_guard,omitempty"`
	OffsetGuard    string           `json:"offset_guard,omitempty"`
	Validation     *aim.Validation  `json:"tests,omitempty"`
	Equivalence    string           `json:"equivalence"`
}

type FunctionChecks struct {
	ResultBound  *core.LengthBound `json:"result_bound,omitempty"`
	Files        []core.FileOwner  `json:"owned_files,omitempty"`
	FileOps      []string          `json:"file_operations,omitempty"`
	Callbacks    []core.Parameter  `json:"callbacks,omitempty"`
	StackBytes   int               `json:"stack_argument_bytes,omitempty"`
	RecordInputs []core.Parameter  `json:"record_copies,omitempty"`
	RecordResult string            `json:"record_result,omitempty"`
	Streams      []string          `json:"streams,omitempty"`
	Buffers      []core.Buffer     `json:"owned_buffers,omitempty"`
	Name         string            `json:"name"`
	ReadOnly     []string          `json:"read_only,omitempty"`
	Bounds       []core.Bound      `json:"bounds,omitempty"`
}

func (a ProgramArtifact) Proof() ProgramProof {
	p := ProgramProof{GraphID: a.GraphID, Implementation: a.Implementation, Target: a.Target, Validation: a.Validation, Equivalence: a.Equivalence}
	var numeric, owned, streams, callbacks, files, composed bool
	for _, fn := range a.Functions {
		for _, bound := range fn.Bounds {
			composed = composed || bound.From != ""
		}
		numeric = numeric || fn.UsesFloat
		owned = owned || len(fn.Buffers) > 0
		streams = streams || len(fn.Streams) > 0
		files = files || len(fn.Files) > 0
		f := FunctionChecks{ResultBound: fn.ResultBound, Files: fn.Files, FileOps: fn.FileOps, StackBytes: fn.StackBytes, Name: fn.Name, Bounds: fn.Bounds, Buffers: fn.Buffers, Streams: fn.Streams}
		if a.Records[fn.Result] != nil {
			f.RecordResult = fn.Result
		}
		for _, arg := range fn.Params {
			if arg.Callback != nil {
				f.Callbacks = append(f.Callbacks, arg)
				callbacks = true
			}
			if a.Records[arg.Type] != nil {
				f.RecordInputs = append(f.RecordInputs, arg)
			}
			if strings.HasPrefix(arg.Type, "[]") {
				if !arg.Mutable {
					f.ReadOnly = append(f.ReadOnly, arg.Name)
				}
				if len(p.Assumptions) == 0 {
					p.Assumptions = []string{"Live storage for the declared lengths with no conflicting mutable aliases"}
				}
			}
		}
		p.Functions = append(p.Functions, f)
	}
	for _, rule := range a.Rules {
		if a.Runtime == "" && (rule == "library-byte-search" || rule == "library-consume-byte" || rule == "library-locate-byte") {
			p.Assumptions = append(p.Assumptions, "Link a compatible memchr for bounded byte searches.")
		}
		if strings.HasPrefix(rule, "runs-") {
			rule = "generated-runs"
		}
		switch rule {
		case "generated-runs", "packed-runs", "wide-runs", "staged-runs", "stride-runs", "doubling-runs", "paired-runs", "edge-runs", "triple-runs", "tiered-runs", "narrow-runs", "probe-runs", "quad-runs":
			p.RunGuard = "Test complete groups of signed elements only inside the slice. Join the previous suffix to the new prefix and keep the first longest run. Use the scalar recurrence for partial blocks and unsupported initial states."
		case "direct-run-output":
			p.RunGuard += " Check output capacity before reading input. Store only the first start and length after scanning."
		}
		if rule == "window-counting-sort" || rule == "paired-window-sort" {
			p.SortGuard = "Require 32 to 1024 rows, a sorted initial prefix and signed keys within -32 to +31 of the first key. Keep all counts private until every key fits. Fall back to the original insertion loop on any miss."
			if rule == "paired-window-sort" {
				p.SortGuard += " Require even length for complete pairs."
			}
		}
		if rule == "stable-counting-sort" {
			p.SortGuard = "Require 32 to 1024 rows, a sorted initial prefix and signed key span below 256. Scatter in original order and preserve the final index and saved row. Otherwise run the original insertion loop."
		}
		if rule == "two-table-histogram" || rule == "four-table-histogram" {
			p.HistogramGuard = "Only a private u64 counter array changes. Zero extra tables, add modulo 2^64 and merge before the scalar suffix. Use the original table for fewer than 256 remaining bytes."
		}
		if rule == "batch-byte-count" {
			p.CountGuard = "Count 2048 bytes in four independent groups of 32 comparisons per lane. The merged byte maximum is 128. Widen before accumulating across groups and use only complete loads for the suffix."
		}
		if rule == "packed-offsets" {
			p.OffsetGuard = "Read only complete 64-byte blocks. Store offsets in order up to the smallest active capacity, then recheck the original loop. Scan remaining bytes individually."
		}
		if rule == "exact-packed-sum" {
			p.NumericGuard = "For k = floor(log2(length)), require positive normal threshold, k <= 28 and retained prefix exponents at most 28 - k above the threshold exponent. Otherwise use the ordered loop."
		}
		if rule == "exact-fixed-sum" {
			p.NumericGuard = "Require 128 <= length < 2^25, threshold biased exponent 1..250 with positive sign and accepted prefix exponents at most four above the threshold exponent. Otherwise use the ordered loop."
		}
		numeric = numeric || p.NumericGuard != "" || rule == "mask-filter"
	}
	if composed && a.Runtime == "" {
		p.Assumptions = append(p.Assumptions, "Link direct calls to the checked functions in this compilation unit without symbol substitution.")
	}
	if files {
		p.Assumptions = append(p.Assumptions, "Linux openat, read, write and close. File operations return negative error numbers. Check closeFile explicitly for close errors. Traps do not unwind.")
	}
	if callbacks && a.Runtime == "" {
		p.Assumptions = append(p.Assumptions, "Supply live callback functions matching each signature and slice contract. A null callback traps when called.")
	}
	if a.Runtime != "" {
		p.Assumptions = append(p.Assumptions, "Linux x86-64 process entry and exit_group.")
		if streams {
			p.Assumptions = append(p.Assumptions, "Linux read/write syscalls on borrowed descriptors. Short transfers and failures are possible.")
		}
		if owned {
			p.Assumptions = append(p.Assumptions, "Linux mmap, mremap and munmap. Failed growth preserves the allocation. Traps do not unwind.")
		}
	} else if streams {
		p.Assumptions = append(p.Assumptions, "Link Linux read/write. Descriptors are borrowed. Calls may fail or transfer fewer bytes than requested.")
	}
	if owned && a.Runtime == "" {
		p.Assumptions = append(p.Assumptions, "Link compatible realloc and free. Failed growth preserves the allocation. Traps do not unwind.")
	}
	if numeric {
		p.Assumptions = append(p.Assumptions, "Round to nearest, ties to even, gradual underflow and masked exceptions. Status flags are outside the contract.")
	}
	return p
}
