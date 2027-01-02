# Sharing Evolve decisions across programs

Axi learns which implementation worked for a checked operation. [The shared index](operations.json) contains rule names or generated probe lengths, a versioned operation contract, the compilation target and the origin of each recommendation. The compiler generates fresh instructions from the receiving program's typed loops and layout. The index contains no executable instructions.

## From one program to another

Run these commands from the repository root.

```sh
make -s -C benchmarks/record_sort build/axic
axic=benchmarks/record_sort/build/axic
queue=benchmarks/record_sort/transfer/queue.axi
"$axic" -emit query "$queue"
"$axic" -emit proof "$queue"
"$axic" -recipe core-0 -emit query "$queue"
make -s -C benchmarks/record_sort -f transfer/transfer.mk transfer
```

[The original sorter](../benchmarks/record_sort/axi/sort.axi) finds an already sorted prefix. [The ticket queue](../benchmarks/record_sort/transfer/queue.axi) begins at index one and uses different identifiers. The first program selected `core-8589934583`. The queue borrows just `paired-window-sort`, currently `core-4294967296`. The source's other instruction rewrites stay local.

The new AIM entry names the donor under `reused_operations`. Its graph and implementation IDs describe the queue. It has no borrowed measurements, check counts or proof of equivalence. Passing the original `sort.selection.json` as a whole-program snapshot for the queue still fails.

## What the compiler checks

- **Stable sort** requires a recognized insertion loop over mutable 16-byte records with a strict, ascending signed 32-bit key comparison. The compiler derives the key offset from the new record. The [paired implementation](../compiler/core/counting_sort.go) checks the prefix, length, parity and key range before changing any input. A failed runtime guard returns to the original insertion loop.
- **First longest run** requires the signed threshold predicate, exact recurrence and first-on-tie behavior. [The mask emitter](../compiler/core/run_masks.go) implements `tiered-runs` with lengths 1, 3, 6, 12, 24 and 32. The checked result stores have their [own conditions](../compiler/core/run_output.go). The generic and AVX2 targets have separate recommendations.

The [rule projection](../compiler/evolve/operations.go) accepts only the operation's own transformations. A [generated run plan](../benchmarks/runs/README.md#generated-run-plans) travels as one rule such as `runs-1.3.5.12.24.32`. The compiler ignores a recommendation with missing endpoints, repeated or decreasing lengths, multiple plans or a conflicting fixed reduction. An incompatible target or unknown operation version cannot activate them. The compiler checks the new code even if a rule is present in the index. A recommendation may improve one distribution and slow down another.

## File lookup and updates

For structured .axi files, `axic` looks for `evolve/operations.json` in the source directory and each parent through the nearest repository root. The first file wins. Set `AXI_KNOWLEDGE` to an explicit index path for another checkout, or to `off` for direct compilation. Explicit recipes and snapshots take precedence. Both assembly and standalone ELF builds use the same lookup. A running executable needs none of these files.

The benchmark Makefiles keep direct measurements independent of this index. When a different program contributes a compatible recipe, the offline search adds that recipe to its first round and checks it against the new program's own oracle. After successful replay, `make evolve` updates the index for eligible single-operation entries. Profiled benchmarks update it after the separate finalist check. Use `AXI_LEARN` to choose a different output path. To regenerate a recommendation from an existing measured selection, run the following from the repository root.

```sh
make -s -C benchmarks/record_sort build/axi-evolve
benchmarks/record_sort/build/axi-evolve learn \
  benchmarks/record_sort/axi/sort.axi stable_sort \
  benchmarks/record_sort/axi/evolve/sort.selection.json evolve/operations.json
```

The [learning step](../compiler/cmd/axi-evolve/learn.go) verifies the source selection and requires a checked winner faster than direct Axi. The measured entry must have exactly one recognized operation. Each distinct source graph contributes one recommendation per operation and target. The most frequently recommended combination wins, with ties resolved by the checkpoint set and then the rule mask. Fixed recipes sort first on a tie. Timings from different programs are never compared as if they were measured on one input. Whole-program results and selections stay beside their source.
