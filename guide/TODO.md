# Axi research summary and TODO

[Project overview](../README.md) · [Design guide](DESIGN.md)

## The idea

**Beyond faster inference. Toward less inference.** Axi asks how much work an AI could stop repeating if it could turn successful solutions into explicit, verified operations. The long-term goal is a system that learns when to reuse them, can explain its choices and can revise them as evidence changes.

The starting point is a systems language that competes with C. Writing a compiler in assembly alone would leave the central question unanswered. What if the language expressed data layout, dependencies, permitted effects and correctness conditions directly, so the compiler had less to rediscover? Optimize the representation, the time to compile and run it, and the amount of context an AI needs to change it safely. Give humans an inspectable translation when the machine representation is hard to read.

Three ideas connect the language to the wider project.

1. **Move search into the development of the language and its knowledge base.** Explore many variants, reject incorrect ones and keep the evidence. Ordinary compilation should select and compose applicable implementations without repeating the search.
2. **Make the evidence cheap to read.** A compact compiler-generated descriptor should tell an AI what an operation guarantees, what it costs, where those figures apply and how it evolved. An AI could compare alternatives without rereading the code, reconstructing Git history or profiling the same case again.
3. **Reuse the same semantics at larger scales.** Functions, modules and overlapping subgraphs would carry compatible descriptions. A verified operation could run on a CPU, move into dedicated hardware or participate directly in a neural network. A model could learn when to use it and retain the neural path for uncertain cases.

## Order of work

Publish the concept first. Starting a prototype is a separate decision. The 18 numbered considerations below cover measurements, mandatory guarantees and long-term design constraints. The prototype and benchmark choices are proposals. No performance gain has been demonstrated.

The numbers preserve the links between ideas. Composition (14) extends the descriptor (10), and isolation (15) extends correctness (6). They belong in the first design even if their full evaluation comes later. Knowledge consolidation (17) and adaptation of existing models (18) answer separate questions.

## 0. Publish the concept

- [x] Establish Axi as the umbrella project and record its [short description](../README.md).
- [x] Draft a single [static concept site](../website/README.md) in this repository. Use one worked example to show how a verified operation could move from software to hardware and into a model.
- [ ] Review six working names for the project areas on the landing page. Use Axi for the language and compiler, AIM for metadata, Proof for verification, Bridge for translation, Evolve for optimization and KEU for hardware.
- [ ] Decide whether to add a custom domain to the GitHub Pages site. Give readers separate access to the concept, specification, research questions and reproducible results as they become available. Select GitHub topics such as `deterministic-computing`, `formal-verification` and `token-efficiency`.
- [ ] Decide whether to run the experiment below. A useful first result would establish where one design choice helps, what it costs and when it fails.

## 1. Establish a baseline

See the [comparison protocol](DESIGN.md#measuring-the-whole-task) for the controls and evidence behind criteria 1–6.

- [ ] Use element-wise addition of two arrays as a first benchmark. Define the element type, length, overflow behavior and permitted memory overlap. Specify the expected output and which inputs must be rejected.
- [ ] Implement a C reference. Check whether Zig, Neper, Rattle and Blood support a reproducible comparison for this task. Use Rust and Go as controls where appropriate. Record versions, flags, hardware, inputs and any gaps in the proposed comparison.
- [ ] Extend the [low-level measurements](DESIGN.md#language-and-runtime-boundaries) to memory, layout, arithmetic, synchronization and I/O as the corresponding primitives become available.
- [ ] Run repeated trials on identical inputs. Report the spread as well as the median. Keep some sizes and input patterns out of the optimization loop for a final check.

### What counts as an improvement?

Apply the first six criteria to the same task and change request. Reject incorrect variants before ranking the rest.

| # | Criterion | Evidence to collect |
|---|---|---|
| 1 | Execution speed | Time per element and throughput across input sizes |
| 2 | Compilation speed | Clean build time and incremental time after one edit |
| 3 | Memory use | Peak memory during compilation and execution, measured separately |
| 4 | AI token use | Input and output tokens across generation, edits and retries, with model and tokenizer recorded |
| 5 | AI context | Peak context needed for a correct edit using full source versus a focused semantic query |
| 6 | Correctness | Contracts checked, invalid inputs rejected, reference results matched and remaining proof obligations listed |

## 2. Build the smallest native prototype

Follow [one operation through the compiler](DESIGN.md#one-operation-from-contract-to-code) before expanding the language.

- [ ] Define a minimal language core for the example. Make layout, ownership, bounds, effects and parallelism explicit. Keep application libraries outside the core.
- [ ] Represent the operation as a typed graph with stable identifiers, explicit inputs, outputs and state. Check preconditions, postconditions and invariants. Record which properties the compiler proves and which still require tests.
- [ ] Try direct x86-64 Linux code generation without going through C or LLVM. Compare the executable and build time with the baseline.
- [ ] Expose reusable skills, dependencies, contracts and concise diagnostics through the language tools. Test whether an AI can safely change one operation using only the relevant context.

## 3. Reuse measured results

The [selection rules](DESIGN.md#how-the-compiler-chooses) explain how the compiler handles missing evidence and unfamiliar targets.

- [ ] **7. Two-way translation.** Use [Axi as the shared representation](DESIGN.md#language-migration-through-axi) for migration between any two supported languages. Start with a round trip for a small Rust subset. Check observable behavior, inspect the generated Rust and measure both the translated program and the translator.
- [ ] **8. Measurement-guided generation.** Generate variants of the layout, language constructs and machine code. Automate up to 10,000 trials without a model call per trial. Record elapsed time, rejected variants and results on held-out inputs.
- [ ] **9. Accumulated knowledge.** Store verified implementations with their applicability conditions. Search for better variants when updating the knowledge base. During normal compilation, check the conditions and reuse an eligible implementation. Flag unfamiliar combinations for evaluation.
- [ ] **10. Code Cost Descriptor.** Emit compact compiler metadata that an AI can read without running a profiler. Preserve raw metrics, units, target, workload, guarantees and evidence status (measured, proven, estimated or unknown). Test a versioned weighting profile and a calibrated AI Cost Unit (ACU) for generation, modification and translation. Keep correctness mandatory under every profile. Compare scores only under matching conditions. Measure descriptor size and lookup cost.

## Longer-term research

Preserve the option to [reuse operations in hardware and neural networks](DESIGN.md#hardware-and-neural-execution) when designing the first representation. Implementation depends on what the prototype demonstrates.

- [ ] **11. Hardware co-design.** Map one verified operation to an FPGA as a possible Knowledge Execution Unit (KEU). Check equivalence with software and measure latency, energy, area and data transfer.
- [ ] **12. Evolution history.** Track parent versions, transformations and measured changes in the descriptor. Test whether the descriptor explains a selection without reading the full Git history.
- [ ] **13. Neural integration.** Define a versioned numerical interface for feedback inside a network. Keep the exact semantic record independent of the model’s encoding.
- [ ] **14. Composition.** Connect operation, function and module descriptors into a graph. Check where shared memory, cache behavior or data movement invalidate a simple sum of costs.
- [ ] **15. Isolation.** Encode allowed resources and effects in the language. Verify that forbidden accesses cannot be emitted for statically checked cases. Document any residual runtime checks.
- [ ] **16. Reversible evolution.** Record the version of the semantics used for each result. Invalidate stale measurements or proofs when assumptions change, and demonstrate rollback to a verified predecessor.
- [ ] **17. Neural knowledge consolidation.** Extract a repeated behavior from a model, formalize its domain and store an independently verified operation. Test whether a learned gate can reuse it, feed the outcome back into the model and eventually skip redundant computation.
- [ ] **18. Neural retrofit compatibility.** Adapt an existing pretrained network without requiring full retraining. [Map overlapping subgraphs](DESIGN.md#feedback-inside-an-existing-network), evaluate a gate or adapter with the original weights frozen, and preserve the original path for fallback. Measure net savings and effects on other capabilities before pruning.
