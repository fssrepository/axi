# Axi compiler prototype

Use [structured programs](PROGRAMS.md) for mutable state, branches, nested loops, records and checked array access. Use [maps](#what-the-graph-means) for independent array elements. Both generate native x86-64 code and embed AIM in the object file.

Start with [the longest run](../benchmarks/runs/README.md) for a program that spans two files, [unsigned distance](../benchmarks/abs_diff_u32/README.md) for conditional selection or [squared difference](../benchmarks/squared_difference/README.md) for map composition. The [design guide](../guide/DESIGN.md#one-design-across-all-18-considerations) explains the research scope.

## Source layout

[api.go](api.go) exposes the public Go API. The [commands](cmd) use it for compilation and offline search.

- [program](program) resolves structured sources and builds programs using the [language core](core).
- [Evolve](evolve) is the optimizer for structured programs. Its rules combine native transformations. The [offline command](cmd/axi-evolve) searches, measures and ranks candidates. The backend emits the instructions for a requested recipe.
- [maps](maps) checks array operations and generates their target implementations.
- [aim](aim) owns metadata, cost profiles, selection and inspection.
- [native](native) encodes instructions and writes the executable with the [common runtime](common).
- [internal](internal) holds shared source loading and test helpers.

## When optimization runs

For structured files, `axic` looks for the nearest [project operation index](../evolve/README.md) starting at the source directory. It checks matching operations and emits the chosen implementation without a search. Without an index it uses direct lowering. Use `-recipe core-0` to request direct code explicitly. The source-only Go API has no path for discovery and keeps its direct default. Evolve prepares one checked program for a search. Workers share that read-only input across recipes and rounds. Measurements of standalone build costs still launch independent compilations.

A build with a selection file verifies the identities of the saved finalists and applies the eligible winner. It reuses the code produced during verification. No timing or search runs at application startup. Reuse across edits to the source is a separate [incremental compilation goal](../guide/TODO.md#incremental-compilation).

## Standalone programs

Build the compiler once with Go 1.22 or later. These commands start in the repository root.

```sh
mkdir -p benchmarks/line_index/build
(cd compiler && CGO_ENABLED=0 go build -trimpath -o ../benchmarks/line_index/build/axic ./cmd/axic)
cd benchmarks/line_index
build/axic -o build/offsets axi/cli.axi
printf 'a\n\nb' | build/offsets
build/axic -emit proof build/offsets
```

A single `axic` binary contains the [common runtime](common), x86-64 instruction encoder and ELF writer. The standalone entry must be `fn main() -> i32`. The `-o` mode allows `-recipe` and `-cpu avx2`. Measurements for a hosted function do not transfer to a standalone executable. Plain assembly output retains the host ABI for interoperability and C23 comparisons.

### Compile inside Docker

Run these commands from the repository root in a POSIX shell with Docker set to Linux containers. The [build stage](Dockerfile) provides Go. The final image contains only `/axic`. The source is mounted read-only and the compiler writes the executable to the host's build directory.

```sh
docker build --platform linux/amd64 -t axi-compiler:local compiler
mkdir -p benchmarks/line_index/build
docker run --rm --network none --platform linux/amd64 --user "$(id -u):$(id -g)" \
  -v "$PWD/benchmarks/line_index/axi:/src:ro" \
  -v "$PWD/benchmarks/line_index/build:/out" \
  axi-compiler:local -o /out/offsets /src/cli.axi
printf 'one\n\nthree' | docker run --rm -i --network none --platform linux/amd64 \
  -v "$PWD/benchmarks/line_index/build:/out:ro" \
  --entrypoint /out/offsets axi-compiler:local
```

The program prints 0, 4 and 5 on separate lines. You can also copy just `offsets` into a `FROM scratch` image for Linux x86-64. The compiler emits Linux x86-64 even on another host architecture. On ARM hosts the commands above require [amd64 emulation](https://docs.docker.com/build/building/multi-platform/). Use native hardware for Evolve measurements and enable AVX2 only when the runtime exposes it. The example was tested on Linux x86-64.

## Build and inspect

Use x86-64 Linux, Go 1.22 or later, GNU binutils, GCC with C23 support and Make. Tests and benchmarks prefer `gcc-15` when available and otherwise invoke `gcc`. To select another C23 compiler, set `CC` to its executable. Benchmark builds check the C version and record the compiler and flags in `build/c-profile`. From the repository root, run

```sh
(cd compiler && go test -v ./...)
make -C benchmarks/runs check
make -C benchmarks/record_sort check
make -C benchmarks/ledger check
make -C benchmarks/add_u32 check
cd benchmarks/add_u32
build/axic -emit aim axi/add_u32.axi
build/axic -emit query axi/add_u32.axi
build/axic -emit rust axi/add_u32.axi > build/map.rs
build/axic -emit axi build/map.rs
build/axic -emit verilog axi/add_u32.axi > build/lane.v
```

The test suite runs the generated Rust when `rustc` is available and simulates a composed circuit when `iverilog` and `vvp` are available. Go implements the compiler. The generated kernel uses no Go runtime. The default output is GNU assembly for Linux x86-64 System V, assembled with `as --64` and linked into the caller. There is no C or LLVM intermediate.

## What the graph means

```text
map example(a:u32[n], b:u32[n]) -> unique u32[n]
sum = add.wrap(a, b)
next = add.wrap(sum, b)
out = add.wrap(next, sum)
```

A map reads two contiguous arrays with the same element type and extent. Inputs may overlap. The last binding supplies the only output, written to a disjoint range. Each element is independent. A decimal length can replace all three occurrences of `n`. The two input ports are numbered 0 and 1. Each binding produces the next port. Both uses of `sum` retain the same port. Renaming variables preserves the graph ID.

### Local functions

```text
fn square(x:u32) -> u32
    result = mul.wrap(x, x)

fn squared_difference(a:u32, b:u32) -> u32
    delta = sub.wrap(a, b)
    result = square(delta)

map error_u32(observed:u32[n], expected:u32[n]) -> unique u32[n]
    error = squared_difference(observed, expected)
```

Declare each pure scalar function before its first use. A declaration starts a new scope. The next declaration or end of file closes it. A function takes one or two arguments and returns the final binding. Its arguments, intermediate values and result must share one type. Local bindings can reuse names from other functions. An entry file ends with one exported map.

| Element | Operations | Arithmetic |
|---|---|---|
| `u32` | `add.wrap`, `sub.wrap`, `mul.wrap`, `xor.bits` | Unsigned arithmetic modulo 2³² and bitwise exclusive OR |
| `u32` | `lt.u32(x, y)`, `select.u32(c, yes, no)` | Unsigned comparison returns 1 for less and 0 otherwise. Selection returns `yes` for any nonzero condition and `no` for zero. |
| `f32` | `add.float`, `sub.float`, `mul.float` | Separate binary32 operations under the caller's floating-point environment |

The [unsigned distance example](../benchmarks/abs_diff_u32/axi/abs_diff.axi) represents the C expression `x < y ? y - x : x - y`. Both subtractions are pure and defined even on wraparound. Selection chooses between values that already exist. It cannot guard a memory access or suppress a side effect. Only native code and canonical Axi output support these two primitives so far.

The checker rejects recursion, forward references, missing or unused inputs, duplicate bindings, mismatched types, wrong argument counts and effects outside the grammar. A compiler budget of 65,536 expanded operation and call records across all bodies limits expansion.

Each call expands into the caller's graph. Bind a value once to share it between consumers. The `calls` field of AIM records each helper's name, semantic ID, input ports and inclusive first and result ports. Nested calls can overlap in this index. Canonical Axi and Rust projections flatten the calls. Renaming a helper or spelling out its body preserves the map graph ID.

The native backend reuses registers after the final read of a value. It rejects schedules that require spills. Packed unsigned multiplication, comparison and selection reserve two of the sixteen XMM registers as scratch space. Scalar and vector paths use the same operation order.

The [native ABI](../benchmarks/common/contract.h) passes each pointer followed by its count or capacity in elements. Generated checks reject invalid lengths, null nonempty buffers, overflowing ranges and output aliasing before writing. The caller must supply valid storage and truthful extents. Differential tests exercise the backend. Formal end-to-end equivalence remains open.

## Modules and change impact

An entry can start with `import metrics`. The compiler resolves this to a regular sibling file named `metrics.axi`. A library can import other libraries and must declare at least one `export fn`. An ordinary `fn` stays private to the file. Imported calls use qualified names such as `metrics.squared_difference_u32`. Imports are explicit and local to the file. An import of `metrics` does not put its own imports in the caller's scope.

The resolver accepts identifier names only. It rejects duplicate imports, cycles, symbolic links, the primitive namespaces `add`, `sub`, `mul`, `xor`, `lt`, `select` and nesting beyond 128 libraries. A build checks import structure, declarations and binding syntax throughout the imported files. It type-checks imported bodies as they become reachable. The interface query checks all functions in the requested library, including private helpers, and lists public exports in name order. In Go, use `ParseFile` for an entry and `InterfaceFile` for a library. The string-only `Parse` reads no files.

The [example](../benchmarks/squared_difference/README.md) has two maps that use distinct exports from the same two libraries. Run these commands from the repository root to inspect a change in a temporary copy.

```sh
work=$(mktemp -d)
cp benchmarks/squared_difference/axi/*.axi "$work/"
(cd compiler && go build -o "$work/axic" ./cmd/axic)
(
  cd "$work"
  ./axic -emit interface squares.axi
  ./axic -emit deps u32.axi
  ./axic -emit aim -out-dir before u32.axi f32.axi
  sed -i 's/mul.wrap/add.wrap/' squares.axi
  ./axic -emit affected -module squares.axi before/*.aim.json
)
```

| Query | What it reads | What it answers |
|---|---|---|
| `-emit interface` | Library and dependencies | Which functions can another file call, and with what types? |
| `-emit deps` | Entry, AIM JSON or native object | Which functions contribute to the map, and who calls each one? |
| `-emit affected -module LIBRARY` | Current library and previous native objects or AIM records | Which previous callers use changed or removed exports? |

A signature ID covers the scalar contract version, arity and element type. A body ID also covers the flattened operations and their edges. In this example the change replaces squaring with doubling. The signature stays valid. The old `error_u32` includes the old body through `metrics.squared_difference_u32`, so it must be rebuilt and rechecked. The floating-point map has no changed dependency. Adding a parameter instead reports a signature change even when the previous caller no longer compiles.

Compare records from the same module directory. Module names have local scope. The report indexes calls recorded in the previous graph and assumes trusted compiler metadata. It cannot certify a whole build as current or detect independent edits to the entry file. The compiler checks each requested entry again. With `-out-dir`, identical output files retain their timestamps so downstream tools can skip unchanged work. If an entry fails to compile, the batch publishes no results.

## Selection and evidence

For experiments, `-recipe` selects `scalar`, `sse2-exact` (known multiple of eight) or `sse2-tail` (eight elements per iteration followed by a scalar remainder). The optional `sse2-mask` recipe keeps a comparison in the processor’s mask representation when every use tests it as a condition. Other uses require a numeric 0 or 1. The compiler rejects this recipe if no comparison qualifies. The [`sse2-negate` recipe](../benchmarks/abs_diff_u32/README.md) can also eliminate an opposite subtraction. Ordinary compilation uses shape rules unless given a [measurement snapshot](../benchmarks/add_u32/COMPARISON.md#replay-a-decision).

AIM is a JSON record in a non-allocated ELF section named `.axi.aim`. The selection query omits the graph body. The graph ID covers the contract version, type, length, operations and edges. The implementation ID covers the generated assembly including its symbol, before metadata. Unknown costs are null. A snapshot can identify a parent and describe its change. The compiler trusts the supplied trial reports and scope. It checks eligibility and identity, without verifying the measurement process or authenticating the parent. See [the replay tests](maps/compiler_test.go).

Rust export supports unsigned maps with slices. Import accepts the exact emitted subset and rejects edits outside it. Rust requires exclusive access to the full mutable slice. Verilog implements one combinational unsigned lane. The controller still owns array bounds, storage, sequencing and alias checks. Simulation covers example inputs. FPGA synthesis and measurements remain open.

## Inspect a decision without the model

For a native example run these commands from the repository root.

```sh
cd compiler
file=../benchmarks/squared_difference/axi/u32.axi
go run ./cmd/axic -emit contract "$file"
go run ./cmd/axic -emit impact -port 2 "$file"
go run ./cmd/axic -emit query "$file"
```

Port 2 holds the result of subtraction. The square at port 3 reads it twice. The impact query returns one consumer, and the graph records both input edges. The query leaves timing unknown until a compatible measurement exists.

### Optional external regions

The same AIM selector handles native kernels and explicitly described external regions. A region file declares two inputs, an ordered graph, one output, an effect boundary, a fallback and implementation identities. The compiler validates edges, reachability and declared identities. It trusts the adapter to describe the actual runtime and supply truthful trial results. Opaque foreign operations cannot be emitted as machine code.

From the repository root, run

```sh
cd compiler
dir=../experiments/retrofit/examples/readout
scope=$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["targets"]["x86-64"]["scope"])' "$dir/evolve/readout.selection.json")
go run ./cmd/axic -emit impact -port 195 "$dir/prefill.region.json"
go run ./cmd/axic -emit explain -scope "$scope" -snapshot "$dir/evolve/readout.selection.json" \
  -usage "$dir/evolve/readout.usage.json" "$dir/prefill.region.json"
```

Python here only reads a JSON string. Alternatively, `go test -run 'TestPublishedDecisions|TestReadoutDecision' ./maps` replays the checked-in decisions entirely in Go. The example uses a frozen historical scope. It makes no claim that another machine has those timings.

| Query | Result |
|---|---|
| `-emit aim` | Versioned record with graph, symbol, boundary, checks, obligations and selected costs |
| `-emit proof` | [Program checks](PROGRAMS.md#inspect-the-evidence), caller obligations, numerical guards and validation status |
| `-emit contract` | Read and write permissions, element type, extent, assumptions, runtime checks and failure behavior |
| `-emit impact -port N` | The value's producer, direct consumer ports and operations, transitive dependents and final output |
| `-emit query` | Selected implementation, reason, measured costs, scope and optional usage projection |
| `-emit rewrite` | Conditional zero-product plan and unused ports for the [supported delta region](../experiments/retrofit/DELTA.md) |
| `-emit explain` | Candidate scores, rejection reasons, policy, prior snapshot and change |

Read a single native `.o` or exported `.aim.json` directly for inspection. Use the original delta region for `rewrite` and the source and snapshot for `explain`. Inspection checks the schema, dependency graph and semantic identity. It does not authenticate the file. The full trial list stays in the snapshot. Supply source and snapshot to rerank or explain candidates.

On the [first recorded Qwen graph](../experiments/retrofit/examples/prefill/evolve/prefill.result.json), port 188 feeds both the gate and up projections. Its focused dependency answer used 141 Qwen tokens, the selection query used 418 and the full AIM record used 3,390. These counts measure serialized inputs with no special tokens. They omit the cost of discovering the port and any follow-up edit or verification.

## Evolve policies

The [offline program search](../benchmarks/common/README.md) uses the Go command `axi-evolve` to measure candidates and the same selection logic as `axic` to rank them.

All policies exclude failed or conflicting checks, stale implementations and unmet preconditions before comparison. Unknown costs are null. A positive timing is required for execution-based choices.

- `execution/v1` minimizes the measured time per element for a declared target and workload.
- `weighted-geometric/v1` ranks the `machine/v2` and `task/v2` profiles by the weighted geometric mean of cost ratios. Each cost with positive weight must be positive. See the [weights and selection rules](../benchmarks/common/README.md#how-evolve-ranks-candidates).
- `weighted-ratio/v1` uses a snapshot's optional `profile`. Set `reference` to an eligible recipe and `weights` to nonnegative metric weights summing to one. Required reference values must be positive. An optional `max_peak_bytes` rejects missing or excessive memory measurements.
- `lifetime-ns/v1` uses an external `-usage` plan tied to the exact execution snapshot. It compares one-time costs, session costs and execution costs over the expected number of runs. A missing overhead disqualifies the recipe. Ties favor the reference. Changing the plan creates a new decision ID and preserves the parent. Omit the plan to restore the earlier ranking.

The plan's element unit must match the measured scope. In the readout record one element is one request. A new measurement needs its own plan. See [the cost model](../guide/DESIGN.md#cost-over-repeated-runs).

## Parallel compilation

From the repository root, run

```sh
(cd compiler && go run ./cmd/axic -j 8 -out-dir "$(mktemp -d)" \
  ../benchmarks/squared_difference/axi/u32.axi ../benchmarks/squared_difference/axi/f32.axi)
```

Independent input files use up to `-j` workers, defaulting to Go's current parallelism. A single graph still uses one worker. Multiple code outputs require distinct destination names. For metadata, omit `-out-dir` to receive one JSON record per input in argument order. The worker count is independent of the model's PyTorch thread setting.
