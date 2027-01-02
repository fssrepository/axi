# Measuring Axi programs

The [Go search tool](../../compiler/cmd/axi-evolve) generates native variants in parallel and removes identical assembly. Every new variant must pass the workload's correctness checks before timing. The [history script](evolve.py) retains slower and rejected attempts across searches. The compiler scores every eligible candidate before keeping the four best and the direct reference if needed. C is an external control.

Run from [runs](../runs), [record_sort](../record_sort), [filter](../filter), [line_index](../line_index), [ledger](../ledger) or [file_count](../file_count) with Go 1.22+, GCC with C23 support, GNU binutils, GNU Make, GNU time and Python 3 on Linux x86-64.

```sh
make evolve
make qualify
make compile-times
make history
build/axic -emit proof build/selected.o
```

## Reusing an operation in a different program

The [shared operation index](../../evolve/README.md) supplies a candidate to a compatible new program. The candidate must earn its own measurements. `make evolve` keeps the direct baseline separate and exports eligible operation choices after replay. For the profiled runs benchmark, `--finalists` performs that export after two successful replays.

## Resuming a search

Run `make evolve` in the benchmark directory. Evolve reads and updates `axi/evolve/<program>.result.json` automatically. Commit that file to share the search. It separates workload revisions, targets and machine profiles. Each profile records the check method, leaders, guided rounds and measurements. The recipe tells the compiler how to generate the code. Its implementation hash identifies the resulting assembly, including cases where several recipes give the same code. Raw samples stay in the local `.evolve/` cache. Task usage stays local.

- On a matching machine, a clean checkout can reuse passing and rejected trials. A change to the compiler, measurement code or assembler invalidates the build and memory measurements.
- On a different machine, guided search measures the direct implementation and earlier leaders locally. It skips other previously explored implementations and tests unseen alternatives. Use `EVOLVE_SEARCH=full` for a local comparison that includes those skipped alternatives.
- A different source, test protocol, target or scope starts a separate search. Use a distinct `SCOPE` for conditions the machine fingerprint cannot distinguish.

After replay succeeds, programs and maps update `build/<program>.selection.json` for the requested target. The `x86-64` and `avx2` entries can coexist. Each contains the finalists the compiler needs for replay. AIM records the result path, trial count and SHA-256 of the corresponding machine profile, so adding another target leaves the reference valid. A published selection stays fixed until deliberately replaced. Older single-target snapshots remain readable.

## How Evolve chooses what to try

`make evolve` uses [guided search](../../compiler/cmd/axi-evolve/guided.go) for native programs.

1. Start with direct Axi, each rule in isolation and one probe with all rules enabled. Include earlier implementations that still match the source, target, workload, host and test protocol. Skip duplicate assembly and reuse matching checks, including failures.
2. Check new implementations against the workload oracle and measure those that pass. Rank all eligible results so far under the selected cost profile.
3. Take the two best recipes. Try toggling one rule at a time in each, the rules they share and their combined set of rules. For a checked longest-run loop, also [generate new probe sequences](../runs/README.md#generated-run-plans).
4. If the two leaders both use fixed strategies, also expand the best eligible generated plan. This extra parent affects exploration only. The final ranking still compares all eligible implementations with the same weights and control checks. Stop when the parents produce no unseen implementation.

Inspect `build/search-trace.json` for each round's parents, new recipes, reuse count and leaders. An unchanged search restores its trace. The compact snapshot contains only the finalists needed for replay. A change to the search logic alone can reuse build and memory measurements when the compiler, measurement code, assembler version and experiment context still match.

This search can miss combinations that require several changes at once. Run `make evolve EVOLVE_SEARCH=full` to enumerate combinations of the fixed rule bits and compare winners. Full search carries forward matching generated trials. Only guided search synthesizes new plans. Use the same scope to reuse measurements. Switching back to guided search keeps eligible results from the full run. Use a fresh `SCOPE` to measure a search from scratch and pass it to `make qualify` as well. Qualification always uses reserved inputs.

## How Evolve ranks candidates

For a benchmark with named input profiles, Evolve compares each candidate with the fastest C median **for each profile**. [Longest run](../runs/README.md) uses this check. A ratio below one means the candidate took less time. The search keeps the original cost ranking among candidates that beat every control. It then considers the remaining candidates in order of their worst ratio, so the next round can improve a weak case. Only qualifying candidates and the direct reference enter the replay snapshot. If none qualify, Evolve reports the miss and saves the closest candidate with the reference for diagnosis. The regular compiler never runs the controls. The reserved qualification inputs stay out of the search.

The provisional weights below apply to ratios against direct Axi (`core-0`). New searches use the weighted geometric mean of positive cost ratios. Lower is better. If a candidate halves execution time, that change has the same proportional effect on its score whether direct Axi is twice or forty times slower. The [ranking test](../../compiler/aim/policy_test.go) checks the choice under different reference costs. Existing v1 snapshots still use the weighted arithmetic mean. A missing required cost or a nonpositive reference for that metric prevents scoring. The compiler's [policy](../../compiler/aim/policy.go) keeps correctness and explicit memory limits outside the score. The separate `make qualify` check requires a lower execution median than direct Axi and every C control on reserved inputs.

| Criterion | machine/v2 | task/v2 | Evidence |
|---|---:|---:|---|
| Execution | 80% | 70% | Median of ten timed samples per implementation |
| Compilation | 10% | 10% | Median of five source-to-object builds with the recipe forced |
| Memory | 10% | 10% | 5% each for compiler and execution process peaks |
| AI tokens | Unknown | 5% | Sum of input and output tokens including retries |
| AI context | Unknown | 5% | Largest observed context across calls |

The memory passes use GNU time separately from the timed builds. Compiler peak is the larger of the compiler and assembler peaks. Execution peak includes the correctness runner, fixtures and C controls. This can hide small differences in application storage. Process peaks are in bytes. Search history can reuse matching machine measurements while changing the task costs.

The default machine profile leaves unobserved AI costs null. For a measured task, supply `make evolve AI_USAGE=/absolute/path/to/usage.json`. Use the source's `graph_id` and workload `scope` from `build/all.json`. Keep counters local. This illustrative record uses synthetic numbers.

```json
{
  "graph_id": "<expanded source identity>",
  "scope": "<workload scope>",
  "model": "<model version>",
  "tokenizer": "<tokenizer version>",
  "calls": [
    {"input_tokens": 40, "output_tokens": 10, "peak_context_tokens": 50},
    {"input_tokens": 80, "output_tokens": 10, "peak_context_tokens": 90}
  ]
}
```

These calls cost 140 tokens with a peak of 90. The same source has the same authoring cost across all machine code variants, so those two terms cannot distinguish them. Comparing how much effort two different ports require needs separate task records and the same acceptance tests.

## Source-to-object builds

`make compile-times` measures wall time with process startup, assembly and object writing. It excludes linking, building the compiler and offline search. The C build compiles the corresponding plain source with GCC at `-std=c23 -O3 -fno-lto`. The Axi builds include the assembler. Replay loads the saved decision. Each column gives the median of 12 rotating builds after warm-up with the observed range in milliseconds.

| Program | C23 · GCC 15.2 | Direct Axi | Axi replay |
|---|---:|---:|---:|
| Longest run | 31.909 (21.425–35.180) | 6.748 (5.055–9.074) | 11.064 (8.122–12.783) |
| Record sort | 27.909 (20.505–44.773) | 5.739 (4.321–14.814) | 8.878 (5.622–17.478) |
| Filter | 27.699 (19.342–32.217) | 7.985 (5.630–9.672) | 10.030 (6.918–10.830) |

These are small translation units on an i5-1335U, Linux 6.8, powersave. Use `SNAPSHOT=axi/evolve/runs.selection.json` or `SNAPSHOT=axi/evolve/sort.selection.json` for the first two and `AXI_CPU=avx2 SNAPSHOT=axi/evolve/filter.selection.json` for the filter, which adds `-march=native -ffp-contract=off` to GCC. The historical decisions in this table used execution time alone. The current runs selection uses the v2 machine profile. Record each new run separately in `build/compile-times.json`. Larger builds, incremental edits and migration time need separate experiments.
