# Element-wise addition of unsigned 32-bit arrays

This is the first baseline for the [Axi operation contract](../../guide/DESIGN.md#one-operation-from-contract-to-code). The same executable checks and measures two GCC builds and the native output of the [Axi compiler](../../compiler/README.md).

## Layout

Each operation has a directory under `benchmarks/`. Within an operation, keep language implementations in separate directories and share the checks, inputs and measurements.

- [axi/add_u32.axi](axi/add_u32.axi) defines the map compiled directly to x86-64.
- `c/add_u32.c` implements revision 1. GCC builds the same source twice to isolate the effect of automatic vectorization.
- `../common/contract.h` defines the call boundary for native comparisons. The runner links each variant under a separate symbol. Future languages may use a thin adapter with the same argument order and status codes.
- `../common/check.c` applies the same contract tests to every variant. Keep expected outputs independent of compiler optimization.
- `build/` contains local artifacts excluded from version control.

## Evolve

`make evolve` checks the scalar and SSE2 recipes, updates [the results](axi/evolve/add_u32.result.json) and replays the local choice. Use `make replay` for the [published decision](axi/evolve/add_u32.selection.json). Use `make history` to see previous trials.

## Contract

For equal-length input arrays, write the unsigned 32-bit sum of each pair modulo 2³². Inputs may overlap each other. The written range must be disjoint from both input ranges. Output capacity is expressed in elements. Only the first `n` elements are written.

Return 0 on success. Empty input succeeds without dereferencing any pointer. Return 1 before writing for inconsistent lengths, insufficient capacity, null nonempty buffers, unrepresentable ranges or forbidden overlap.

The C implementation targets flat-address Linux systems. A caller must supply valid aligned storage for the declared extents. A pointer and count cannot establish actual allocation size, lifetime or permissions. Both targets check the foreign call boundary. The Axi compiler also checks graph structure before emission.

## Checks

Use x86-64 Linux, GNU Make, GCC with C23 support, GNU binutils and Go 1.22 or later. Run from the repository root.

```sh
make -C benchmarks/add_u32 check
make -C benchmarks/add_u32 sanitize
```

The second command uses AddressSanitizer and UndefinedBehaviorSanitizer in a separate build directory. Sanitizers instrument the C code. The assembly is covered by the shared contract checks only. The checks cover wraparound, input sharing, output sentinels, lengths 0 through 257, and rejected calls with unchanged storage.

## Timing

See the [Axi and C comparison](COMPARISON.md) for the recorded results and replay command, and the [first C measurements](BASELINE.md) for the original baseline.

```sh
make -s -C benchmarks/add_u32 bench
```

The runner validates all three variants before timing. It writes diagnostics to standard error and a CSV table to standard output. To save the table locally after the checks, run the following command from the repository root.

```sh
make -s -C benchmarks/add_u32 bench > benchmarks/add_u32/build/results.csv
```

Both C variants use GCC at `-O3` without link-time optimization. The scalar build also sets `-fno-tree-vectorize`. All three symbols share the same caller and buffers. Each invocation includes its own argument checks. Data generation, output initialization and verification are outside the timed interval.

For each length the runner warms up each variant for one batch, then measures twelve batches per variant using a monotonic clock. The starting variant rotates every trial. A batch performs as many complete calls as fit in 2²³ element additions. After each batch the runner checks the output, both inputs and an end sentinel.

The CSV reports minimum, median and maximum nanoseconds per element and throughput derived from the median. Arrays are reused and aligned to 64 bytes. The input values are deterministic. These measurements describe a single-threaded repeated workload. Use separate inputs to evaluate any later optimization search.
