# Which parts of Qwen can Axi skip?

**For an exact repeat, Axi skipped all 24 decoder layers.** It kept the final hidden row and ran Qwen's own output projection again. For a different question with the same opening, the narrower MLP experiment saved work but had mixed timing results. A third route changed output scores and was rejected.

These experiments ask for the last token's score vector from a single unpadded text input. A complete chat response, an updated generation cache, hidden states for other positions or a different checkpoint would require a different contract.

## Three routes through the same model

| Route | Required match | Computation still performed | Decision |
|---|---|---|---|
| MLP reuse | Common token prefix and identical BF16 input rows to each MLP | All attention, every unmatched row and the output projection | Exact on the sample. Evaluate costs per workload. |
| Split prefill | Common token prefix and saved attention, convolution and recurrent state | The suffix passes through all 24 layers | Rejected. Splitting after 39 tokens changed 209,867 of 248,320 logits on the first input. |
| Final hidden row | Entire token sequence in the same frozen session | Native equality check and output projection | All ten repeats matched. Changing one token restored all 24 decoder layers. |

The [Axi guard](guard.axi) compares the actual bits. Token identity alone cannot justify reusing an internal MLP update in a different context. The guard checks the activation there. The final-row experiment instead fixes the entire input, checkpoint and execution context. Its short-lived entry holds 360 bytes of token IDs and 2,048 bytes of BF16 hidden state. It stores no answer text or output scores. A stored result demonstrates memoization. Generalizing a learned rule to unseen inputs remains open.

## One request, ten repeats

[Recorded measurements](examples/readout/evolve/readout.result.json) use a 45-token input, Qwen3.5-0.8B revision `2fc06364715b967f1860aea9cf38778875588b17`, Torch 2.8.0 CPU, Transformers 5.19.0, eager BF16, 12 available logical CPUs on an i5-1335U. Timings use a monotonic wall clock. The model was loaded and warmed. Times exclude tokenization, loading, building tools, diagnostic comparisons and offline candidate evaluation.

| Quantity | Observed |
|---|---:|
| Original forward, one observation | 3.41635 s |
| Separate forward to populate the entry, once per session | 1.47486 s |
| Exact hit, median of ten [min, max] | 23.58 ms [22.53, 26.18] |
| Bitwise differences over ten hits | 0 of 2,483,200 |
| Decoder calls on each hit / one changed input | 0 / 24 |

The original forward and entry construction do similar work. Their differing times illustrate how uncertain a single baseline observation can be. The hit time includes the guard and final vocabulary projection. Every hit was checked against the original. The changed-input check counts calls to the original layers.

**A projection for 1,000 identical hits in one session** gives 3,416.35 seconds at the observed baseline and 25.05 seconds with the stored row, including entry creation. This extrapolates one baseline observation and the median of ten hits. It assumes a previously selected implementation, no eviction and no misses. It excludes the separate cost of discovering that implementation. The [usage plan](examples/readout/evolve/readout.usage.json) records these assumptions. Measure the actual hit rate before using this projection for any other workload.

## Common prefix with different suffixes

The first stage found a shared 39-token sequence using three discovery prompts. The compiler chose between original and guarded execution using three separate calibration prompts. Six other prompts supplied the test inputs. Four shared the prefix. One changed a word in it and one was unrelated. Each prompt ran twice, first as supplied and then with the original model's top token appended. Both paths recomputed the full input each time without a generation cache.

The recorded graph has 195 operations. Hooks counted input rows reaching each gate projection. In each series Axi skipped 7,488 of 11,424 MLP rows across twelve forward passes. Every next-token score matched. The bank occupied 3,833,856 bytes of tensor payload. Timing includes installing and removing the routing hooks, checking inputs, recomputing the suffix and assembling results.

| Timed passes in one series | Original | Guarded | Difference |
|---|---:|---:|---:|
| [Two threads](examples/prefill/evolve/prefill.result.json), 12 passes | 18.301 s | 14.071 s | 4.230 s saved |
| [Twelve threads](examples/prefill/parallel/evolve/prefill.result.json), 12 passes | 48.441 s | 47.647 s | 0.794 s saved |

The two-thread series spent 6.716 s on the timed calibration passes and 1.425 s preparing the bank. Calibration belongs to discovery. Rebuilding the bank and looking up the decision belong to session startup. A replay in the same session pays neither again. These figures exclude warm-up and other research overhead.

The twelve-thread paired series used passive OpenMP waiting. A [separate single-input check](examples/prefill/parallel/one-input.json) with the default waiting policy measured 3.405 s for one original and 4.677 s for the median of ten guarded passes. Its range was 1.997–5.934 s. The median gives no reason to adopt MLP reuse for this input. The thread count, scheduling, waiting policy and other work on the shared machine can affect the measurements. The original snapshots do not encode the OpenMP waiting policy. The series cannot isolate the effect of thread count.

## Reproduce

From the repository root, use the [local Playground prerequisites](README.md#reproduce-the-observation). Use a new destination for each command. The first command exercises small CPU fixtures without loading a checkpoint.

```sh
py=../ai-pilot/.venv/bin/python
dir=experiments/retrofit
"$py" -B "$dir/test_reuse.py"
"$py" -B "$dir/evaluate.py" ../ai-pilot "$dir/build/readout" --readout --samples 10
"$py" -B "$dir/evaluate.py" ../ai-pilot "$dir/build/calibrated"
"$py" -B "$dir/evaluate.py" ../ai-pilot "$dir/build/repeated" --replay "$dir/build/calibrated" --case 0 --samples 10
```

The default worker count follows CPU affinity. Set `--threads` explicitly when needed. Use the same settings for calibration and replay. Replay checks the graph, target, recorded scope, native guard, implementation and prior result before use. The single-case mode measures one fresh control and repeats only the chosen route. Without `--case`, replay runs the six-prompt series and checks a digest of all logits. The original two-thread record predates that digest and remains available for offline inspection.

For [offline decision replay](../../compiler/README.md#inspect-a-decision-without-the-model), only the repository and Go are required.
