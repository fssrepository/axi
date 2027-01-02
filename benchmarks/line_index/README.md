# Byte offsets of text lines

The [Axi command](axi/cli.axi) reads standard input until EOF and prints the starting byte position of each line in decimal. The [C23 command](cli/main.c) uses the same interface. The Axi executable uses the [common runtime](../../compiler/common) and Linux x86-64 system calls. Build it alone with `make build/offsets`. The separate C23 control uses libc.

```sh
make cli
printf 'one\n\nthree' | build/offsets
printf 'one\n\nthree' | build/offsets-c
build/axic -emit proof axi/cli.axi
```

Both print 0, 4 and 5 on successive lines. A blank line counts. A final LF creates no extra line. CR and non-ASCII bytes count toward offsets. A NUL byte makes the entire input invalid. Empty input produces no output.

| Exit status | Meaning |
|---|---|
| 0 | All offsets written |
| 1 | Invalid text, allocation failure or size limit |
| 2 | Read failed |
| 3 | Write returned an error or made no progress. Earlier bytes can remain visible. |

The command borrows descriptors 0 and 1, retries short transfers and treats negative results as errors. It inherits the process signal policy. It reads at most 4,096 bytes at a time into a fixed buffer. The [block scanner](axi/blocks.axi) takes and returns a two-field `Cursor` by value. After each LF the next byte is a possible start, even at a block boundary. EOF discards a pending start at the input length. A NUL suppresses all output and the command drains the remaining input so a later read failure can still return status 2. It retains offsets until validation finishes, so storage grows with the number of lines. The command does not open a path or recover from individual system error codes.

The C23 command and the old and new Axi commands were checked against expected output and exit status on 84 inputs including invalid data and boundaries around 4,096 bytes. On one 16 MiB line of `x` bytes, GNU time reported a peak resident set of 163,712 KiB for the previous Axi command at `f3c6295` and 128 KiB for the block version. These are process measurements on one machine. The [stream tests](../../compiler/program/stream_test.go) also cap individual allocations at 64 KiB for a one MiB line.

## Index contract

The [shared Axi module](axi/index.axi) and [C function](c/lines.c) accept readable input and disjoint writable output. On success, the first returned-count slots contain, in increasing order, every index `i < length` where `i == 0` or `text[i-1] == 10`. Remaining slots stay unchanged. Insufficient capacity, invalid text or failed growth return the maximum unsigned 64-bit value and leave all slots untouched. The Axi owner starts empty, grows to eight slots and doubles when full. Normal exits release it.

[Checks](check.c) include all byte sequences over LF, NUL and `x` up to length seven, with two capacity choices, plus a null empty input and four 8,192-byte cases. An independent oracle inspects the preceding byte. [Fault tests](../../compiler/program/buffer_test.go) inject allocation failures at each of five growth points. [Command tests](../../compiler/program/stream_test.go) cover short reads and writes, zero progress, error exits, large input and cleanup. The compiler reports checked bounds and caller obligations. General functional equivalence remains unproven.

## Evolve and C23

Use the [shared tools](../common/README.md) with GCC OpenMP support. The benchmark measures the index function including allocation, validation and output copying. The command's stream transfers and decimal formatting are separate.

```sh
make check
make evolve
make qualify
make compile-times
build/axic -emit proof build/selected.o
```

A direct byte search checks the range before loading. Evolve can select `memchr` independently for searches that stop at a match and searches that advance past it. The compiler also recognizes prefix copies. On out-of-range copies it performs only the valid prefix before trapping, preserving earlier writes.

### Saved files

| File | Purpose |
|---|---|
| [lines.result.json](axi/evolve/lines.result.json) | Evolve automatically reads and updates the search history for each workload, target and machine. |
| [lines.selection.json](axi/evolve/lines.selection.json) | Replays the published x86-64 and AVX2 decisions for the comparison below. |
| `build/lines.selection.json` | Keeps the latest successful local decision for each target. |

Use `make evolve AXI_CPU=avx2` on an AVX2-capable host. A [resumed search](../common/README.md#resuming-a-search) may select a different recipe from the published comparison. Use `make replay` with the same CPU setting for the local decision.

## Packed offsets

The [compiler](../../compiler/core/offsets.go) recognizes a loop that records the current field start, increments the output count and skips past a constant byte separator. The original loop handles growth and failures. Once the guards pass, the new rule compares 64 bytes at a time using four SSE2 vectors or two AVX2 vectors. The set bits of a 64-bit mask identify separators in order. The fast path stops at the smallest applicable capacity and returns to the original guards. It processes a short suffix without reading past the end.

The [second C23 control](c/packed.c) uses the same block size and instruction set. It keeps unused mask bits across reallocations. Both C implementations preserve the original allocation policy, NUL check, copy and failure behavior. Each search completes parallel verification before serial timing, warms up for at least 5 ms, rotates the order and averages four batches per sample. The [boundary tests](../../compiler/program/offsets_test.go) also use separator 255, a protected page after the input, unaligned starts and output limits inside blocks.

The new rule doubles the number of distinct implementations on this example from 512 to 1,024. The final guided searches selected [`core-131071`](axi/evolve/lines.selection.json) from 47 candidates on the default target and [`core-130783`](axi/evolve/lines.selection.json) from 64 on AVX2. They reused 19 and 21 earlier execution trials respectively. The two entries retain the `machine/v1` finalists and direct reference. Replay them from this directory on a compatible Linux x86-64 host.

```sh
make qualify SNAPSHOT=axi/evolve/lines.selection.json
make qualify AXI_CPU=avx2 SNAPSHOT=axi/evolve/lines.selection.json
build/axic -emit proof build/selected.o
```

The following replay used an i5-1335U, Linux 6.8 powersave and GCC 15.2 with `-std=c23 -O3 -fno-lto -fopenmp`, adding `-mavx2` for the AVX2 comparison. Each cell gives median ns per byte over ten samples after warm-up. Each sample rotates the four implementations over 16 batches of sixteen 8,192-byte inputs with an expected LF frequency of one in 64 bytes.

| Target and inputs | Direct Axi | C23 memchr | C23 packed | Selected Axi | Time saved vs faster C |
|---|---:|---:|---:|---:|---:|
| SSE2, seed 391 | 0.660578 | 0.125592 | 0.108020 | 0.064422 | 40.4% |
| AVX2, seed 391 | 0.657657 | 0.105318 | 0.068311 | 0.050120 | 26.6% |
| SSE2, fresh inputs | 0.655647 | 0.136294 | 0.082174 | 0.072887 | 11.3% |
| AVX2, fresh inputs | 0.642450 | 0.127086 | 0.085041 | 0.073147 | 14.0% |

The standard replay uses seed 391, which we consulted during development. For the last two rows we froze both decisions before testing fresh seeds. In a separate build of [the runner](check.c), we called `prepare(32771u + t * 8191u)` at the start of each replay round, outside the timer, with round zero for warm-up. Selected Axi beat packed C in all ten pairs per target. The ranges overlap on fresh inputs. This comparison covers one distribution and machine. Different line lengths, inputs and hosts can change the ranking. The compiler reports the packed path's guard and still marks general equivalence as unproven.

## Earlier scalar and library searches

On an i5-1335U, Linux 6.8 powersave, GCC 15.2 used `-std=c23 -O3 -fno-lto -fopenmp`. The C control uses `memchr` and `memcpy`. The initial 256 implementations expanded to 512, with 128 per pair of search choices. Each passed 6,565 cases. The extension reused 256 earlier execution trials and measured 256 more. The changed compiler triggered new build and memory measurements for all 512. A subsequent search reused all measurements in 0.65 seconds.

The local machine profile selected `core-16458`, using `memchr` at both sites. Replay changed the seed from 83 to 391. Each of ten samples after warm-up averages twelve rotating batches of sixteen 8,192-byte inputs with an expected LF frequency of one in 64 bytes.

| Implementation | Median ns per byte | Observed range |
|---|---:|---:|
| Direct Axi | 0.648418 | 0.642642–0.667346 |
| Selected Axi | 0.158351 | 0.140528–0.169069 |
| C23 | 0.123343 | 0.115417–0.139127 |

Selected Axi took 75.6% less time than direct Axi and 28.4% more than C. The speed check failed. The snapshot stays local. A fresh search can select a different implementation.

### Guided search versus full enumeration

Before the packed offset rule the compiler had 16 switchable rules. On this program seven local instruction rewrites affect the output, giving 128 combinations. The two byte-search switches give four ways to handle the two scans. Their combinations produced 512 distinct assembly implementations here. The search has no fixed quota of 512.

A fresh [guided search](../common/README.md#how-evolve-chooses-what-to-try) under `machine/v1` tried 11, 17, 13 and 7 new implementations in successive rounds. Each round warmed up for at least 5 ms after checking the candidates and rotated the timing order across ten samples. The four rounds took 5.74 seconds including replay with tools already built. An unchanged repeat took 0.30 seconds and produced the same snapshot.

Running `make evolve EVOLVE_SEARCH=full` in the same scope reused those 48 results and took another 43.39 seconds to evaluate the remaining 464. All 512 passed the 6,565 cases. The full search improved the weighted score from 0.3356 to 0.2811. Returning to guided search reused all 512 and kept the new winner.

For a paired comparison we linked both saved selections under separate symbols with direct Axi and C23. The four implementations used the reserved seed 391 in one process, rotating over 16 batches per sample. These medians and ranges cover ten samples after warm-up on the same laptop.

| Implementation | Median ns per byte | Observed range |
|---|---:|---:|
| C23 | 0.147367 | 0.139786–0.159151 |
| Full search · `core-16762` | 0.180718 | 0.173374–0.188860 |
| Guided search · `core-16386` | 0.191753 | 0.183141–0.197832 |
| Direct Axi | 0.691159 | 0.656723–0.834787 |

Guided search measured 90.6% fewer implementations. Its selection took 6.1% more time per byte than the full-search selection, which took 22.6% more than C. Both missed the speed target. The two leaders can reach a local minimum while better combinations remain unexplored.
