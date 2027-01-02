# Can Axi replace work inside an existing model?

The [learned gate](GATE.md) routes a narrow class of greedy decisions to native addition after the first decoder block. The [zero-state rewrite](DELTA.md) tests a rule on different inputs with no saved answers. See [which computations were skipped](RESULTS.md) for the later experiments with exact matches, partial matches and fallback.

The first experiment uses the local Qwen3.5-0.8B checkpoint and the existing `ai-pilot` Playground. Its PyTorch hooks expose the tensors at the boundary we want to study. The standalone Axi compiler has no dependency on the playground, model or inference engine.

## Two different questions at the same boundary

For each decoder layer, let `x` be the residual entering the post-attention normalization and `u = MLP(norm(x))` the update. The output is `y = x + u`.

| Question | Experiment | What it establishes |
|---|---|---|
| Can Axi reproduce the final addition? | Observe both operands and compare Axi's sum to the original layer output. Keep the original result. | Whether the graph, interface and rounding agree on observed tensors. Both operands have already been computed. |
| Could we omit the update? | In a separate pass, use the existing `Playground.ablate_mlp` to replace one MLP's output with zeros. | How sensitive next-token probabilities are to that intervention. The MLP still executes, so this measures no speedup. |

The first question tests the [compiler](../../compiler/README.md). The second illustrates why an exact arithmetic result alone cannot justify removing a learned computation. Both experiments leave the weights unchanged.

## Reproduce the observation

On x86-64 Linux, use the compiler prerequisites plus GNU ld. Supply a local checkout with the Playground API, its Python environment and the pinned model already available. From the Axi root, run

```sh
../ai-pilot/.venv/bin/python -B experiments/retrofit/shadow.py ../ai-pilot --probe-layer 12
```

Omit `--probe-layer` to run only the comparison. The script builds [residual.axi](residual.axi) in a temporary directory, reads AIM from the object and checks the graph before calling it. It observes finite CPU BF16 tensors of equal shape, widens them to contiguous binary32, adds them and rounds the result back to BF16. It exits unsuccessfully on any mismatch or skipped observation. No activations, weights or prompt history are written to the repository.

The JSON output includes the checkpoint revision, graph and implementation IDs, layer and shape. Feedback version 1 records observed agreement, elapsed adapter nanoseconds including conversions, and net inference savings. The validity mask `[1, 1, 0]` leaves savings unknown. This feedback is recorded for analysis. The model never consumes it in this experiment.

### First observation

Playground revision `1734b83`, Qwen3.5-0.8B revision `2fc06364715b967f1860aea9cf38778875588b17`, CPU BF16, eager attention, no cache. The three fixed text inputs covered 24 layers each. All 319,488 output elements matched bit for bit across 72 observations, with zero skipped. This sample gives no guarantee for arbitrary tensors or other checkpoints.

In separate passes, zeroing the MLP output at layer index 12 changed the next-token distribution by the following amounts. Total variation is half the sum of absolute differences in probabilities across the vocabulary. Zero means identical distributions.

| Input | Total variation |
|---|---:|
| `A` | 0.26256 |
| `A short test of residual addition.` | 0.12312 |
| `2 + 3 =` | 0.05181 |

The effect depends on the input. These three observations cannot establish a safe threshold or estimate task accuracy. The original route remains active in every comparison.

## What could actually improve?

1. **Find a repeated computation.** Look for a bounded, independently checkable behavior of a region that produces an expensive update. Record its incoming state, output consumers, overlapping regions, model revision, precision and domain. A graph node denotes an operation. A hidden channel can contribute to many behaviors.
2. **Propose a cheaper route.** Derive an Axi operation from inputs available *before* the expensive region. Compare against frozen-model outputs on separate discovery and validation data. Check the numerical contract and downstream quality, including unrelated tasks and later tokens. Preserve every shared value still used elsewhere.
3. **Learn when to route.** Keep base weights frozen initially. Train a small gate on pre-region features and measured outcomes. Reject unsupported inputs by contract. Fall back on uncertain cases. A gate that needs `u` to decide whether to compute `u` cannot save that work.
4. **Test actual skipping.** Run the original and candidate policies on held-out workloads. Count work avoided after accounting for remaining consumers. Include routing, conversions, transfers, fallback, memory and latency. Define quality budgets before evaluation. Keep the earlier graph, weights and routing policy together for rollback.

This separates improvements to the Axi implementation, changes to a learned routing decision and changes to the underlying neural weights. The later [reuse experiment](RESULTS.md) measures deterministic routing with unchanged weights. The subsequent [gate experiment](GATE.md) tests a fitted threshold on a bounded task.

Use the existing PyTorch path to test the boundary first. A deployment experiment with a quantized GGUF model in llama.cpp would need its own graph integration and evidence for that precision. The separate adaptive-llama experiment in `ai-pilot` offers a small setting for studying structural changes and replay. Its results cannot be transferred directly to Qwen. A new runtime becomes relevant if existing engines cannot express a validated route or avoid executing the original region.

See [the 18 design constraints](../../guide/DESIGN.md#one-design-across-all-18-considerations) and [the outstanding research questions](../../guide/TODO-RESEARCH.md).
