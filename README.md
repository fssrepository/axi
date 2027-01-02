# Axi Language

**Beyond faster inference. Toward less inference.**

**[Explore Axi — Interactive concept overview](https://fssrepository.github.io/axi/)**

Axi is a systems language and native compiler in development. Its goal is to make programs easier for AI and human authors to inspect, verify and change. A typed graph describes the computation, the memory it can touch and the dependencies an edit affects.

## Start with the language

The goal is to let a developer or AI port complete programs from [different source languages](guide/TODO.md#what-can-we-learn-from-other-languages). The original program defines the behavior to preserve. [C23 guides language coverage](guide/TODO.md#c23-capability-checklist), and optimized C is the performance reference. The native compiler checks types and access permissions, then generates x86-64 assembly. The current [language subset](compiler/PROGRAMS.md) supports integer and floating-point functions, records, arrays, slices, owned buffers and byte streams.

[Run the first standalone Axi command](benchmarks/line_index/README.md). It reads standard input, indexes lines and prints their starting byte offsets. The source handles short reads, short writes and allocation failures. The compiler releases buffers on normal scope exits.

[Sort records in Axi and C23](benchmarks/record_sort/README.md). Evolve selected a stable counting sort for 64 records with tightly grouped keys. All 45 candidates passed 3,380 cases each. On this workload the selected Axi code used about 17% less time than the fastest of four C23 implementations. The [byte histogram](benchmarks/histogram/README.md) shows how Evolve can also change the internal data layout.

[Follow a two-file Axi program](benchmarks/runs/README.md) that finds the longest run of qualifying values. It matched C on 143,364 cases. Across five additional mixed inputs, the median reduction in elapsed time against tuned C23 was 9.3% on x86-64 and 3.8% on AVX2. Individual results varied, especially on sparse inputs. A separate [unsigned distance example](benchmarks/abs_diff_u32/README.md) used 7.5% less time than C. Speed depends on the program and target.

[Inspect the numerical filter](benchmarks/filter/README.md). The compiler can sum several values together when their range guarantees exact arithmetic. Read the [Proof report](compiler/PROGRAMS.md#inspect-the-evidence) to see the guard, caller obligations and tested cases.

## How optimization fits

[See how a ticket queue reuses a sort learned in another program](evolve/README.md). Axi checks the new loop and records the origin of the chosen rule in AIM. The queue keeps its own performance and correctness evidence.

A normal build is deterministic. The optional [Evolve experiment](benchmarks/common/README.md) tests alternative machine code for the same source. AIM records which implementation was selected, what it cost and where the measurement applies. Replaying a saved choice requires no further search. The executable runs ordinary native code.

## Independent array operations

The prototype composes typed functions into one pass over two arrays. For example, these functions compute a squared difference with explicit unsigned overflow behavior.

```text
fn square(x:u32) -> u32
    result = mul.wrap(x, x)

fn squared_difference(a:u32, b:u32) -> u32
    delta = sub.wrap(a, b)
    result = square(delta)

map error_u32(observed:u32[n], expected:u32[n]) -> unique u32[n]
    error = squared_difference(observed, expected)
```

- [Run the example](benchmarks/squared_difference/README.md) and check the integer and floating-point versions against C.
- [Follow the same computation across files](compiler/README.md#modules-and-change-impact) and find the callers affected by a library change.
- [Explore the compiler](compiler/README.md) and inspect how function calls become a graph, AIM metadata and native x86-64 code.
- [Compare Axi and C](benchmarks/add_u32/COMPARISON.md) and replay a software optimization decision.
- [Follow the language and compiler TODO](guide/TODO.md) for considerations 1–14 and the next C port.
- [Read the design guide](guide/DESIGN.md#one-design-across-all-18-considerations) for the complete set of 18 considerations.

## Independent research

[Follow the independent research TODO](guide/TODO-RESEARCH.md) for considerations 15–18.

The [neural retrofit experiments](experiments/retrofit/README.md) investigate when an existing model can delegate work to a deterministic operation. The [hardware study](guide/DESIGN.md#hardware-research) asks what it costs to implement a stable operation in a circuit. The language and compiler can be developed and tested independently of both.
