# Axi design guide

[Project overview](../README.md) · [Research summary and TODO](TODO.md)

**Status** — Research concept. The principles below describe the intended behavior. The array contract, example records, scoring rule and target platform are proposals for testing it. They define no public syntax, binary format or performance guarantee.

## What should become cheaper?

Consider an AI changing one array operation in a large project. It needs to understand the callers, preserve memory and arithmetic rules, choose an implementation, check the result and explain why it chose that code. A shorter spelling for the operation saves little if the model still reads the project and repeats that investigation on every edit.

Axi would let the AI ask for the operation’s contract, affected callers, eligible implementations and previous measurements. If the contract and environment match, the answer could be a few identifiers and values. If an assumption changes, the answer should identify exactly which guarantee or measurement needs attention.

There are two distinct hypotheses to test.

- **During development**, structured queries, incremental checking and reuse of measured implementations could reduce tokens, context, build time and repeated engineering work.
- **During inference**, a trained model could eventually route a familiar computation to a deterministic implementation. This needs a separate experiment measuring the work actually skipped inside the model.

A win in the first experiment gives no estimate of savings in the second.

## Why start with a language?

The compiler’s implementation language, the program’s representation and the instructions the compiler emits are independent choices. The first question for Axi is which facts a conventional optimizer has to recover that an AI could state and a checker could verify up front.

For example, if the destination of an array operation is known to be disjoint from its inputs, a compiler can consider processing several elements at once. The language can express the relationship directly. The checker still has to establish it, and the target still determines which instructions are available.

### Responsibilities

| Area | Responsibility | Boundary |
|---|---|---|
| Axi language | Describe typed operations, layout, ownership, lifetimes, effects, contracts and permitted parallelism. | Keep network services, application frameworks and domain algorithms in libraries. |
| Proof | Check resource access, bounds, invariants and transformation obligations. | Distinguish a proved property from one tested on examples. |
| Compiler | Parse, check, lower to a typed graph, select implementations, emit native code and link it. | Keep routine compilation deterministic for fixed inputs and a fixed knowledge snapshot. |
| Axi Intelligence Metadata (AIM) | Index semantics, costs, evidence, dependencies and history. | Make small queries possible without loading full source or running a profiler. |
| Bridge | Import a supported subset of another language and emit readable, optimized code for human review. | Report semantic gaps explicitly. |
| Evolve | Search, measure, validate and retain better implementations and representations. | Run expensive exploration separately from a normal build. |
| Knowledge Execution Unit (KEU) | Explore dedicated hardware for operations whose semantics are stable. | Account for communication with the rest of the system. |

These are conceptual responsibilities within one project. They do not require separate repositories or services.

### Language and runtime boundaries

Start with a small regular grammar and a canonical representation for each operation. Compare alternative encodings on complete editing tasks. The human-facing form can be generated from the same representation. Require explicit conversions, allocation, ownership transfer and side effects. Keep stack, heap and arena lifetimes visible. Avoid an implicit collector in the proposed native core.

The core has to describe what can execute concurrently and which data each operation owns. A runtime may supply allocation, scheduling, threads and low-level I/O. Distinguish costs incurred by a user-space scheduler from work done by the operating system. Introduce a primitive when a benchmark needs it.

| Question | Controlled comparison | Evidence |
|---|---|---|
| Which layout suits the access pattern? | Array of structures versus structure of arrays, first reading one field and then entire records | Bytes moved, cache misses and time per record |
| Which memory policy fits the lifetime? | Reuse a buffer, allocate per operation or allocate from an arena | Allocation count, peak bytes, fragmentation, copy and initialization bandwidth |
| Which representation helps arithmetic? | Scalar versus SIMD operations on arrays and buffers | Cycles per element, instructions, tail cost and code size |
| Where does concurrency pay off? | One thread, worker queues and parallel partitions under equal work | Startup, context switches, queue delay, atomic and lock contention, throughput |
| How costly are system boundaries? | Small versus batched reads and writes of the same data | System calls, latency and bandwidth |

Measure these counters in controlled experiments. Reuse the resulting evidence through the descriptor during ordinary compilation. Include any temporary measurement overhead in the experiment record.

### AI as the primary author

Make a reusable skill a machine-readable description of a permitted transformation. Give it an input pattern, required facts, allowed effects, result contract and checks. The checker must independently validate the result. A prompt claiming that the edit is safe supplies no evidence.

Express module dependencies, permitted tool calls, task prerequisites, ownership and change events as typed project data. For example, two agents could edit independent modules against a fixed interface revision. A contract change would mark dependent tasks for review. A conflicting edit to the same resource would require a fresh ownership and revision check. Preserve project knowledge between edits in the versioned index.

For an edit, resolve the operation ID, read its public contract and query the reverse dependency graph. Request implementation details only when needed. Apply an edit to the intended version, recheck affected obligations and return compact diagnostics with the operation ID, failed condition and missing fact. If another edit changed the version, refresh the affected context first.

A change to the body with an unchanged contract may preserve caller proofs that depend only on that contract. A changed output type, memory rule or effect invalidates those assumptions. Track these dependencies explicitly. Keep the index, AI queries and edit coordination in the toolchain so the generated program pays no runtime cost for them.

## One operation from contract to code

**Proposed first experiment.** Add two arrays element by element. This exposes layout, aliasing, arithmetic, vectorization and boundary behavior while keeping the reference implementation small enough to inspect.

| Property | Proposed contract for `add_u32`, revision 1 |
|---|---|
| Inputs | Two contiguous readable arrays of unsigned 32-bit elements, each of length `n`. The inputs may share storage. |
| Output | One writable contiguous array of the same length, disjoint from both inputs. |
| Arithmetic | For each index `i` from zero through `n - 1`, write `(left[i] + right[i]) mod 2^32`. |
| Effects | Read the inputs and write only the output range. No allocation, I/O or hidden shared state. |
| Empty input | For `n = 0`, perform no memory access. |
| Failure | Reject mismatched lengths, insufficient writable storage and forbidden overlap before any write. Check that the byte range fits the target address space. |

For a first native build, use statically known lengths and storage regions. A caller that cannot establish a required fact gets a diagnostic. A future adapter for dynamic input could validate the conditions once at its boundary. Measure that cost explicitly if introduced.

### Three levels of correctness

1. **Structural checks** cover types, storage lifetimes, memory ranges and access permissions. Extend module visibility to permitted calls, reads, writes, state changes, system calls, hardware actions and resource limits. For this operation, a call that performs I/O or writes into an input must fail checking before emission. Inspect the emitted code to test that the backend preserves the restrictions.
2. **Logical guarantees** express the result and invariants in the operation contract. For array addition, proving safety alone would still allow an implementation that writes zeros. The logical obligation covers every result element under the specified arithmetic. A later domain operation could also require stable ordering or uniqueness across groups.
3. **Dynamic checks** cover facts that depend on external data or behavior outside the proof boundary. Generate boundary cases where possible and record remaining runtime checks. Validate external inputs before relying on statically established assumptions.

### Examples to keep as tests

| Case | Expected observation |
|---|---|
| `[1, 4294967295, 7]` plus `[2, 1, 0]` | Output is `[3, 0, 7]`. Inputs are unchanged. |
| Both inputs refer to `[3, 5]` | A separate output receives `[6, 10]`. |
| Output begins one element inside an input | Reject even if a particular loop order appears to work. |
| Two input lengths differ | Reject and leave the destination untouched. |
| Length is zero, one less than a vector width, exactly one width or one greater | Match the scalar reference and leave surrounding sentinel values unchanged. |

### Compiler path

1. Parse the operation and resolve the types, array lengths, storage regions and permitted effects. Store those facts on a target-independent graph.
2. Check that each read is defined, each write is permitted and the arithmetic matches the contract. Reject an unproved mandatory condition. Eliminate a runtime check only where its obligation has been discharged.
3. Look up implementations for the contract and target. A scalar loop may cover every supported length. A vector implementation may require extra target features, alignment or a scalar tail.
4. Emit one selected implementation. The proposed first backend targets x86-64 Linux directly. Document the calling convention, object format, linker and any external runtime dependencies so the comparison includes their costs.
5. Compare the generated program with an independent C reference and the explicit examples above. Inspect generated accesses and boundary behavior. Store the evidence alongside the implementation.

The distinction between specification and implementation matters. A checker might establish that every graph access is in bounds while a backend still emits a wrong instruction. Track the graph proof, lowering assumptions and executable tests separately. Narrow a unit test suite only when a specific guarantee covers its purpose. A general claim that generated programs are correct would require much stronger evidence.

## How the compiler chooses

The knowledge base is a collection of operations and candidate implementations. Each candidate states **when it applies**. A compiler can reuse an answer only within those conditions.

| Situation | Selection behavior |
|---|---|
| Contract, target, required guarantees and measurement conditions match | Compare eligible candidates under the selected cost profile. Record the winner and why it won. |
| A fast candidate requires alignment or an instruction the caller cannot guarantee | Exclude it. Use a more general verified implementation if one qualifies. |
| The implementation remains valid but the workload or processor changed | Retain applicable correctness evidence. Mark the old cost as inapplicable to this ranking. |
| Candidates are correct but costs are missing or incomparable | Use a declared deterministic baseline if available. Record that optimality is unknown and queue measurement separately. |
| No implementation satisfies the mandatory guarantees | Return the unmet conditions. No executable is produced for that operation. |

For example, consider an implementation that handles groups of eight with no tail. At length nine it is ineligible even if it won every previous timing trial. At length eight it is eligible only if all its other preconditions hold. A version with a scalar tail is a distinct candidate with its own evidence.

### What the descriptor carries

The **Code Cost Descriptor** is the compact part of AIM that answers a selection query. The compiler could emit a small header or a separate binary section containing identifiers and a summary. Larger records can live in an indexed store. The executable should be able to run without reading this metadata.

| Record | Information needed |
|---|---|
| Semantic identity | Operation ID, contract revision, input and output types, units, state, effects, numerical tolerances and dependencies |
| Implementation | Candidate revision, target features, layout constraints, code generator version and applicable input range |
| Evidence | Claim, scope, status, checker or measurement method, artifact identity and assumptions |
| Costs | Raw values and units, workload, hardware, sample distribution, model and tokenizer where applicable |
| Selection | Profile ID and revision, normalized score when comparable, eligibility and explanation |
| Lineage | Parent revisions, transformation, changed assumptions, measured differences and rollback target |

Keep **proven**, **measured**, **estimated** and **unknown** distinct for each property. A missing measurement must never look like a zero cost. An estimate of typical latency cannot establish a worst-case deadline.

An illustrative query result for a nine-element call follows. The names and fields are examples. No timing data is implied.

```json
{
  "operation": "add_u32",
  "contract_revision": 1,
  "length": 9,
  "candidate": "eight_wide_without_tail",
  "eligible": false,
  "failed_condition": "length % 8 == 0",
  "execution_cost": { "status": "unknown", "value": null }
}
```

A useful prototype would compare the bytes and tokens required for this decision with the cost of reading the source and build history. The size of the header is an experimental result. Include the cost of any follow-up lookups.

### Calibrating AI cost

Record the cost of generating, editing and porting an operation separately. Retain the cost of checking correctness, machine code size, allocation count and measured parallelism alongside build and execution costs. This makes it possible to spot a cheaper edit that merely shifts work to verification.

The proposed **AI Cost Unit (ACU)** would compare models on a versioned suite of identical tasks with the same acceptance conditions. Define a reference model and task mix, record variation across repeated runs and keep failed attempts in the total. Calibrate each model on that suite, then check whether the conversion still predicts cost on unseen tasks. If it does not, publish task-specific results and the raw counts. Do not silently convert tokens between tokenizers or compare different calibration versions.

### Ranking without hiding trade-offs

Choose weights when developing the optimization policy. Store a versioned profile ID and, when meaningful, its computed score with the descriptor. This lets a caller compare a few values while preserving the original measurements for a later policy change.

One possible trial uses a weighted sum of candidate-to-baseline ratios. For each lower-is-better metric, divide the candidate value by a positive reference value from the same experiment. Use nonnegative weights summing to one. A ratio below one indicates lower cost. Reject missing required values or incompatible conditions for scoring. Keep correctness, access restrictions and hard resource limits outside the score.

For a concrete example, a variant with half the build time and 10% higher execution time scores `0.75 × 0.5 + 0.25 × 1.1 = 0.65` under a build-heavy profile. With weights of 10% and 90% it scores `1.04`. The baseline scores `1` in both cases. These are illustrative ratios. Record the profile with the choice so an AI can explain why the winner changed.

### History, composition and rollback

Store the parent, transformation, reason and evidence for each revision. Preserve rejected experiments separately from selectable candidates. Pin a knowledge snapshot for each build. Resolve equal scores by a stable rule and retain the selection record so another build can reproduce it.

An operation descriptor summarizes a single action. A function connects actions. A module exports contracts, resource access and dependencies. A graph descriptor can describe a connected region spanning several modules or neural layers. Start a query at the largest relevant boundary and descend only when its summary is insufficient.

For example, two loops can each be fast in isolation and still be costly together because they write and reread an intermediate array. Compare the composed program with a fused candidate. Recheck aliasing, observability of the intermediate result and numerical behavior before crediting any savings.

If a later check exposes a faulty transformation, invalidate affected descendants, withdraw them from selection and replay the last compatible snapshot. A new CPU may require new measurements. A change from wrapping to saturating addition changes the contract itself and requires a fresh correctness check.

## Measuring the whole task

Use the [six baseline criteria](TODO.md#what-counts-as-an-improvement) for the same operation and the same requested edit. A useful edit is to extend a multiple-of-eight implementation to arbitrary lengths. Keep the arithmetic and memory contract fixed. This tests whether the tools can identify precisely what changed.

| Experiment | Hold constant | Compare |
|---|---|---|
| Execution | Hardware, input data, layout, output checks and warm-up policy | Scalar C, optimized C and eligible Axi variants. Report time per element, throughput, memory and variation by size. |
| Compilation | Source revision, target, tool versions and defined cache state | Clean compilation through linking, a no-change build and the same incremental edit. Separate checking, selection, emission and linking. |
| AI-assisted edit | Task, acceptance tests, model version, tokenizer, tool permissions and starting state | Full source context versus a descriptor query with access to details on demand. Include failed attempts, tool responses and verification. |
| Reuse | Same operation, knowledge snapshot and inputs | First discovery, later selection, and a changed assumption that must invalidate the selection. Record search cost separately. |

Count input tokens, output tokens, peak context, elapsed time and successful edits. A short prompt followed by many retries may cost more overall. For cross-model comparisons, publish raw figures and a ratio to each model’s own reference run on the same task. Keep price schedules separate so a pricing change cannot alter the historical measurements. Treat a universal AI cost unit as an open research question.

C is the first execution baseline. Investigate Zig for low-level control, Neper for context efficiency, Rattle for verification and Blood for incremental work. Rust and Go are possible controls. Verify which versions are available, what they actually support and whether the same task can be run. Mark unsupported cases explicitly. A missing comparison tells us nothing about relative speed.

### Developing the knowledge base

1. Choose one variation axis, such as layout, loop structure, representation or vector width. An AI can propose the search space and the checks.
2. Generate variants mechanically. Record why a variant failed to compile, failed a contract, produced the wrong answer or exceeded a resource limit.
3. Time the remaining candidates under controlled conditions. Repeat measurements, vary trial order and report dispersion. Keep some lengths and input patterns out of the search.
4. Recheck promising candidates on held-out cases. Retain the conditions under which each wins. If the measured difference is indistinguishable from noise, record it as inconclusive.
5. Freeze a new knowledge snapshot and replay the edit without repeating the search. Record selection time, descriptor lookups and evidence reused.

The target of up to 10,000 trials tests how cheaply this loop can run. Start with a small sweep and report trials per second, total time, model calls and rejected variants. A trial need not invoke a model. Account for offline costs when estimating break-even. If discovery costs 100 seconds and each subsequent reuse saves 2 seconds after lookup, 50 reuses recover the initial cost. If the saving is zero or negative there is no break-even point.

### Language migration through Axi

**Source language → Axi → target language.** Give each supported language an importer and an emitter. The importer maps code into a shared, typed representation of behavior. The emitter selects an implementation for the requested language from the same representation. This would let a new language participate in migrations without building a separate translator for every pair.

The common contract must carry memory ownership, effects, arithmetic rules and error behavior. For example, the [migration illustration](https://fssrepository.github.io/axi/#migration) shows how a single wrapping addition could be expressed in four languages. The snippets are hand-written examples. Support for migration would require testing both directions and reporting any constructs the target cannot preserve.

Start with a Rust subset that expresses the same array operation. Import its types, borrowing constraints and explicit wrapping arithmetic. Translate through the graph and emit readable Rust. Compare outputs, permitted aliasing, effects and failure behavior with the original. Reject unsupported constructs with a diagnostic. Preserve the original contract even when a faster translation is available.

People should be able to inspect the generated code and the reason a transformation was selected. Track the translator’s own execution cost and the performance of its output separately. A cheap translation that produces expensive code can still lose overall.

## Hardware and neural execution

### Hardware path

Keep semantic IDs stable across a CPU implementation, a circuit and an operation invoked from a model. Add target-specific fields only where relevant. Examples include precision, error bounds, worst-case latency, bandwidth, energy per operation, area and parallelism. Keep exact values and applicability conditions available alongside any normalized representation.

A possible first KEU experiment would map the same array contract to a simulator and then an FPGA. Replay the software examples, including overflow and boundary cases. Measure transfer, setup and synchronization alongside compute time. Compare end-to-end latency and energy with the CPU for different batch sizes. A dedicated chip remains a later decision.

### Feedback and learning

A neural unit could propose an operation, a deterministic unit could execute it, and the next decision could consume a compact numerical feedback vector. Candidate fields include contract validity, latency, memory, AI cost, improvement over the parent and confidence in the mapping. Preserve an explicit mask for unknown values. Keep the exact evidence accessible so confidence can never substitute for a required proof.

The feedback could affect the next activation, guide later training and determine which implementation enters the knowledge base. Evaluate these effects separately. For a robotics example, a learned component might interpret a scene and choose a target while a verified operation transforms coordinates. Its contract must state units, precision, valid ranges and timing assumptions. An out-of-range input must trigger the defined fallback.

### Feedback inside an existing network

The long-term question is whether a model can learn to delegate part of its **internal computation**. Calling a tool after generating a response would test a different hypothesis.

1. **Identify a behavior.** With access to a model’s internals, look for a repeated computation with a clear input domain and independently checkable output. Observe activation patterns across varied tasks. A group of active nodes may support several behaviors.
2. **Describe a candidate region.** Record graph boundaries, incoming and outgoing tensors, shape, precision, state, consumers, overlapping nodes and the model revision. Allow a region to cross layers and share nodes with other regions.
3. **Extract a rule.** Derive a candidate operation from observed behavior, write its contract and validate it independently. Matching observed examples alone does not establish equivalence over every possible input.
4. **Run both paths.** Retain the existing network and compare the candidate in parallel on a limited evaluation set. Record disagreements, routing errors and effects on unrelated capabilities. This stage measures fidelity and incurs extra work.
5. **Test a learned gate.** Start with frozen model weights and train a small adapter or gate if feasible. Supply numerical feedback on validity, cost and error through a versioned interface. Route uncertain or out-of-domain inputs through the original path. Test whether accepted cases can actually skip the predicted work.
6. **Reorganize cautiously.** Consider merging, splitting or replacing regions only after checking every remaining consumer. Preserve a reversible mapping to the previous model. Remove redundant nodes only when other capabilities and resource use have been evaluated.

For each proposed replacement, retain the model and region IDs, activation signature, tensor conversions, gate revision, supported domain, evidence of equivalence, confidence, fallback and estimated cost of removing the old path. A hidden representation may participate in arithmetic, language and visual tasks. Test these interactions across modalities. The goal is to preserve shared representations and let one network combine specialized operations as needed.

The proposed learning cycle is to discover a solution, formalize it, verify it, store the conditions for reuse and teach the model when to select it. Existing models may require adaptation or fine-tuning. A future model could expose these boundaries from the beginning. Whether either approach reduces model size is an independent question.

Measure end-to-end inference time and energy, the fraction of cases routed correctly, fallback frequency, compute actually skipped, memory use and quality on held-out and unrelated tasks. Include routing, conversion and data movement. A smaller active computation may leave parameter storage unchanged. Report these outcomes separately.

## Decisions before implementation

| Decision | Suggested first choice | Revisit when |
|---|---|---|
| First deliverable | Publish the concept with one worked example and a clear statement of untested claims. | There is a decision to fund or start the experiment. |
| Language surface and bootstrap compiler | Express one typed operation and its contract. Leave syntax and compiler implementation language open. | A second example exposes a missing construct or implementation constraint. |
| Evidence required for emission | Define a small set of statically checked obligations. List the trusted backend assumptions and keep executable tests. | External inputs, concurrency or an unverified transformation expand the scope. |
| Target and dependencies | Try a single native x86-64 Linux target. Record precisely what the compiler produces and which tools it uses. | The baseline or next target requires a different ABI or backend. |
| Descriptor encoding | Start with inspectable records and measure query cost. | A compact binary encoding can be justified by measured size or latency. |
| Ranking and stopping rule | Publish raw metrics, profiles and uncertainty. Set a trial budget before searching. | A change of workload or goal makes a previous comparison invalid. |

A useful first report would include the contract, reference implementation, tool versions, reproducible inputs, failed cases, timing distributions and one replayable selection decision. It should answer whether a verified implementation could be reused more cheaply, where the result stopped applying and which assumptions remain untested.
