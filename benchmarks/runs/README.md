# Longest qualifying run

Given signed values and a threshold, find the earliest longest continuous run at or above the threshold. For `[5, 6, 1, 7, 8]` and threshold 5, return start 0 and length 2. A missing run returns [0, 0]. A result buffer shorter than two entries must stay unchanged and the function returns failure.

The [C reference](c/runs.c) scans from the start to the end of each run. The [Axi program](axi/runs.axi) counts consecutive matches, calls a [predicate in another file](axi/predicates.axi) and keeps a record of the best run. The next step depends on the previous step. An independent array map cannot express that dependency.

## Reproduce the checks

On x86-64 Linux with Go 1.22+, GCC with C23 support, Python 3 and GNU binutils, run from this directory.

```sh
make check
build/axic -emit aim axi/runs.axi
make qualify SNAPSHOT=axi/evolve/runs.selection.json
make profiles SNAPSHOT=axi/evolve/runs.selection.json
# On an AVX2 host
make profiles AXI_CPU=avx2 SNAPSHOT=axi/evolve/runs.selection.json
```

The [test](check.c) checks 143,364 cases per implementation. These include all 12-element patterns, every 16-element pattern both alone and between partial runs, every position and length from 1 to 64 in a tie test, and four cases at every length from 0 to 1,024. It compares return values and all three output slots, including unwritten storage. This is differential testing. Equivalence remains unproven.

The harness counts executed comparisons per implementation. Evolve supplies the expected total from [search.json](search.json) and rejects a different count before timing. An earlier revision reported 143,364 while executing only 8,196 checks. Its historical result now records 8,196. The new search uses a separate harness revision.

## Current C23 comparison

The [compiler](../../compiler/core/runs.go) recognizes a pure signed threshold predicate and a strict improvement test on a pair of record fields. It can keep the state in registers or compare groups of 16 or 64 values with SSE2. An explicit AVX2 target compares eight values per instruction and restores the original lane order before extracting sign bits. The generic version requires only SSE2. A change to the predicate, tie rule, position calculation or observable writes disables the shortcut.

For a complete group the compiler joins the previous suffix to the new prefix and checks the internal runs. The current winner changes only for a strictly longer run. Short tails and unsupported initial states use the scalar recurrence. The wide SSE2 comparison also uses that fallback at the minimum signed threshold. A contiguous zero initialization of the four loop variables can be performed in registers. Nonzero seeds preserve the source state.

The compiler can intersect a mask of length-k starts with a copy shifted by k to find starts of length 2k. A failed doubling bounds the longest run by 2k−1. When that cannot beat the winner the compiler skips the rest of the block. At length 32 only one contiguous run can remain in a mixed 64-element block. Two such runs with a gap would require at least 65 elements. The lowest and highest set bits then give the start and length directly. [Tuned C23](c/packed.c) includes the same algorithm alongside scalar, 16-element, 64-element, seven-match and eight-step alternatives. The AVX2 controls include a further variant that checks for a run of three before distinguishing singles and pairs.

Evolve can try other lengths between 1 and 32. For example, a 3, 6, 12, 24, 32 sequence extends a 24-element window by eight positions on the last step. A failed extension from 12 to 24 rules out any internal run longer than 23. The exact scan still runs when a shorter run could win. An independent choice delays the start calculation until the prefix improves the best length. Another removes the early check for a winner of length 63 because the final update already checks for strict improvement.

The [output optimization](../../compiler/core/run_output.go) requires a two-slot capacity guard, a zero-initialized record, a checked loop, two stores in field order and the matching return values. This lets a leaf function write the start and length straight from registers. An altered guard, extra effect or changed output keeps the ordinary frame. The tests cover both loop spellings, partial blocks, ties and unwritten output.

### Generated run plans

[Offline Evolve](../../compiler/cmd/axi-evolve/plans.go) can move a probe by one position, remove it or insert a probe halfway across a gap. It starts from the actual reduction emitted by a measured parent. A generated plan can become a parent in the next round. The search also varies independent choices such as output handling and loop alignment. It deduplicates by emitted assembly before testing against C23.

For example, `core-0-runs-1.3.5.12.24.32` tests lengths 1, 3, 5, 12, 24 and 32. The part before `-runs-` encodes other transformations. The [recipe reader](../../compiler/evolve/recipe.go) requires strictly increasing lengths starting at 1 and ending at 32. The [emitter](../../compiler/core/run_masks.go) can extend a length-5 window to 12 by forming length 10 and then extending by two. It branches only at 12 and preserves the length-5 mask for exact recovery on failure. Each shift is at most the length already checked, so no position inside the window is skipped.

A saved plan reproduces these branch points without searching. The compiler checks the target loop before applying it. A different program can inherit the plan through the [operation index](../../evolve/README.md) and must earn its own measurements. To inspect one plan without a search, run the following after `make check`.

```sh
build/axic -recipe core-0-runs-1.3.5.12.24.32 -emit aim axi/runs.axi
```

### Independent profiles

The [published selections](axi/evolve/runs.selection.json) use `core-62740882260000-runs-1.2.6.12.24.32` on x86-64 and `core-88029649698816` on AVX2. Evolve retained 140 generic and 177 AVX2 trials and added 182 and 69 respectively. Of the 251 new implementations, 152 generic and 53 AVX2 implementations used generated plans. Multiple implementations can share a plan. All passed 143,364 cases each.

The generic winner checks lengths 1, 2, 6, 12, 24 and 32. The 2-to-6 step forms length 4 without branching. The AVX2 winner uses the existing paired doubling algorithm. Both write results from registers and defer the early length limit check.

The [cost model](../common/README.md#how-evolve-ranks-candidates) assigns 80% to execution, 10% to compilation and 10% to memory. Each finalist also has to beat the fastest C control and direct Axi in every profile on two consecutive replays. The first four generic finalists missed at least one profile. Continuing in the saved cost order, the fifth missed dense inputs on its repeat and the sixth passed. On AVX2 the first two missed sparse inputs and the third passed.

The table reports **elapsed time relative to the fastest C median** for each profile. Negative values mean less time. These replays were used to choose finalists. They ran on a Core i5-1335U, Linux, GCC 15.2 and C23 with `-O3 -fno-lto`, plus `-mavx2` for the AVX2 comparison. Each replay uses seed 20270102, one warm-up and ten rotating batches. Every batch uses 32 fresh arrays of 1,024 signed integers and makes 1,024 calls per implementation. The harness checks every output after timing.

| Input | x86-64 first | x86-64 repeat | AVX2 first | AVX2 repeat |
|---|---:|---:|---:|---:|
| Balanced, about 50% qualify | −7.5% | −12.3% | −4.4% | −4.2% |
| Sparse, about 10% qualify | −12.0% | −5.8% | −1.4% | −1.2% |
| Dense, about 90% qualify | −3.8% | −3.0% | −13.7% | −16.6% |
| Clustered, values held for 32 positions on average | −10.7% | −8.3% | −0.9% | −2.2% |
| Mixed, equal counts of the other four types | −9.7% | −9.8% | −5.0% | −5.5% |

Mixed medians in ns per element were 0.062932 and 0.064687 for generic Axi against 0.069661 and 0.071737 for C. AVX2 took 0.055778 and 0.057236 for Axi against 0.058717 and 0.060579 for C. Some timing ranges overlap.

### Additional inputs after selection

With the selections frozen, changing only the profile seed literal in a temporary copy of [check.c](check.c) to 924681 through 924685 gave 22 wins in 25 comparisons on each target. Entry addresses of the tested functions stayed fixed. The following table shows the median of the five per-seed percentage changes. Each cell compares with the fastest C implementation for that input.

| Target | Balanced | Sparse | Dense | Clustered | Mixed |
|---|---:|---:|---:|---:|---:|
| x86-64 | −6.2% | −11.4% | −7.7% | −9.3% | −9.3% |
| AVX2 | −2.0% | +0.5% | −18.6% | −2.1% | −3.8% |

Generic Axi lost twice on balanced inputs and once on dense inputs. The largest loss was 47.4% on the first balanced seed, where Axi ranged from 0.063765 to 0.180515 ns per element. AVX2 lost three sparse comparisons by 0.5–1.0%. These measurements depend on the machine, code placement and distribution.

### Previous selections

A separate paired comparison replaced direct Axi in the replay harness with the previous selections, `core-44049184587776` and `core-52845277609992`. On the same five seeds, the new implementations used 1.50% and 1.57% less time respectively on mixed inputs (median of per-seed changes). Both won all five mixed comparisons. Generic Axi used 0.62% more time on balanced inputs and 0.42% more on dense inputs. AVX2 used 1.46% more on clustered inputs. Several recipe settings changed together, so this comparison measures the complete selection.

Earlier generic and AVX2 selections, `core-67108831` and `core-67109408`, used 1.2–1.3% and 0.9–1.1% less time respectively on mixed inputs. That harness did not include the AVX2 triple control.

### Earlier checks

An earlier generic selection used `core-4194316`. After the check correction each of 48 candidates passed 143,364 cases. Two ten-batch comparisons took 0.06665 and 0.06550 ns per element for selected Axi versus 0.06575 and 0.06486 for tuned C23.

### Earlier 64-element selection

The following timings used `core-8388607` and the earlier 8,196-case harness. On an i5-1335U with Linux x86-64, GCC 15.2 and `-std=c23 -O3 -fno-lto`, qualification used a separate 1,024-element input generated with seed 991. After warm-up the harness rotated through ten batches of 1,024 calls per implementation. Each returned the same start and length as the scalar C oracle.

| Implementation | Median ns per element | Range |
|---|---:|---:|
| Original C23 | 0.62217 | 0.57849–0.68058 |
| [Tuned C23](c/packed.c), 16 elements | 0.13550 | 0.12839–0.17328 |
| Tuned C23, 64 elements | 0.06799 | 0.06332–0.07883 |
| Direct Axi | 2.89586 | 2.76823–3.11067 |
| Selected Axi | 0.06722 | 0.06397–0.07587 |

The selected median was 97.7% below direct Axi and 1.1% below the fastest C median. The two fastest ranges overlap. A second ten-batch qualification with the same implementation reversed the order. The selected median was 0.06559 ns per element and the fastest tuned C median was 0.06360. The 3.1% higher Axi time missed the strict speed target. Treat the two implementations as comparable on this workload. Search and compilation are separate costs. Input distribution, target hardware and code placement can change the ranking.

## Optional compiler experiment

```sh
make evolve
python3 ../common/qualify.py --finalists build/runs.selection.json
# Repeat on a host with AVX2
make evolve AXI_CPU=avx2
AXI_CPU=avx2 python3 ../common/qualify.py --finalists build/runs.selection.json
make history RECIPE=core-62740882260000-runs-1.2.6.12.24.32
make replay SNAPSHOT=build/qualified.selection.json
make compare SNAPSHOT=build/qualified.selection.json
build/axic -emit query build/selected.o
```

The finalist check tries the saved candidates in cost order and stops at the first one to pass both replays. When the compact shortlist runs out, it can continue using the remaining cost order in the latest local `build/all.json` if the search history, target, profile, reference and shortlist match. Run qualification before switching targets. Each attempt saves raw timings under `build/`. A successful check updates only the current target in `build/qualified.selection.json`. A failure leaves any previous qualified file unchanged and exits with an error. The original shortlist stays in `build/runs.selection.json`. To replay the qualified choice, pass `SNAPSHOT=build/qualified.selection.json` and the matching target.

The [experiment](../../compiler/cmd/axi-evolve/search.go) tries the combinations of [native instruction rewrites](../../compiler/evolve/optimize.go). It identifies duplicates by assembly identity. Each surviving candidate must pass the C comparisons before timing. A failed comparison excludes that candidate. A crash aborts the run. Search uses seed 17. Each round tests the new candidates and C controls in rotating order on the same fresh arrays. Each of the five profiles has a warm-up and ten batches of 1,024 calls on 32 arrays. The runtime cost is the median of ten equally weighted batch averages. The separate `control_ratios` in the [result file](axi/evolve/runs.result.json) compare medians within each profile. Evolve expands candidates that beat every C median first, in the original cost order. It also explores the closest misses when fewer than two candidates qualify. The compiler only replays the saved choice. An earlier search used a single set of 16 training arrays. Its timings remain in the history under a separate workload revision.

### What the next search remembers

Each search records its new trials in a local `.evolve/` directory, separate from disposable build outputs. `make history` lists the rounds and their attempts. Add `RECIPE=core-62740882260000-runs-1.2.6.12.24.32` to follow one recipe. The records contain the implementation identity, transformations, timing samples, code bytes and check result. The history includes slower implementations and candidates rejected by the differential check. A crashed process leaves its unfinished batch unrecorded.

A subsequent `make evolve` looks up the source including imports, target, workload scope, machine description and check harness. When the generator changes, it [uses the measured leaders to guide new trials](../common/README.md#how-evolve-chooses-what-to-try) and times only unseen implementations within that context. Unchanged rejected candidates stay excluded. Old rounds stay available when the workload changes. Use a distinct `SCOPE` for operating conditions the machine description cannot capture. Raw samples stay local. A fresh clone can replay the published decision and [resume a search](../common/README.md#resuming-a-search) from any versioned results for this program.

`build/all.json` holds the eligible trials. The compact snapshot retains up to four finalists plus direct lowering. Only Axi implementations can be selected. The compiler checks the source, target, scope and implementation identities, then selects the lowest eligible score. The current selection and new searches use [measured cost profiles](../common/README.md). `make replay` checks the chosen code without timing or searching. `make compare` explicitly times the direct, selected and C versions together. The [published snapshot](axi/evolve/runs.selection.json) stays unchanged.

## Earlier scalar C23 comparison

With GCC 15.2.0 and `-std=c23 -O3 -fno-lto`, a new search on the same laptop selected `core-511`. In ten replay batches, median times in ns per element were 3.00905 for direct Axi, 1.35870 for selected Axi and 0.61769 for C. The selected median was 54.8% below direct Axi and 2.20 times the C median. The `make qualify` check therefore failed. This measurement predates the packed comparisons.

## Historical C17 comparison

On one Core i5-1335U running Linux 6.8 in powersave mode, all 1,024 distinct assembly variants passed 8,196 cases each. The selected recipe was `core-255`. The table shows a **separate replay** with ten rotating batches of 1,024 calls each after warm-up. GCC 11.4.0 used `-std=c17 -O3 -fno-lto`. Sizes sum the two native Axi functions, excluding AIM and linking overhead.

| Implementation | Median ns per element | Minimum–maximum | Machine code bytes |
|---|---:|---:|---:|
| Axi direct | 3.01342 | 2.89668–3.57271 | 546 |
| Axi selected | 1.46884 | 1.16928–1.69431 | 344 |
| C reference | 0.65525 | 0.60619–0.70340 | — |

The selected program used 51.3% less time and 37.0% fewer code bytes than direct lowering. It still took 2.24 times as long as C. The search median in AIM is lower than the replay median. Keep the two measurements separate. Search cost is excluded, and the same workload was used for both. These numbers do not estimate general performance or savings on unseen data.
