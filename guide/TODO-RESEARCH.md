# Axi TODO · Independent research

[Language and compiler TODO · 1–14](TODO.md) · [All 18 considerations](DESIGN.md#one-design-across-all-18-considerations) · [Project overview](../README.md)

**Beyond faster inference. Toward less inference.** Can a model recognize a computation it has solved before and reuse a checked operation? Can a hardware implementation execute that operation efficiently after accounting for data movement?

These questions can use Axi contracts when they are ready. Each experiment needs its own reference, correctness criteria and cost measurements. Progress here is independent of the language release. A faster native program alone tells us nothing about the amount of neural computation avoided.

## Deferred model and retrofit research · 15–17

The [retrofit testbed](../experiments/retrofit/README.md) uses existing models to investigate delegation and model optimization. Resume with a specific model, a quality budget and a measurable objective.

- [x] Apply an [algebraic rule](../experiments/retrofit/DELTA.md) inside Qwen across different inputs. Check shared dependencies and unsupported states.
- [x] Fit a selector on frozen Qwen activations and check each greedy choice and layer call within a [finite grammar](../experiments/retrofit/GATE.md).
- [ ] **15. Neural integration.** Define a versioned numerical interface for feedback inside a network. Keep the exact semantic record independent of the model’s encoding.
- [ ] **16. Neural knowledge consolidation.** Extract a repeated behavior from a model, formalize its domain and store an independently verified operation. Test whether a learned gate can reuse it, feed the outcome back into the model and eventually skip redundant computation.
- [ ] **17. Neural retrofit compatibility.** Adapt an existing pretrained network without requiring full retraining. [Map overlapping subgraphs](DESIGN.md#feedback-inside-an-existing-network), evaluate a gate or adapter with the original weights frozen, and preserve the original path for fallback. Measure net savings and effects on other capabilities before pruning.
- [ ] For model compression, compare stored bytes, parameter count, peak working memory and quality on held-out tasks. Track skipped work and latency separately.

## Deferred hardware research · 18

The [hardware path](DESIGN.md#hardware-research) starts from a stable operation and a chosen device. A simulated lane checks a projection. Physical measurements belong to a separate experiment.

- [ ] **18. Hardware co-design.** Map one verified operation to an FPGA as a possible Knowledge Execution Unit (KEU). Check equivalence with software and measure latency, energy, area and data transfer.

## Project presentation · outside the numbered research plan

- [x] Establish Axi as the umbrella project and record its [short description](../README.md).
- [x] Publish a single [interactive concept site](https://fssrepository.github.io/axi/) in this repository.
- [ ] Review six working names for the project areas on the landing page. Use Axi for the language and compiler, AIM for metadata, Proof for verification, portability for AI-authored ports, Evolve for optimization and KEU for hardware.
- [ ] Decide whether to add a custom domain to the GitHub Pages site. Give readers separate access to the concept, specification, research questions and reproducible results as they become available. Select GitHub topics such as `deterministic-computing`, `formal-verification` and `token-efficiency`.
