# Axi and C on the same add_u32 contract

At 1,024 elements the median time per element was 0.06185 ns for Axi and 0.06925 ns for optimized C. This is about 10.7% less time on this repeated workload. The two largest sizes had overlapping ranges. These observations apply to one operation on one shared host. They establish neither a general language advantage nor inference savings.

## Execution

Source `8f73f2e`, Intel Core i5-1335U, Linux 6.8, powersave governor, normal scheduling without pinning. GCC 11.4.0 with `-O3 -fno-lto`, Go 1.26.2 for the compiler and GNU as 2.38 for Axi. The [shared harness](README.md#timing) checked all three variants before measurement, then rotated the starting variant across 12 batches per size. The optimized C and Axi columns come from the same runner. The [earlier C baseline](BASELINE.md) was a separate run.

Values are median [minimum, maximum] in nanoseconds per element, including argument checks.

| Elements | GCC optimized | Axi `sse2-tail` |
|---:|---:|---:|
| 8 | 0.45484 [0.43719, 0.51319] | 0.34075 [0.32819, 0.35133] |
| 9 | 0.42892 [0.41649, 0.44087] | 0.32607 [0.31032, 0.33961] |
| 1,024 | 0.06925 [0.06754, 0.07137] | 0.06185 [0.05826, 0.06638] |
| 65,536 | 0.10170 [0.09612, 0.13314] | 0.09926 [0.09570, 0.12921] |
| 1,048,576 | 0.47515 [0.30705, 1.58850] | 0.42565 [0.30851, 2.09499] |

## Compilation

For each source-to-object command, time one warm-up and discard it, then rotate the starting command across 12 timed builds. Use a monotonic wall clock around process creation through exit. For Axi include writing the assembly file and running the assembler. Both compilers were already built. Linking and the benchmark harness are excluded.

| Build | Median [min, max] in ms |
|---|---:|
| GCC optimized | 32.243 [22.659, 37.971] |
| Axi `scalar` | 5.500 [4.680, 8.406] |
| Axi `sse2-tail` | 6.835 [4.685, 8.903] |

From `benchmarks/add_u32`, run `make check` once. The measured commands for the optimized comparison are

```sh
gcc -std=c17 -Wall -Wextra -Wpedantic -Werror -O3 -fno-lto -Dadd_u32=c_optimized -c c/add_u32.c -o build/measure-c.o
build/axic -recipe sse2-tail axi/add_u32.axi > build/sse2-tail.s
as --64 build/sse2-tail.s -o build/sse2-tail.o
```

For the scalar trial, substitute `scalar` for `sse2-tail` and link that object in place of `build/axi.o` in the [runner](Makefile). The scalar Axi run measured 0.28836 [0.27182, 0.33362] ns per element at length 1,024. This comparison covers a tiny grammar and a single translation unit. Incremental builds, memory, AI tokens, context and held-out selection quality remain unmeasured.

## Replay a decision

[The snapshot](axi/evolve/add_u32.selection.json) preserves the two Axi trials at length 1,024. From `benchmarks/add_u32`, run

```sh
make check
build/axic -snapshot axi/evolve/add_u32.selection.json \
  -scope i5-1335U/linux-6.8/powersave/add_u32-n1024-warm-v1 \
  -emit query axi/add_u32.axi
```

The `execution/v1` policy chooses `sse2-tail` by the lowest checked execution time. Omit `-emit query` to reproduce the assembly. Compilation time is reported separately. A failed trial, missing timing, stale implementation or unmet shape requirement cannot win. A mismatched graph, target or explicit scope fails the build.

The scope is a caller declaration. Replaying a historical choice on another host does not validate its timings there. The generated kernel still accepts dynamic lengths. The decision has evidence only for the declared workload.
