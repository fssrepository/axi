# A deterministic rule inside Qwen

Axi found two products with known results in the first block of Qwen's gated delta computation. The same rule worked for three different text sequences. It needs no previous answer, token match or stored activation.

## Which computation disappears?

A fresh sequence starts with a zero recurrent state `S`. In the first chunk the delta rule reads the old state twice. Simplifying the notation to one head gives

```text
corrected_values = new_values − transformed_keys × S
output           = decayed_queries × S + local_attention × corrected_values
```

For finite operands and zero state, both products with `S` give zero. Axi replaces those products with shaped FP32 zeros. The triangular solve that produced the transformed keys loses its last consumer. The solve producing new values remains live. The model still computes the input-dependent local attention and all subsequent layers.

This is an algebraic simplification under explicit conditions. The source computation can itself be reproducible. The useful change is that whole branches have a known result before the network evaluates them. Finding a rule for a learned behavior across a wider domain remains open.

## How the compiler chooses the boundary

1. [The adapter](delta.py) traces the installed PyTorch implementation with fake tensors and functionalizes mutations. It takes the live graph for the requested attention output. Unused final-state calculations are already absent at this point.
2. The [120-operation graph](examples/delta/delta.region.json) groups queries, keys and values at port 0 and decay and beta at port 1. Its identity includes the input layout through the boundary. The original implementation ID covers the checkpoint, layout and traced operations.
3. [The compiler](../../compiler/maps/rewrite.go) follows literal FP32 zeros through shape-preserving views and expansions. Only a batched product with a known zero right operand qualifies. It walks back from the output, preserving every producer with a remaining consumer. The plan identifies products 85 and 95, removes solve 69 and retains solve 68.
4. The adapter checks the plan against the trace, inserts the zeros and independently checks that PyTorch removes exactly the predicted unused ports. Only the current tensors and the rewritten graph enter dispatch. The original outputs are used by the comparison harness only.

The adapter falls back on a previous state, a requested final state, cache use, a packed sequence, a layout change, more than one 64-token chunk, unsupported flags, precision changes or values outside the tested bounds. The specialized trace is tied to its exact tensor layout. Nonfinite values are significant because a floating-point product with zero can produce NaN. The bounds and differential checks do not constitute a formal proof for all inputs or all rounding behavior.

## Validation

The [recorded run](examples/delta/report.json) used frozen Qwen3.5-0.8B on CPU with 12 threads. The batch contained the first four tokens of three unrelated strings with distinct first tokens. A single traced layout was used across all 18 linear-attention layers. The six full-attention layers retained their original implementations.

| Checked quantity | Observation |
|---|---:|
| Batched matrix product calls removed from the live graphs | 36 |
| Triangular solve calls removed | 18 |
| BF16 intermediate values compared | 442,368 |
| Next-token scores compared | 744,960 |
| Bitwise mismatches | 0 |

Counts are graph operations across the batch. The experiment ran the replacement path inside the model for validation. No timing advantage, learned gate or deployment decision follows from these counts. Measure tracing, validation, guard cost and repeated execution separately before selecting this plan for regular use.

## Reproduce

From the repository root, inspect the saved graph without loading Qwen.

```sh
(cd compiler && go run ./cmd/axic -emit rewrite ../experiments/retrofit/examples/delta/delta.region.json)
(cd compiler && go test -run 'TestZeroProducts|TestRecordedDeltaPlan' ./maps)
```

The Python checks need the [local Playground environment](README.md#reproduce-the-observation). The small tests use three unseen random seeds and check fallback without model weights. The full experiment needs the pinned local checkpoint and a new output directory.

```sh
../ai-pilot/.venv/bin/python -B experiments/retrofit/test_delta.py
../ai-pilot/.venv/bin/python -B experiments/retrofit/delta.py ../ai-pilot experiments/retrofit/build/delta
```
