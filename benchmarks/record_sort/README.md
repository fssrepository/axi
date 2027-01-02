# Stable sorting of records

The [Axi program](axi/sort.axi) asks a [read-only helper](axi/records.axi) for the length of the sorted prefix. It inserts each remaining record after all equal keys. The [C reference](c/sort.c) uses the same algorithm. Direct Axi and the insertion reference sort in place with one temporary record and constant auxiliary space. Axi uses 48 and 32 bytes of fixed local frame space in the two functions. These figures exclude saved registers, evaluation stack and calls.

On Linux x86-64 a row occupies 16 bytes with alignment 8. Its signed key, original position and payload begin at offsets 0, 4 and 8. The [C caller](c/sort.h) checks that layout. The [harness](check.c) checks the byte result against C and independently verifies order, stable ties, record identities and payloads. It checks untouched storage on both sides. Cases include all 3,280 sequences of zero through seven keys from {-1, 0, 1} plus four 64-row patterns including signed extrema. Another 96 cases cover eight lengths from 31 to 1,025, signed extremes, late misses, duplicates and keys exactly inside and outside each range. The harness also calls the sorter with a null pointer and zero length. These tests leave general equivalence unproven.

## What Evolve changes

The source still describes insertion sort. [Evolve](../../compiler/evolve/optimize.go) can select a different algorithm for a checked loop. The [native backend](../../compiler/core/counting_sort.go) requires 16-byte records, a strict signed 32-bit comparison, a private inner index and no other work in the outer loop. It checks the starting prefix before using the faster path. [Tests](../../compiler/program/counting_sort_test.go) cover a key at a different offset, the final index, the saved record and deliberately unsorted prefixes.

The general counting variant finds the minimum and maximum keys and handles up to 256 consecutive values. A second variant counts keys in a 64-value window from 32 below the first key through 31 above it. The paired version checks two keys together and requires even length. It completes one position update before reading the next so equal keys preserve their order.

All three alternatives require 32 to 1,024 rows. A failed guard resumes the original insertion loop before any input record changes. In the counting path the time is O(n + k) for n rows and k slots. Prefix sums assign each key a separate destination range. Scattering in input order preserves ties and copying all 16 bytes preserves payloads. The paired path uses 512 + 16n bytes of extra stack, or 1,536 bytes at n = 64. The fallback retains the quadratic worst case.

## Transfer to a ticket queue

The [ticket queue](transfer/queue.axi) begins with a one-element prefix and sorts by priority. The compiler recognized the operation and reused the paired window rule from this benchmark through the [project index](../../evolve/README.md). It generated a new implementation without searching. Run `make -f transfer/transfer.mk transfer` from this directory to check it against the same four C23 implementations.

On an i5-1335U with GCC 15.2, both runs passed all 3,380 cases per implementation. The first ten-batch median was 1.994 ns per record with the shared rule, 13.949 with direct lowering and 2.059 for the fastest C23 control. A repeat gave 1.578, 13.034 and 1.977 respectively. These measurements cover the 64-record workload in [check.c](check.c). The timing ranges overlap in the first run.

## Reproduce

Run from this directory on Linux x86-64 with Go, GNU Make, GCC with C23 support, GNU binutils and Python 3.

```sh
make check
make qualify SNAPSHOT=axi/evolve/sort.selection.json
build/axic -emit proof build/selected.o
make evolve
make history RECIPE=core-8589934583
```

## Current C23 comparison

All 45 distinct implementations in the [search](axi/evolve/sort.result.json) passed 3,380 cases each. The [published selection](axi/evolve/sort.selection.json) chose the paired window, `core-8589934583`, with 857 native bytes. Search and build took 6.42 s locally. Training used seed 42. A separate replay used seed 173, 128 arrays of 64 records each and keys in −16 through 15. All timed arrays fit the window. This workload measures a favorable distribution for counting sort.

On an i5-1335U running Linux the [C23 controls](c/sort.c) used GCC 15.2 with `-std=c23 -O3 -fno-lto`. Each replay used a warm-up and ten samples of 24 rotating batches each. Input copying and validation ran outside the timed interval. Each value below is the median time per row.

| Implementation | First replay, ns | Second replay, ns |
|---|---:|---:|
| Direct Axi | 13.36920 | 13.37851 |
| C23 insertion | 13.16500 | 13.36499 |
| C23 counting with range scan | 1.98131 | 2.02498 |
| C23 counting with fixed window | 2.28908 | 2.32455 |
| C23 paired window | 1.88694 | 1.91738 |
| Selected Axi | 1.56031 | 1.58318 |

The selected Axi median was 88.3% and 88.2% below direct Axi and 17.3% and 17.4% below the fastest C23 control. The large improvement over direct Axi mostly comes from switching algorithms. Wider key distributions, odd lengths and larger arrays need separate timing.

## Earlier C23 insertion comparison

The previous implementation kept the saved row in a register and could unroll four record moves. Both implementations used insertion sort. All 256 variants passed the original 3,284 cases.

On an i5-1335U running Linux 6.8 in powersave mode, GCC 15.2.0 used `-std=c23 -O3 -fno-lto`. Each median covers ten samples on the reserved inputs. Sizes sum the native function symbols and exclude AIM.

| Implementation | Median ns per row | Minimum–maximum | Native bytes |
|---|---:|---:|---:|
| C | 13.01059 | 12.93652–14.22914 | 183 |
| Direct Axi | 13.10744 | 12.93876–15.67243 | 517 |
| Selected Axi · core-1026 | 11.61497 | 11.22274–14.11396 | 542 |

The selected implementation used 10.7% less time than C and 11.4% less than direct Axi by median. It beat C in all ten paired samples on this workload. Its native code was larger. The first `make evolve` took 1.18 seconds with a built compiler. The next search reused all 256 results. The earlier AIM recorded a search median of 12.37 ns per row. The table comes from the separate replay.

## Historical C17 comparison

On an i5-1335U running Linux 6.8 in powersave mode, GCC 11.4.0 used `-std=c17 -O3 -fno-lto`. The table shows ten independent replay samples per implementation. Code sizes sum native function symbols and exclude AIM.

| Implementation | Median ns per row | Minimum–maximum | Native bytes |
|---|---:|---:|---:|
| C | 12.92719 | 12.84706–15.48021 | 201 |
| Direct Axi | 13.42012 | 13.26852–18.15451 | 517 |
| Selected Axi · core-1026 | 11.63686 | 11.48037–18.06445 | 542 |

The selected median was 10.0% lower than C and 13.3% lower than direct Axi. It beat C in nine of ten samples. The initial `make evolve` took 1.09 seconds with a built compiler. The next search reused all 256 decisions. Search time is separate from execution time.
