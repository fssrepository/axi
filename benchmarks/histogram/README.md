# Byte histogram

The [Axi function](axi/histogram.axi) returns a record containing 256 counters by value. For each input byte it increments one counter. The compiler checks both indices. The loop condition protects the input access and every possible byte fits the table. The result has the [C23 layout](c/histogram.h) of 256 consecutive 64-bit counters.

## What Evolve can change

A long sequence of equal bytes repeatedly updates the same address. The [compiler](../../compiler/core/histogram.go) recognizes a private table with no intermediate observers and offers one, two or four tables. With four, successive bytes increment different tables. Each extra table starts at zero and consumes 2 KiB of stack. Corresponding counters add modulo 2⁶⁴, preserving existing values and wraparound. Merging happens before the final incomplete group. With fewer than 256 remaining bytes the split variants use the original table directly.

The compiler can also group eight input bytes at a time. Evolve combines grouping and layout with other native rules and ranks distinct implementations. It leaves the source, external record layout and caller unchanged. Extra reads, different indexing or other effects in the loop disable the transformation. [Standalone tests](../../compiler/program/histogram_test.go) cover nonzero starting indices, an overflowing counter, adjacent fields and stack limits.

## Reproduce

Run on x86-64 Linux with Go, GNU binutils, Python 3 and a C23 compiler.

```sh
make check
make evolve
make qualify SNAPSHOT=axi/evolve/histogram.selection.json
build/axic -emit proof build/selected.o
```

[Verification](check.c) builds an independent cumulative expectation and compares every bin for every prefix from 0 to 4,096 of four inputs. These are pseudo-random bytes, repeated 255, a cycle through all bytes and approximately 75% zeros. Every one of nine candidates passed all 16,388 comparisons. This is differential testing. Full equivalence remains unproven.

The [search](axi/evolve/histogram.result.json) used seed 17 and selected [core-671088640](axi/evolve/histogram.selection.json) with four tables and eight bytes per group. Search and build took 3.87 s locally. The independent replays used seed 991 for random and skewed inputs. The two deterministic inputs repeat unchanged. Each replay used a warm-up and ten batches of 64 calls on 4,096 bytes, rotating implementation order. Output validation ran outside the timed interval. The machine was a Linux i5-1335U using GCC 15.2 with `-std=c23 -O3 -fno-lto` for the [C controls](c/histogram.c).

| Implementation | First median ns/byte | Repeat median ns/byte |
|---|---:|---:|
| Direct Axi | 0.81953 | 0.85383 |
| C23 scalar | 0.80860 | 0.86996 |
| C23 unrolled | 0.80775 | 0.88360 |
| C23 two tables | 0.50304 | 0.54091 |
| C23 four tables | 0.34237 | 0.38263 |
| Selected Axi | 0.33979 | 0.34181 |

The selected Axi median was 58.5% and 60.0% below direct Axi. Its lead over the fastest C control varied from 0.8% to 10.7%. The first timing ranges overlapped. Repeated keys favor splitting, and the extra space and merge may cost more on other distributions.
