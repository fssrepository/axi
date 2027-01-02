# Ledger callbacks

The [C23 loop](c/ledger.c) and [Axi port](axi/ledger.axi) pass a 24-byte record by value to a function chosen by the caller. The nested `Amounts` record holds credits and debits. The entry count follows it at byte offset 16. The C header checks the size and offset at compile time. Each step receives the previous result. The input is a read-only sequence of signed 32-bit amounts. Empty input returns the initial totals unchanged.

The [test harness](check.c) supplies the same two C callbacks to both loops. One updates credits, debits and the entry count. The other checks order and call count and computes an order-dependent result. Testing both callbacks at every length from 0 through 1,024 gives 2,050 cases per implementation. The [standalone tests](../../compiler/program/callback_test.go) also supply the callback from Axi.

## Reproduce

Use the [shared toolchain](../common/README.md) on Linux x86-64. From this directory run

```sh
make check
make replay SNAPSHOT=axi/evolve/ledger.selection.json
make qualify SNAPSHOT=axi/evolve/ledger.selection.json
```

Run `make evolve` to continue the [search](axi/evolve/ledger.result.json) locally. The fresh selection goes to `build/ledger.selection.json`. Use `make qualify` to measure it. Search uses seed 17. Qualification uses seed 991 and rotates the order of the three implementations after a warm-up. Each timed sample checks 64 runs of 1,024 entries with the credit and debit callback.

## Nested record measurement

On an i5-1335U, Evolve reused 31 trials and evaluated 12 new implementations. The [published decision](axi/evolve/ledger.selection.json) selected `core-96`. The two independent ten-batch comparisons on seed 991 used GCC 15.2 and C23 with `-O3 -fno-lto`. Each figure is the median in ns per entry.

| Replay | C23 | Direct Axi | Selected Axi |
|---|---:|---:|---:|
| First | 5.85362 | 5.78162 | 5.80629 |
| Second | 5.98972 | 5.90221 | 5.89979 |

Selected Axi took 0.8% and 1.5% less time than C. The first comparison missed the strict target against direct Axi. The second barely passed. These differences are small relative to the sample ranges.

## Previous flat record measurement

On a Core i5-1335U running Linux x86-64, Evolve selected `core-131072` from 39 candidates. It copies the 24 bytes in two non-overlapping pieces of 16 and 8 bytes. Direct Axi uses two overlapping 16-byte moves. Both write the callback result straight into the private state slot. GCC 15.2 compiled the C23 reference with `-O3 -fno-lto`.

| Implementation | Median ns per entry, 10 samples | Range |
|---|---:|---:|
| C23 | 5.855 | 5.841–6.017 |
| Direct Axi | 5.765 | 5.760–5.794 |
| Selected Axi | 5.532 | 5.510–5.570 |

The selected loop took 5.5% less time than C and 4.0% less than direct Axi in this run. Timings include the shared callback and result checks. Compilation and search are separate costs. Other processors, callbacks and input sizes need their own measurements.
