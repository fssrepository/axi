# Axi TODO · Language and compiler

[Project overview](../README.md) · [All 18 considerations](DESIGN.md#one-design-across-all-18-considerations) · [Independent research TODO · 15–18](TODO-RESEARCH.md)

**Goal.** Give an AI or developer enough expressive power to port complete programs to Axi while preserving their observable behavior. Use C23 as the primary checklist for language capabilities and optimized C as the sole external performance reference. Draw ideas from other languages when they simplify an Axi rule or reveal a missing behavior.

## Development cycle for every language feature

1. Start with the language requirements from the [18 considerations](DESIGN.md#one-design-across-all-18-considerations). Prioritize correctness, composition and isolation. Use C23 to identify missing behavior. Other languages can suggest simpler ways to express it.
2. Write the Axi example and its equivalent C23 implementation in the same change. Specify inputs, mutations, failure behavior and caller obligations. For a port, keep the original program's tests as the behavioral reference.
3. Check both versions before timing. Include invalid programs, boundaries and independent expected results. Identify which guarantees are proven and which have only been tested.
4. Measure direct Axi and optimized C. Run Evolve offline, check each new candidate, and retain measurements and rejections in the search history. Reuse earlier attempts only in a matching context.
5. Check the chosen implementation again. Compare it against direct Axi and the same optimized C on reserved inputs. The speed goal for every workload is a lower median than both controls. Keep misses visible as open optimization work. Record search cost separately and attach the eligible decision and its scope to AIM.

**Current milestone.** The [line index and standalone offsets command](../benchmarks/line_index/README.md) exercise owned storage, views and byte streams. The command uses a fixed input block and passes a cursor by value, retaining only line starts until validation finishes. The [ledger](../benchmarks/ledger/README.md) now passes a nested 24-byte record through a typed callback on each entry. The [file counter](../benchmarks/file_count/README.md) opens a path, retries interrupted reads and reports close errors. The [packed line index](../benchmarks/line_index/README.md#packed-offsets) beat both C controls on the measured workload. Check other line lengths and machines. The [longest run](../benchmarks/runs/README.md) now compares four distributions and a mixed workload against tuned C23. Evolve now tries the next finalist when a profile misses the C target. Investigate remaining AVX2 variation on sparse and clustered inputs and confirm results on other processors.

## How a program becomes executable

| Responsibility | What it does for the record sorter |
|---|---|
| Language core | Defines records, slices, comparisons, assignment, loops and which storage can change. |
| Proof and checks | Checks that writes are allowed and accesses stay in bounds. Sorted order, preservation of all input records and stable ties are separate claims to establish. |
| Native code generation | Turns checked operations into target instructions for loading keys, comparing them and moving records. On Linux x86-64, `axic` writes standalone executables directly or emits assembly for a host toolchain. |
| AIM and the Code Cost Descriptor | Records what was compiled, its dependencies, the selected implementation, the conditions of a measurement and which guarantees remain open. |
| Evolve · compiler optimization | Tries eligible instruction sequences, data layouts and algorithms offline. Saves measured choices, failures and slower attempts. A later build can apply the chosen recipe without a search. |

Ordinary compilation works without prior measurements. The executable runs the selected native instructions. The current backend needs no virtual machine or intermediate bytecode format. [Compiler details](../compiler/README.md) describe what works today.

## Language and compiler · 1–3

### C23 capability checklist

Use [C23 (ISO/IEC 9899:2024)](https://www.iso.org/standard/82075.html) as the design reference. The [WG14 revision table](https://www.open-std.org/jtc1/sc22/wg14/www/projects) links related public drafts. Aim to express the defined behavior of C23 programs on the chosen target. Axi can use one construct for several C forms when evaluation order, side effects and results agree. Keep implementation-specific assumptions explicit.

| Capability | Existing evidence | Next check or open decision |
|---|---|---|
| Values, expressions and conversions | Fixed-width integers, binary32 and binary64 with checked conversions and explicit rounding rules | Check wider integer formats, layout-sensitive conversions and floating-point environment dependencies. |
| Control flow and calls | Branches, loops, recursion, direct calls and [typed callbacks](../compiler/PROGRAMS.md#typed-callbacks) | Preserve short-circuit evaluation, early exits and single evaluation of side effects. Check effects across foreign calls. |
| Data layout | [Integer record arrays](../benchmarks/record_sort/README.md) with padding and alignment, [records passed by value](../compiler/PROGRAMS.md#records-by-value), [nested records](../compiler/program/record_value_test.go), [embedded arrays](../compiler/program/record_array_test.go) and stack arguments | Cover unions and bit fields where layout is observable. |
| Memory and lifetime | Checked views and block-owned buffers with allocation failure and cleanup tests | Exercise interior references, disjoint mutable views and ownership transfer. State which operations require a trusted boundary. |
| Separate compilation and compile-time behavior | Explicit sibling imports and map interfaces | Check cross-file visibility, constants, static assertions and conditional definitions. Identify where build settings can replace preprocessing. |
| Concurrency and observable access | Open | Define atomic updates, ordering and volatile access before claiming coverage for programs that depend on them. |
| Standard library and system interfaces | C callers can invoke Axi. Axi uses the Linux allocator, byte streams and [owned files](../compiler/PROGRAMS.md#owned-files) | Track ownership transfer and general external calls in the [library plan](#axi-standard-library-and-c-interoperability). |

- [ ] For each capability, link a representative C program, its Axi port and the checks that justify the claimed coverage. Mark missing cases explicitly. One passing example covers only its tested contract.
- [ ] Record the actual C dialect and compiler for each test. The [shared benchmark settings](../benchmarks/common/c23.mk) require C23. Keep older C17 results labeled separately.

### What must the record sorter establish?

- [x] Define a record with a sort key, original position and payload. Specify field order, size, alignment and the interface used to exchange records with a C caller.
- [x] Pass record slices to helpers and allow indexed field access through read-only and mutable slices. Reject writes through a read-only parameter, including through a helper.
- [x] Implement the same stable ordering contract independently in C and Axi. Cover empty, singleton, sorted, reverse-sorted and duplicate-heavy input. Check bounds with untouched sentinels.
- [x] Check that keys are ordered, that every input record occurs exactly once with its payload intact, and that equal keys retain their original order. A reference comparison is evidence for the tested inputs. Record any proof separately.
- [x] Compare direct Axi and optimized C on identical copies of the input. Report record count and width, execution time, temporary memory and code size. If an optimization is available, repeat the checks and report its change against direct Axi.

### Which programs should drive language development?

Use **15,000 implementation lines** as a provisional planning budget for a first Linux x86-64 compiler. It excludes tests, the benchmark suite, libraries and the website. The starting count of 3,117 physical Go lines at `51bff8b` includes the CLI, map compiler, program frontend, code generation, AIM and selection. There is no measured relationship between this count and language coverage.

| Program to port by hand or with an AI | What it exercises | Acceptance check |
|---|---|---|
| [Byte histogram](../benchmarks/histogram/README.md) · working | Fixed array in a returned record, bounded byte index and alternative counter layouts | All 256 counters match across 16,388 cases |
| [Longest qualifying run](../benchmarks/runs/README.md) · working | Multiple functions, records, branches, state, arrays and checked output | Same result and failure behavior in 143,364 cases |
| [Stable record sorter](../benchmarks/record_sort/README.md) · working | Arrays of records, field layout, passing record slices across functions and sorting in place | Preserve ties, all fields and input bounds |
| [Numerical filter](../benchmarks/filter/README.md) · working | Floating-point expressions, loops and explicit conversions | Bitwise agreement with C on 52,872 cases per implementation |
| [Growable text index](../benchmarks/line_index/axi/index.axi) · working | Owned storage, allocation failures, slices and cleanup | 6,565 cases and separate fault injection at five growth points |
| [Command-line file processor](../benchmarks/line_index/axi/cli.axi) · working | Process entry, byte streams, errors and exit status | [Verify](../compiler/program/stream_test.go) exact bytes and statuses on short transfers, errors and input larger than a block |
| [Ledger](../benchmarks/ledger/README.md) · working | Typed callbacks with large record parameters and results | Check totals, callback order and count in 2,050 cases per implementation |
| [File counter](../benchmarks/file_count/README.md) · working | Owned files, errors and byte counting | Compare 144 cases per implementation and [check cleanup and vector boundaries](../compiler/program/file_test.go) |

For each port, preserve the source contract. Record unsupported behavior explicitly. Use the [portability checklist](#what-can-we-learn-from-other-languages) to identify missing features. Revisit the size budget after each program.

### Milestones for porting C programs

Count a port when the Axi code passes the source tests, including side effects and failure paths. Define the Linux x86-64 assumptions for each port. Track the cost of implementing missing compiler features separately from the cost of writing the port. Record actual elapsed time at each milestone before revising estimates.

| Milestone | What must work | Evidence |
|---|---|---|
| Functions called from C | Calls, records, slices, loops, arithmetic and checked access | Seven tested entry functions. The line index also allocates its own workspace. |
| First standalone program | Owned storage, allocation and cleanup, library calls, errors, byte streams and process entry | The offsets and file count commands run on Linux x86-64. The file counter retries interrupted reads and propagates errors. |
| Common application modules | Stable interfaces across files, references into storage, callbacks, larger aggregate values and a usable library | Port several unrelated programs using their existing tests. Attempt a bounded [Base operation](#real-migration-trial--base) as soon as its dependencies fit. |
| Systems programs | Precise object layout, overlapping storage, foreign interfaces, atomics, memory ordering and volatile access | Check each observable behavior on the target. List unsupported contracts and trusted boundaries. |

The eight examples are milestones. They cannot establish a percentage of C23 coverage. Maintain a separate gap for each required behavior, including library behavior, even when several C spellings map to the same Axi operation.

### Implementation checklist

- [x] Compile [structured programs](../compiler/PROGRAMS.md) with signed and unsigned integers, calls, recursion, local records, arrays, slice parameters, conditionals, loops and early exits.
- [x] Reject writes through read-only parameters, conflicting uses of one mutable argument and constant indices outside local arrays. Check dynamic indices at runtime.
- [x] Pass [small records by value](../compiler/program/record_value_test.go) across Axi and C23 calls. Use a [cursor](../benchmarks/line_index/axi/blocks.axi) to keep input storage fixed while preserving invalid-input handling.
- [x] Pass [stack arguments and larger records](../compiler/program/stack_test.go) across C23 calls and [invoke and forward typed callbacks](../compiler/program/callback_test.go) in hosted and standalone programs.
- [x] Support nested records by value, retain natural alignment and check register and stack transfers against C23.
- [x] Support fixed arrays inside records, including nested record elements, checked indexing, borrowed subranges and by-value copies across the C23 boundary.
- [ ] Derive missing language features from executable porting examples. Cover ownership across calls.
- [ ] Specify storage lifetimes, dynamic allocation, error handling, external functions and a minimal library. Make unsafe boundaries explicit.
- [ ] Reconcile the scalar rules of maps and structured programs. Specify one stable syntax, integer conversions, operator precedence and failure behavior before declaring the language stable.
- [ ] Track transitive access permissions, cross-file diagnostics and compatibility of program interfaces.

- [x] Define a [minimal map language](../compiler/README.md#what-the-graph-means) with contiguous inputs, disjoint output, matched extents, independent elements and restricted effects.
- [x] Represent pure maps as typed graphs with stable identifiers, explicit inputs, shared intermediate values and a single output.
- [ ] Prove the postconditions and invariants across lowering. Record which properties the compiler proves and which still require tests.
- [x] Try direct x86-64 Linux code generation without going through C or LLVM. Compare the executable and build time with the baseline.
- [ ] Expose reusable skills, dependencies, contracts and concise diagnostics through the language tools. Test whether an AI can safely change one operation using only the relevant context.
- [x] **1. Correctness.** Check [squared differences](../benchmarks/squared_difference/README.md) against C with defined unsigned overflow and separate binary32 operations.
- [x] Compose typed local functions into one loop. Keep function identities and port ranges in AIM.
- [x] **2. Composition.** Link module exports, direct callers and inlined bodies through AIM. Check compatible body edits and incompatible interface changes against the [two programs](../benchmarks/squared_difference/README.md).
- [ ] Measure where shared memory, cache behavior or data movement invalidate a simple sum of costs.
- [ ] Implement [incremental compilation](#incremental-compilation) and share definition identities with the [unit test runner](#runtime-unit-tests-and-shared-results).
- [ ] **3. Isolation.** Encode allowed resources and effects in the language. Verify that forbidden accesses cannot be emitted for statically checked cases. Document any residual runtime checks.

### What Proof must establish

| Evidence | Example | Current boundary |
|---|---|---|
| Static check | A function taking `[]i32` cannot write through that parameter. | The checker rejects the program before emission. |
| Derived result bound | A [byte count](DESIGN.md#reuse-guarantees-from-language-operations) cannot exceed its input length. | The compiler propagates the bound through direct calls and subtraction from the same length. |
| Runtime check | A dynamic index must be smaller than the slice length. | The program checks before access. Earlier writes can remain visible after a trap. |
| Caller obligation | A foreign pointer must refer to live storage of at least the declared length. | The caller supplies that guarantee. |
| Differential test | The C and Axi longest-run implementations agreed in 143,364 cases. | The result applies to those inputs. |
| Formal proof · open | Every valid input yields a stable permutation, including after optimization. | Record the assumptions, invariant, proof method and applicable compiler version. |

- [x] [Report](../compiler/PROGRAMS.md#inspect-the-evidence) static, runtime and guarded bounds, read-only views, caller obligations, numerical guards and sampled tests for structured programs.
- [x] [Infer and reuse length bounds](../compiler/PROGRAMS.md#inferred-length-bounds) across direct calls without proof annotations. Recheck the premises after source changes and retain uncertain guards.
- [x] Prove constant slice accesses after an early return on short input and allow an index step at the end of a guarded loop.
- [ ] Extend the report to all effects and cross-function invariants. Require evidence for each transformation that removes a check. Retain the check when the proof is missing.
- [ ] Add negative tests for each access rule, arithmetic conversion and failure case. Check the generated program on boundary inputs as well as the source checker.

### Incremental compilation

After an edit, compile only the affected definitions. Use one AIM dependency graph for builds, proofs, test results and Evolve decisions. Each consumer records which facts it used. For example, changing a helper body can leave a caller's machine code reusable while invalidating a test that calls it. A caller that inlined the helper must also be rebuilt.

- [ ] Hash canonical definitions separately from their public interfaces. Track dependencies on signatures, type layout, constants, effects, proof summaries and implementation bodies. Hash mutually recursive definitions as a group. Ignore formatting and paths when they have no semantic effect.
- [ ] Persist checked definitions and relocatable native code across compiler invocations. Include compiler semantics, target CPU features, ABI and relevant Evolve choices in the appropriate cache keys. Resolve final addresses at link time.
- [ ] Follow reverse dependencies when a fact changes. Recheck or regenerate only the stages that consume that fact. Stop propagation when the resulting facts are unchanged. Reuse unaffected proofs, tests and optimization decisions. Rebuild when required evidence is missing or incompatible.
- [ ] Show what was reused and why a definition was rebuilt. Compare a cold build, an unchanged build and edits to a private body, an inlined callee, a shared type and a proof. Include changes across modules and through recursion.
- [ ] Require zero regenerated functions on an unchanged build. Compare diagnostics, AIM, executable behavior and reproducible output with a clean build. Record wall time, cache size and the number of definitions checked and emitted.

### Runtime unit tests and shared results

Run each deterministic test once for a given set of inputs and dependencies. A teammate or CI worker should be able to reuse that result from a clean checkout. [Unison's test runner](https://www.unison-lang.org/docs/usage-topics/testing/) illustrates dependency-based reuse. In Axi this belongs with correctness and AIM. A passing test is evidence for the cases it executed. It cannot discharge a proof obligation or replace a runtime bounds check.

- [ ] Execute unit tests against compiled Axi code on demand or in CI. Keep the runner and cache lookup out of normal application startup.
- [ ] Use AIM to identify the test body, assertions, inputs, fixtures and transitive dependencies down to individual definitions. Include referenced types, constants, inlined code and resolved callbacks. Changes to unrelated functions in the same file should leave the result valid.
- [ ] Record the relevant compiler and runtime semantics, target and selected native implementation. A new Evolve implementation needs its own execution check even if the source is unchanged. Keep performance samples separate.
- [ ] Share results through a trusted project or CI cache. Record the outcome and provenance, report whether a result was executed or reused, and allow a forced fresh run. Execute again if evidence is missing, incompatible or untrusted.
- [ ] Treat time, randomness, external I/O, mutable state and unresolved dependencies as reasons to rerun unless all relevant inputs are fixed and tracked.
- [ ] Verify on two clean checkouts. Run tests for a sorter and an unrelated counter on the first. The second should execute zero unchanged tests. Edit a helper called indirectly by the sorter and check that only affected tests run. Change an assertion, a fixture and the selected implementation separately. Compare the results with a forced full run.

### Axi standard library and C interoperability

The C standard library defines C interfaces such as `malloc`, `free`, `memcpy` and `fread`. An Axi standard library would define the operations and guarantees that Axi programs use. The [standalone Linux x86-64 implementation](../compiler/PROGRAMS.md#linux-byte-streams) uses the [common runtime](../compiler/common) for buffers and byte streams. Hosted assembly can call libc. General foreign declarations, transfer of ownership and resource effects across calls remain open.

| Layer | Allocation example | File example |
|---|---|---|
| Axi language | Describe the owner, permitted borrows and lifetime of a buffer. | Express access to a handle and the possibility of failure. |
| Axi library · proposed | Allocate a typed buffer, report failure and release it exactly once. | Open, read and close a byte stream with explicit errors. |
| Possible C implementation | Adapt `malloc` and `free` behind a checked interface. | Adapt `fopen`, `fread`, `ferror` and `fclose`. |

- [ ] Define the foreign function interface for the first required C calls. Specify calling convention, layout, nullability, ownership transfer, failure and which effects remain trusted.
- [x] Emit a standalone Linux x86-64 executable directly from the compiler. [Test](../compiler/program/executable_test.go) entry, allocation and streams without dynamic libraries.
- [x] Test a minimal buffer API with zero length, size overflow, allocation failure and cleanup.
- [ ] Enforce allocation-free contracts across calls.
- [x] Test byte streams on empty input, partial reads and writes, end of file, read and write errors and cleanup.
- [x] Add [local file owners](../compiler/PROGRAMS.md#owned-files), explicit close results, automatic cleanup and negative Linux error numbers.
- [ ] Define how to borrow or transfer file ownership between user functions and how to propagate automatic cleanup failures.

## Evaluation · 4–8

See the [comparison protocol](DESIGN.md#measuring-the-whole-task) for the controls and evidence behind correctness (1) and evaluation (4–8).

- [x] Use element-wise addition of two arrays as a first benchmark. Define the element type, length, overflow behavior and permitted memory overlap. Specify the expected output and which inputs must be rejected.
- [x] Implement the [C reference](../benchmarks/add_u32/c/add_u32.c) and check it against the shared contract.
- [ ] For each performance claim, implement the same contract in optimized C. Match inputs, output checks, allocation costs and error handling. Record the compiler versions, flags, target, workload, median and spread.
- [ ] Report direct Axi versus optimized C, selected Axi versus direct Axi, and selected Axi versus the same C reference. Keep search time separate. Use scalar C only to diagnose effects such as vectorization.
- [ ] Extend the [low-level measurements](DESIGN.md#language-and-runtime-boundaries) to memory, layout, arithmetic, synchronization and I/O as the corresponding primitives become available.
- [x] Run repeated trials on identical inputs and report the [median and spread for both C builds](../benchmarks/add_u32/BASELINE.md).
- [ ] Reserve unseen lengths and input patterns before starting the optimization search.

### What counts as an improvement?

Apply the relevant measures to one task and change request. Correctness (1) is mandatory before comparing costs. Leave unmeasured values unknown.

| # | Criterion | Evidence to collect |
|---|---|---|
| 4 | Execution speed | Time per element and throughput across input sizes |
| 5 | Compilation speed | Clean build time and incremental time after one edit |
| 6 | Memory use | Peak memory during compilation and execution, measured separately |
| 7 | AI token use | Input and output tokens across generation, edits and retries, with model and tokenizer recorded |
| 8 | AI context | Peak context needed for a correct edit using full source versus a focused semantic query |

- [x] Rank checked programs with [versioned profiles](../benchmarks/common/README.md) for all five criteria. Preserve unknown AI costs when task counters are unavailable.
- [ ] Measure an actual port with model counters, compare full and focused context, and measure incremental builds. Distinguish process peaks from application allocation.

## Compiler metadata · 9

- [x] Embed program function signatures, calls, slice accesses, frame sizes and loop counts. Record the selected lowering, machine code bytes and measured time when a compatible snapshot exists.

- [x] Read an [AIM record](../compiler/README.md#inspect-a-decision-without-the-model) from a native object and query dependent operations.
- [ ] **9. Code Cost Descriptor.** Emit compact compiler metadata that an AI can read without running a profiler. Preserve raw metrics, units, target, workload, guarantees and evidence status (measured, proven, estimated or unknown). Test a versioned weighting profile and a calibrated AI Cost Unit (ACU) for generation, modification and translation. Keep correctness mandatory under every profile. Compare scores only under matching conditions. Measure descriptor size and lookup cost.

## Portability · 10

**10. Portability.** Use existing programs to guide language design now. Once the language stabilizes, test whether an AI can [port a program directly into Axi](DESIGN.md#language-migration-through-axi) from its source and tests. A dedicated translator is outside the plan.

### Real migration trial · Base

Use Base as the first application-scale test once the language can express the selected behavior. Keep the application, its data and the trial logs outside the Axi repository. Axi must build independently.

- [ ] Choose a bounded operation with existing tests. One candidate is ordering and page continuation when several records have the same sort key. Freeze the source revision, acceptance tests and representative inputs including missing values and ties. Track which dependencies still prevent a complete port.
- [ ] Measure a baseline port with the original tests and ordinary source context. Repeat with the next language or AIM improvement in a fresh session. Hold the model, task, tools and acceptance tests fixed. Use several comparable tasks and vary the order to control for prior exposure.
- [ ] Count elapsed time to first passing port, input and output tokens including retries, cached tokens, peak context, failed checks, manual interventions and unfinished attempts. Use actual usage records. Mark unavailable counters unknown. Track time spent adding missing language features separately.
- [ ] Measure the resulting program independently. Compare the same work in direct Axi, selected Axi and optimized C23. Report one-time Evolve cost, repeated runtime and memory separately from migration effort.
- [ ] Group failures by missing semantics, ambiguous diagnostics, unavailable dependency information and slow generated code. Change one cause at a time and verify the improvement on a fresh task before generalizing.

### What can we learn from other languages?

Start with the [C23 capability checklist](#c23-capability-checklist). Use the examples below as design prompts for the same seven programs. They do not create separate language coverage or benchmarking projects.

| Source example | Behavior Axi needs to express | Test for the port |
|---|---|---|
| C · buffer access | A region of memory with a length, lifetime and permitted writes | Check empty input, overlapping ranges and failure before any forbidden write. |
| Rust · borrowing and ownership | A shared view or exclusive mutation across function calls | Reject a conflicting mutable borrow and verify that the owner can resume access after the borrow ends. |
| Python · stable sorting by a key | Compute keys and preserve the original order of ties | Count key evaluations and compare the order and identity of equal-key records. |
| PHP · ordered keys in a text index | Keep key identity and iteration order when updating entries | Insert, overwrite and remove keys. Compare the resulting order and values with the source. |
| Go · a function returning data and an error | Represent partial progress and failure together | Preserve a final nonempty read and the accompanying error. |

- [x] Compare a directly authored Axi program with an independent C reference.
- [ ] For a new source example, capture inputs, expected outputs, observable writes, ordering and failures before porting it. Use the original tests or recorded cases as the correctness reference.
- [ ] Try existing Axi constructs first. If a capability is missing, decide whether it needs a language rule, a library operation or a foreign interface. Record gaps that would change behavior.
- [ ] Express equivalent source constructs in one Axi form where safe. For example, check evaluation count and side effects before merging two update expressions. Keep the choice of machine instructions in the compiler.
- [ ] Recheck the port after optimization. Run the [C performance comparison](#what-counts-as-an-improvement) only when both implementations perform equivalent work.

## Offline compiler optimization · Evolve · 11–14

The [selection rules](DESIGN.md#how-the-compiler-chooses) apply when the compiler has evidence. The C program remains a control. The search history answers “What have we tried?” The smaller snapshot answers “Which implementation should this build use?” A build can replay a snapshot without running the search or shipping the search history.

- [x] Compare [1,024 combinations of native code transformations](../benchmarks/runs/README.md), retain validated candidates and replay the selected implementation. Separate search timings from an independent timing run.
- [x] Keep a [local history of earlier attempts](../benchmarks/runs/README.md#what-the-next-search-remembers). Reuse matching trials, including rejected program variants. Check that adding a new candidate leaves earlier attempts untouched.
- [x] Save [portable search results](../benchmarks/common/README.md#resuming-a-search) automatically and link them from AIM. Resume from a clean checkout and use earlier leaders as starting points on a different machine.
- [x] Replay a selection from a frozen software snapshot. Reject stale implementations and account for [cost over repeated runs](DESIGN.md#cost-over-repeated-runs).
- [x] [Guide native code generation with measured costs](../benchmarks/common/README.md#how-evolve-chooses-what-to-try). Keep earlier eligible results, expand the two best recipes and compare the outcome with a full search on the [line index](../benchmarks/line_index/README.md).
- [x] Compare [stable insertion and counting sort](../benchmarks/record_sort/README.md) from the same Axi source. Preserve the original loop when a guard fails.
- [ ] Measure the cost of a late guard failure, odd lengths, wide keys and nearly sorted records. Check the crossover across input sizes.
- [x] Explore [different internal counter layouts](../benchmarks/histogram/README.md) for the same record, preserving intermediate observability constraints and the public ABI.
- [x] [Generate new longest-run algorithms](../benchmarks/runs/README.md#generated-run-plans) by moving, adding or removing probe branches. Test the generated native code against C23, use measurements to generate descendants and replay validated plans in another program.
- [ ] **11. Measurement-guided generation.** Extend the search to layout and language constructs. Automate up to 10,000 trials without a model call per trial. Record elapsed time, rejected variants and results on held-out inputs.
- [x] [Reuse checked operation choices across programs](../evolve/README.md) for stable record sorting and first-longest-run reductions. Recheck applicability, retain runtime fallbacks, report provenance and supply the candidate to a new offline search.
- [ ] **12. Accumulated knowledge.** Extend the operation index to further contracts. Distinguish workload distributions with different winners and attribute measurements when several operations share an entry. Flag unfamiliar combinations for evaluation.
- [ ] **13. Evolution history.** Track parent versions, transformations and measured changes in the descriptor. Test whether the descriptor explains a selection without reading the full Git history.
- [ ] **14. Reversible evolution.** Record the version of the semantics used for each result. Invalidate stale measurements or proofs when assumptions change, and demonstrate rollback to a verified predecessor.

### Possible future direction · Evolve as a separate project

Explore sharing optimization knowledge across languages and frameworks while keeping Axi and its native compiler in this repository. The aim is to let an AI use earlier results before writing code and avoid spending hours and tokens rediscovering the same solution.

- [ ] Separate the portable operation contract and optimization strategy from target-specific code in the [operation index](../evolve/README.md). Record when each strategy applies, which alternatives failed and the workload and environment behind each measurement.
- [ ] Use a CI build matrix for supported targets such as Angular, React, Java and Go. Build each implementation, including AI-generated candidates, check its behavior and benchmark it on that target. Publish validated implementations as versioned packages that projects can add as dependencies.
- [ ] Include machine-readable guidance with each package. Let Codex query Evolve through MCP for applicable strategies, constraints and prior results.
- [ ] Evaluate a harness that uses a pre-edit hook to fetch relevant guidance through MCP and pass it to Codex before it changes application code. Allow Codex to explain deviations. Have the harness run tests and benchmarks in the receiving application and feed the results back to Evolve.
- [ ] Preserve Axi’s deeper integration. Its compiler can recognize a typed operation, check the recipe’s assumptions, generate native instructions and record the choice in AIM. Keep search offline and allow standalone builds without an Evolve dependency.
