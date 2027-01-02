# Axi Evolve on unsigned distance

The [Axi function](axi/abs_diff.axi) computes the absolute difference of two unsigned 32-bit integers. Compare it with the [C reference](c/abs_diff.c). Both must match an independent signed 64-bit calculation, including when a difference exceeds the signed 32-bit range.

From this directory use GNU Make, Go, GCC with C23 support, GNU binutils and Python 3 on x86-64 Linux.

```sh
make -j check
make evolve
make history
make replay SNAPSHOT=build/abs_diff.selection.json SCOPE=local/abs_diff-u32-n1024-warm-v1
make replay
```

1. The check runs the same boundary and output checks on every implementation.
2. Evolve builds four Axi recipes. It times new implementations and the C control in rotating order. Matching trials in the [local history](../runs/README.md#what-the-next-search-remembers) are reused. The map harness aborts a failed batch before recording it. Only native Axi trials at 1,024 elements enter the snapshot. The compiler checks the graph, recipe, implementation and declared scope before choosing the lowest eligible median. The runner links and checks the selected object before publishing the local snapshot. Use `make history` to inspect previous trials. The most recent timing batch writes the C comparison and all sizes to `build/measurements.csv`.
3. The first replay uses the local snapshot without another timing run. Set a distinct `LOCAL_SCOPE` when measuring for another environment and supply it as `SCOPE` on replay.
4. The last replay uses the [published snapshot](axi/evolve/abs_diff.selection.json). Inspect the selected object's AIM record with `build/axic -emit aim build/selected.o`.

The recipes are compiler rules. The search compares the available rules. It does not invent a new transformation. The mask recipe skips conversion to 0 or 1 for a comparison used exclusively as a condition. The negate recipe also recognizes opposite wrapping differences. If the true branch has no other use, the compiler can drop it. For the other difference d and a mask m of all zeros or all ones, `(d ^ m) - m` gives d or its unsigned negation. A free register can hold the comparison constant outside the loop.

## One recorded run

Core i5-1335U, Linux 6.8, powersave, GCC 11.4.0 with `-std=c17 -O3 -fno-lto`. Each batch called the same checked function 8,192 times on warm arrays. Times include call and buffer checks. The shared runner measured 12 batches per variant after warm-up.

| Implementation | Median ns per element | Minimum–maximum |
|---|---:|---:|
| C control | 0.16228 | 0.15808–0.16567 |
| Axi scalar | 0.95473 | 0.93500–0.97151 |
| Axi SSE2 with tail | 0.23662 | 0.23024–0.24117 |
| Axi SSE2 with mask | 0.19852 | 0.19341–0.20134 |
| Axi SSE2 with conditional negation | 0.15015 | 0.14088–0.15528 |

At this size the selected implementation used 36.5% less time than the original vector loop and 7.5% less than C. These measurements cover this operation and machine only. They exclude search time. The snapshot records the number of checked timed batches. The checks do not prove equivalence on all inputs.
