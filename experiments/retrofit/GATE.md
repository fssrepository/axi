# When can a learned gate hand work to Axi?

For `3+4=`, one internal activation after Qwen's first decoder block selected the same [native addition](../../benchmarks/add_u32/axi/add_u32.axi) used in the C comparison. The model skipped its remaining 23 blocks and vocabulary projection. For `3-4=`, every block ran. The gate made the intended choice for all 50 inputs, including 32 held out during fitting.

**The output contract is one greedy next-token ID.** Both paths start with token IDs. The reference returns the first maximum of the final score vector. The experiment exposes no scores, hidden states or cache. Sampling, chat templates, arbitrary expressions, carry handling and subsequent generation steps are outside the contract. The [earlier delta experiment](DELTA.md) checked a different, stricter output boundary.

## What was learned?

1. **Define the domain before fitting.** Use four unpadded tokens matching `[0-4][+-][1-5]=`. The two operand ranges keep every possible sum between 1 and 9. Verify the tokenizer, vocabulary and token positions. Train on left operands 0, 2 and 4 paired with right operands 1, 3 and 5 for each operator. Hold out the other 32 expressions.
2. **Compare candidate operations with Qwen.** For each operator, count agreements with the original greedy token. Require one unique perfect match across the two groups. This prototype can lower only a winning addition. It aborts on a tie, an unsupported winner or a failed arithmetic check.
3. **Fit a selector inside the model.** Label examples by whether their operator group qualified. Search the 1,024 channels at the operator position after block one, in both directions. Choose the widest gap separating all training labels and put the threshold halfway across it. The learned test was `hidden[0, 1, 490] < -0.014404296875` on finite BF16 values. The selector receives a hidden row. The outer domain check knows the allowed syntax, and the native operation reads both operand IDs.
4. **Freeze and check the whole domain.** Run the original and the gated step. Count actual calls to each layer. Require the exact token and expected layer calls for every case, including rejections. Compare every native sum independently with integer arithmetic. Abort on any error.
5. **Simplify the decision.** Across this entire finite domain the fitted gate agreed exactly with testing the operator token for `+`. The direct route checks the grammar and operator before calling the native kernel, skipping the first block too. A miss delegates to the original greedy step. This specialization uses no stored answers. The operator test could also be written by hand.

| Training group | Left operand | Right operand | Bitwise XOR | Native addition |
|---|---:|---:|---:|---:|
| Nine additions | 0 | 3 | 7 | 9 |
| Nine subtractions | 1 | 4 | 4 | 2 |

A single matching answer would admit accidental matches. Two subtractions agreed with addition. The group rule excluded both. The operation library, grouping and domain were supplied by the experiment. Fitting extracted a threshold and selected an operation. It did not establish how Qwen represents arithmetic, train its weights or discover an unrestricted language rule.

## Observations

The [recorded run](examples/gate/evolve/gate.result.json) used frozen Qwen3.5-0.8B on CPU with eager BF16 and 12 threads. The gate exited on all 25 additions, including 16 held out. All 25 subtractions took the full route. Three controls also used all 24 layers, covering an out-of-range operand, an unsupported operator and unrelated text. All 53 greedy choices matched. Direct specialization was checked against the validated routing decisions and arithmetic for all 50 expressions.

| Route | Decoder blocks on a hit | Median time per accepted step |
|---|---:|---:|
| Original | 24 | 1,489.64 ms |
| First-block gate | 1 | 75.38 ms |
| Direct operator check | 0 | 4.09 µs |

The original and gate ran on the same ten distinct held-out additions, alternating which ran first. The gate took about 1/19.8 of the original time. The direct route was timed separately on the same inputs after validation. Its timing covers the check, native call and token conversion. At microsecond scale, Python overhead and timer noise matter. The direct route does no neural inference on hits.

The [usage plan](examples/gate/evolve/gate.usage.json) includes a 0.188 s build per session, 26.456 s for discovery and fitting, 92.556 s for validation and 0.234 ms for specialization. Using the measured medians and a single session, the direct route first saves time at **81 accepted steps**. For 1,000 accepted steps, the projection is 1,489.64 s original, 194.58 s gated and 119.21 s direct, including setup. These are projections over repeated uses of the same small domain. They exclude loading, warm-up, tokenization, reporting and exploratory work. Mixed workloads need separate timings for misses.

## Reproduce and inspect

Use the [local Playground prerequisites](README.md#reproduce-the-observation) with the pinned checkpoint. From the repository root, run

```sh
py=../ai-pilot/.venv/bin/python
dir=experiments/retrofit
"$py" -B "$dir/test_learn.py"
"$py" -B "$dir/consolidate.py" ../ai-pilot "$dir/build/gate"
(cd compiler && go test -run TestPublishedDecisions ./maps)
```

The Python tests exercise a synthetic model and the real native kernel. The second command uses Qwen and requires a fresh directory. The Go test replays the [AIM region](examples/gate/greedy.region.json), [measurements](examples/gate/evolve/gate.selection.json) and usage decision without Qwen. It checks the kernel identity, the break-even boundary and rejection of a fast route with a mismatched token.

The [gate](learn.py) is scoped to an exclusive frozen session. Forward hooks are removed even on an early exit. The [specialization](consolidate.py) is a research adapter. The published decision records evidence and leaves the original model intact. No activations, weights or prompt history are stored. Peak memory, energy, AI editing cost, hardware execution, broader domains and effects on other model capabilities remain open.
