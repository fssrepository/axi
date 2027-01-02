# Count line feeds in a file

The [Axi port](axi/counter.axi) and [C23 reference](c/count.c) accept a byte path and count LF bytes. A final unterminated line adds no LF. Both open once, read in 16 KiB blocks, retry interrupted reads and close before returning. They preserve the first error as a negative Linux error number. The Axi compiler emits cleanup on an early return. The [file owner rules](../../compiler/PROGRAMS.md#owned-files) also cover exclusive creation and writes.

## Run the standalone command

From this directory, build with Go on Linux x86-64 or use the [compiler container](../../compiler/README.md#compile-inside-docker). Supply the path on standard input without a trailing delimiter. The [command](axi/cli.axi) prints a decimal count. For a file error it exits with the positive error number.

```sh
make cli
printf %s axi/counter.axi | build/file-count
wc -l < axi/counter.axi
build/axic -emit proof build/file-count
```

## Compare implementations

Use the [benchmark toolchain](../common/README.md) to reproduce the hosted function measurements.

```sh
make check
make replay SNAPSHOT=axi/evolve/count.selection.json
make qualify SNAPSHOT=axi/evolve/count.selection.json
make evolve
```

The [harness](check.c) checks 144 cases per implementation. These include four path or read errors, all lengths from 0 to 128, nine lengths around 2,048, 16,384 and 32,768 bytes, and two checks on a 1 MiB file. The last check uses a separate count computed while generating the data. The [compiler tests](../../compiler/program/file_test.go) also cover a file opened as descriptor zero, exclusive creation, closed handles, noncopyable owners, block exit, dense matches and a slice ending at a protected page.

The direct compiler recognizes a byte equality test with a single counter increment. It counts 16 bytes at a time with SSE2. Evolve can unroll to 64 bytes or accumulate four independent groups before combining them every 2,048 bytes. Each lane sees at most 128 matches before widening. The suffix uses only complete vectors followed by individual bytes. The two tuned C controls implement the same strategies using SSE2 intrinsics.

## Recorded comparison

On an i5-1335U running Linux x86-64, a guided search of 34 implementations chose `core-262144`. It took 13.5% longer than the fastest C control on reserved input. A [full search](axi/evolve/count.result.json) checked 94 more distinct implementations, and the next guided search reused all 128. The [saved selection](axi/evolve/count.selection.json) was `core-524872`. These are separate qualification runs.

| Implementation | Median ns per byte | Range |
|---|---:|---:|
| C23 loop | 0.1644 | 0.1592–0.1763 |
| C with 64-byte groups | 0.0532 | 0.0505–0.0655 |
| C with 2,048-byte groups | 0.0557 | 0.0519–0.0602 |
| Direct Axi | 0.0649 | 0.0615–0.0715 |
| Selected Axi | 0.0493 | 0.0477–0.0595 |

In this run the selected time was 7.4% below the fastest C median and 24.0% below direct Axi. The ranges overlap. The C compiler was GCC 15.2 with `-std=c23 -O3 -fno-lto`. Each of ten timed samples includes eight complete opens, reads and closes of a warm 1 MiB file. The harness rotates order, using seed 17 for search and 991 for qualification. Compilation, search, data generation, CLI startup and output formatting are outside the timed interval. These numbers measure the cached workload on this host.
