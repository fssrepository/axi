"""Compare the MLP residual path in memory. Never replace a model output."""

import argparse
import json
from pathlib import Path
import sys
import tempfile
import time

from native import build, thread_options


def compare(torch, fn, a, b, expected):
    # The checkpoint uses bfloat16. Widen inputs exactly, add in binary32,
    # then round to the actual model output type before bitwise comparison.
    if not expected.numel() or any(t.device.type != "cpu" or t.dtype != torch.bfloat16 or
           t.shape != expected.shape or not torch.isfinite(t).all()
           for t in (a, b, expected)):
        return None
    start = time.perf_counter_ns()
    x, y = a.float().contiguous(), b.float().contiguous()
    out = torch.empty_like(x)
    n = x.numel()
    if fn(x.data_ptr(), n, y.data_ptr(), n, out.data_ptr(), n):
        raise RuntimeError("native operation rejected model inputs")
    actual = out.to(expected.dtype)
    elapsed = time.perf_counter_ns() - start
    mismatches = (actual.view(torch.int16) != expected.view(torch.int16)).sum().item()
    # Channels: observed agreement, adapter ns, net inference saving.
    # The original path runs every time, so no saving can be estimated.
    return {"shape": list(expected.shape), "elements": n, "mismatches": mismatches,
            "feedback": [1 - mismatches / n, elapsed, 0], "known": [1, 1, 0]}


def observe(torch, playground, fn, prompt):
    observations = {}
    hooks = []

    def attach(index, layer):
        state = {}

        def save_residual(module, args):
            state["left"] = args[0].detach().clone()

        def save_update(module, args, output):
            state["right"] = output.detach().clone()

        def inspect(module, args, output):
            original = output[0] if isinstance(output, tuple) else output
            observations[index] = compare(torch, fn, state.pop("left"),
                                          state.pop("right"), original)
            # Returning None preserves the original decoder output.

        hooks.append(layer.post_attention_layernorm.register_forward_pre_hook(save_residual))
        hooks.append(layer.mlp.register_forward_hook(save_update))
        hooks.append(layer.register_forward_hook(inspect))

    with torch.inference_mode():
        inputs = playground.encode(prompt)
        try:
            for index, layer in enumerate(playground.layers):
                attach(index, layer)
            playground.model(**inputs, use_cache=False, logits_to_keep=1)
        finally:
            for handle in hooks:
                handle.remove()
    if len(observations) != len(playground.layers):
        raise RuntimeError("incomplete layer coverage")
    return observations


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pilot", type=Path, help="Local ai-pilot checkout")
    parser.add_argument("--probe-layer", type=int, choices=range(24), metavar="0..23",
                        help="Also test next-token sensitivity in separate ablation passes")
    args = thread_options(parser)
    sys.path.insert(0, str(args.pilot.resolve()))
    from playground import MODEL_PATH, Playground
    import torch
    torch.set_num_threads(args.threads)

    with tempfile.TemporaryDirectory() as work:
        fn, aim = build(Path(work), "residual.axi", "residual", "f32", "add.float")
        playground = Playground()
        playground.load()
        try:
            prompts = ("A", "A short test of residual addition.", "2 + 3 =")
            runs = [observe(torch, playground, fn, prompt) for prompt in prompts]
            observations = [item for run in runs for item in run.values()]
            checked = [item for item in observations if item is not None]
            errors = sum(item["mismatches"] for item in checked)
            sensitivity = None
            if args.probe_layer is not None:
                # The existing helper computes the original and a zero-update
                # counterfactual. Neither pass changes the stored weights.
                sensitivity = {
                    "layer": args.probe_layer,
                    "intervention": "zero_mlp_output",
                    "next_token_total_variation": [
                        playground.ablate_mlp(prompt, layer_index=args.probe_layer)["total_variation"]
                        for prompt in prompts
                    ],
                }
            print(json.dumps({
                "threads": torch.get_num_threads(), "cpus": args.cpus,
                "separate_probe": sensitivity,
                "graph_id": aim["graph_id"], "implementation": aim["implementation"],
                "model": playground.model.config.model_type,
                "checkpoint_revision": (MODEL_PATH / "REVISION").read_text().strip(),
                "interface": "bf16-f32-bf16/v1", "feedback_revision": 1,
                "other_consumers_verified": False, "replacement_allowed": False,
                "mode": "shadow", "route": "original", "region": "decoder.mlp_residual",
                "channels": ["observed_agreement", "adapter_ns", "net_inference_saving"],
                "layers": len(playground.layers), "observations": len(checked),
                "elements": sum(item["elements"] for item in checked),
                "mismatches": errors, "skipped": len(observations) - len(checked),
                "runs": runs,
            }))
            if errors or len(checked) != len(observations):
                raise SystemExit("shadow comparison failed or unsupported input encountered")
        finally:
            playground.unload()


if __name__ == "__main__":
    main()
