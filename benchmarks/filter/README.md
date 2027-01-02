# Filter and sum measurements

The [Axi program](axi/filter.axi) compares binary32 values with a binary32 threshold. It ignores unordered comparisons and values at or below the threshold. It widens each accepted sample to binary64 and adds it to a running sum in input order. The empty result is positive zero. The [C23 version](c/filter.c) defines the same behavior. [Four more C controls](c/controls.c) test a mask, packed SSE, packed AVX2 and fixed-point AVX2.

## Reproduce

Use the [shared tools and cost profiles](../common/README.md) with GCC OpenMP support. Omit `AXI_CPU=avx2` for the default x86-64 target. The optional target requires an AVX2 processor and has a separate snapshot identity. There is no runtime CPU dispatch.

```sh
make evolve AXI_CPU=avx2
make qualify AXI_CPU=avx2
build/axic -emit proof build/selected.o
make replay AXI_CPU=avx2 SNAPSHOT=axi/evolve/filter.selection.json \
  SCOPE=i5-1335U/linux-6.8/powersave/filter-f32-n4096-gcc15-avx2-v2
```

The [checks](check.c) compare 52,872 cases per implementation bit for bit. They cover empty input, exponent boundaries, cancellation, subnormal numbers, infinities, NaNs, vector tails and fallback. The host must provide round-to-nearest with ties to even, gradual underflow and masked exceptions. Status flags are outside this contract.

## When can the compiler change addition order?

Summing 2⁵⁴, 1, −2⁵⁴ and 2 in binary64 gives 2 in that order. Combining the first and third elements first gives 3. The [compiler](../../compiler/core/reduction.go) therefore requires an exact prefix before it can use a parallel result.

- A mask can replace each rejected sample with positive zero before widening. The accumulator starts at positive zero.
- For a positive normal threshold and k = floor(log₂(length)) ≤ 28, limit accepted prefix exponents to at most 28 − k above the threshold exponent. Each binary32 significand needs 24 bits. Even after alignment and addition the sum needs at most 24 + (28 − k) + (k + 1) = 53 bits.
- The AVX2 fixed-point path uses blocks of 128, lengths below 2²⁵ and a positive threshold with biased exponent 1 through 250. At most four alignment shifts give 28-bit terms. Sixteen terms fit in an unsigned 32-bit lane. Widening the block totals keeps the full sum within 53 bits before applying the common scale.

If a guard fails, the program discards any speculative result and starts the ordered loop from zero. It handles the tail in order. The [Proof report](../../compiler/PROGRAMS.md#inspect-the-evidence) distinguishes these guards from the finite checks. Whole-program equivalence remains unproven.

## C23 comparison

On an i5-1335U with Linux 6.8 in powersave mode, GCC 15.2 used `-std=c23 -O3 -fno-lto -ffp-contract=off -fopenmp -march=native`. All 24 distinct AVX2 candidates passed, as did 16 on the default target. Candidate checks run in parallel before timing. The local machine profile selected `core-8264`. Replay used seed 391 instead of 83, a threshold of 0.125 and 16 arrays of 4,096 samples. Each of ten measurements after warm-up averaged 14 rotating batches. Output checks run outside each timed interval.

| Implementation | Median ns per value | Minimum–maximum |
|---|---:|---:|
| C with a branch | 3.359984 | 3.302056–3.405283 |
| Direct Axi | 3.325049 | 3.304029–3.357621 |
| C with a mask | 0.444765 | 0.438399–0.452850 |
| Packed C | 0.263031 | 0.262452–0.265902 |
| AVX2 C | 0.099272 | 0.098196–0.103141 |
| Fixed-point C | 0.092095 | 0.091025–0.092820 |
| Selected Axi | 0.090104 | 0.089211–0.098103 |

Selected Axi took 97.3% less time than direct Axi and 2.2% less than the fastest C median in this run. The ranges overlap and the ordering reversed on another run. A consistent lead over tuned C remains open. The [published snapshot](axi/evolve/filter.selection.json) preserves an earlier execution-only decision, `core-10312`. Local searches leave it unchanged.
