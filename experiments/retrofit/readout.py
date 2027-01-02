"""Measure reuse of the input to the final Qwen projection in a frozen session."""

import copy
import statistics
import time


def same_ids(torch, difference, ids, key):
    # Compare both 32-bit words of every CPU int64 token. No hash-only hit.
    if (ids.shape != key.shape or ids.device.type != "cpu" or
            ids.dtype != torch.long or not ids.is_contiguous()):
        return False
    n = 2 * ids.numel()
    mask = torch.empty(n, dtype=torch.int32)
    return (difference(ids.data_ptr(), n, key.data_ptr(), n, mask.data_ptr(), n) == 0
            and not torch.count_nonzero(mask).item())


def measure(torch, pilot, difference, ids, prefix, forward, samples):
    # A single immutable entry. Only the final normalized hidden row is kept.
    # The caller requests last logits only, without KV state or hidden states.
    key = ids.clone()
    captured = []
    calls = [0] * len(pilot.layers)

    def capture(module, args):
        captured.append(args[0].detach().clone())

    def count(i):
        def hook(module, args):
            calls[i] += 1
        return hook

    head = pilot.model.lm_head
    counters = [layer.register_forward_pre_hook(count(i)) for i, layer in enumerate(pilot.layers)]
    try:
        forward(prefix)  # warm the same model before the baseline
        calls[:] = [0] * len(calls)
        start = time.perf_counter_ns()
        original = forward(ids)
        baseline = time.perf_counter_ns() - start
        if not torch.isfinite(original).all() or any(c != 1 for c in calls):
            raise RuntimeError("invalid original route")
        start = time.perf_counter_ns()
        handle = head.register_forward_pre_hook(capture)
        try:
            forward(key)
        finally:
            handle.remove()
        setup = time.perf_counter_ns() - start
        if len(captured) != 1 or captured[0].shape != (1, 1, 1024):
            raise RuntimeError("unexpected projection boundary")
        hidden = captured.pop()

        def dispatch(current):
            if same_ids(torch, difference, current, key):
                return head(hidden)
            return forward(current)

        calls[:] = [0] * len(calls)
        durations = []
        for _ in range(samples):
            start = time.perf_counter_ns()
            logits = dispatch(ids)
            durations.append(time.perf_counter_ns() - start)
            if not torch.equal(original.view(torch.int16), logits.view(torch.int16)) or any(calls):
                raise RuntimeError("incorrect readout or unexpected decoder work")
        changed = ids.clone()
        changed[0, -1] ^= 1
        dispatch(changed)
        if any(c != 1 for c in calls):
            raise RuntimeError("a changed token did not restore every decoder layer")
    finally:
        for handle in counters:
            handle.remove()

    # Separately test a tempting alternative for different suffixes. Splitting
    # a BF16 prefill can change rounding. Reject even a single differing logit.
    state = pilot.model(input_ids=prefix, attention_mask=torch.ones_like(prefix),
                        use_cache=True, logits_to_keep=1).past_key_values
    start = time.perf_counter_ns()
    split = pilot.model(input_ids=ids[:, prefix.size(1):], attention_mask=torch.ones_like(ids),
                        past_key_values=copy.deepcopy(state), use_cache=True, logits_to_keep=1).logits
    split_ns = time.perf_counter_ns() - start
    return {
        "original_ns": baseline, "setup_ns": setup, "sample_ns": durations,
        "median_ns": statistics.median(durations), "decoder_calls_per_hit": 0,
        "decoder_calls_on_miss": sum(calls), "hidden_bytes": hidden.numel()*hidden.element_size(),
        "key_bytes": key.numel()*key.element_size(), "tokens": ids.size(1),
        "logits_checked_per_hit": original.numel(), "mismatches": 0,
        "split_prefix": {"prefix_tokens": prefix.size(1), "elapsed_ns": split_ns,
                         "mismatches": int((original.view(torch.int16) != split.view(torch.int16)).sum())},
    }
