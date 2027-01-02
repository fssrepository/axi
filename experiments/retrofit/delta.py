"""Extract and test an input-independent rewrite in Qwen's gated delta rule."""

import argparse
from collections import Counter
import json
from pathlib import Path
import subprocess
import sys
import tempfile
from unittest.mock import patch

from evaluate import REVISION, fingerprint, save
from native import compiler, thread_options


def signature(tensors):
    return [(str(t.dtype), list(t.shape), list(t.stride()), str(t.device)) for t in tensors]


def eligible(torch, tensors, initial_state=None, output_final_state=False, chunk_size=64,
             use_qk_l2norm_in_kernel=False, cu_seqlens=None, use_cache=False, **other):
    if (initial_state is not None or output_final_state or chunk_size != 64
            or cu_seqlens is not None or use_cache or not use_qk_l2norm_in_kernel
            or other or not torch.is_inference_mode_enabled()):
        return False
    q, k, v, g, beta = tensors
    if (q.ndim != 4 or q.shape[0] < 1 or not 1 <= q.size(1) <= chunk_size
            or q.shape[2:] != (16, 128) or k.shape != q.shape or v.shape != q.shape
            or g.shape != q.shape[:3] or beta.shape != g.shape):
        return False
    if any(t.device.type != "cpu" or t.dtype != torch.bfloat16 for t in (q, k, v, beta)):
        return False
    if g.device.type != "cpu" or g.dtype != torch.float32:
        return False
    # Keep the observed domain narrow. Output agreement is still tested
    # independently because zero times a non-finite value can be NaN.
    return (all(bool((t.abs() <= 1e4).all()) for t in (q, k, v))
            and bool(((g >= -1e4) & (g <= 0)).all())
            and bool(((beta >= 0) & (beta <= 1)).all()))


def dispatch(torch, original, module, layout, args, kwargs):
    """Use only the current inputs, the checked layout and the rewritten graph."""
    if signature(args) != layout or not eligible(torch, args, **kwargs):
        return original(*args, **kwargs), False
    return (module(*args), None), True


def trace(torch, original, tensors, axic, directory, version):
    from torch.fx.experimental.proxy_tensor import make_fx

    def region(q, k, v, g, beta):
        return original(q, k, v, g, beta, use_qk_l2norm_in_kernel=True)[0]

    module = make_fx(torch.func.functionalize(region), tracing_mode="fake")(*tensors)
    graph = module.graph
    graph.eliminate_dead_code()
    nodes = [n for n in graph.nodes if n.op != "output"]
    ports = {n: i + 2 for i, n in enumerate(nodes)}
    if list(graph.nodes)[-1].args != (nodes[-1],):
        raise RuntimeError("expected one terminal output")
    ops = []
    for i, node in enumerate(nodes):
        if node.op == "placeholder":
            op = ("query", "key", "value", "decay", "beta")[i]
            inputs = [0 if i < 3 else 1]
        elif node.op == "call_function":
            op = str(node.target)
            inputs = [ports[arg] for arg in node.all_input_nodes]
            if not inputs:
                if op not in ("aten.zeros.default", "aten.ones.default"):
                    raise RuntimeError(f"unrecognized constant {op}")
                inputs = [0]  # shape of the QKV input pack
        else:
            raise RuntimeError("unsupported operation in functional trace")
        ops.append({"op": op, "inputs": inputs,
                    "dtype": str(node.meta["val"].dtype).removeprefix("torch.")})
    layout = signature(tensors)
    original_id = fingerprint(REVISION, layout, str(graph))
    spec = {
        "symbol": "delta_output", "target": f"cpu/torch-{torch.__version__}/transformers-{version}",
        "graph": {"contract": "torch.delta.single_chunk.v1", "element": "mixed",
                  "length": str(tensors[0].size(1)), "nodes": ops},
        "boundary": {
            "reads": ["QKV and shape", "decay and beta"], "writes": ["attention output"],
            "assumes": ["functional trace", "finite FP32 products", "no other observable outputs"],
            "runtime": ["no previous state", "no final state requested", "one chunk", "normalized QK",
                        "bounded finite inputs", "layout " + fingerprint(layout)],
            "on_failure": "original delta rule",
        },
        "fallback": "original", "implementations": {"original": original_id},
    }
    path = save(directory, "delta.region.json", spec)
    plan = json.loads(subprocess.check_output([axic, "-emit", "rewrite", path]))
    if (plan["implementation"] != original_id or plan["rule"] != "finite-bmm-zero/v1"
            or len(plan["zero_ports"]) != 2):
        raise RuntimeError("unsupported delta graph")
    for port in plan["zero_ports"]:
        node = nodes[port - 2]
        val = node.meta["val"]
        if node.target != torch.ops.aten.bmm.default or val.dtype != torch.float32:
            raise RuntimeError("invalid zero replacement")
        node.target = torch.ops.aten.zeros.default
        node.args = (list(val.shape),)
        node.kwargs = {"dtype": val.dtype, "device": val.device}
    graph.eliminate_dead_code()
    live = set(graph.nodes)
    if sorted(ports[n] for n in nodes if n not in live) != plan["dead_ports"]:
        raise RuntimeError("live consumers differ from the Axi plan")
    graph.lint()
    module.recompile()
    before = Counter(n["op"] for n in ops)
    after = Counter(str(n.target) for n in graph.nodes)
    removed = {name: before[name]-after[name] for name in
               ("aten.bmm.default", "aten.linalg_solve_triangular.default")}
    return module, plan, removed


def experiment(torch, pilot, axic, destination, version):
    from transformers.models.qwen3_5 import modeling_qwen3_5 as qwen

    original = qwen.torch_chunk_gated_delta_rule
    calls = []
    fallback = 0

    def record(query, key, value, g, beta, **kwargs):
        args = (query, key, value, g, beta)
        y, state = original(*args, **kwargs)
        if not eligible(torch, args, **kwargs):
            raise RuntimeError(f"unsupported baseline {signature(args)} flags {list(kwargs)}")
        calls.append((args if not calls else None, y))
        return y, state

    def forward(ids):
        return pilot.model(input_ids=ids, attention_mask=torch.ones_like(ids),
                           use_cache=False, logits_to_keep=1).logits

    # A single batch of unrelated token sequences with no common first token.
    texts = ("Calculate 3 plus 8", "Water freezes at zero", "def example(items):")
    ids = torch.cat([pilot.encode(t)["input_ids"][:, :4] for t in texts])
    if ids.shape != (3, 4) or ids[:, 0].unique().numel() != 3:
        raise RuntimeError("expected distinct four-token inputs")
    with patch.object(qwen, "torch_chunk_gated_delta_rule", record):
        reference = forward(ids)
    if len(calls) != 18:
        raise RuntimeError("unexpected number of delta layers")
    sample = calls[0][0]
    layout = signature(sample)
    module, plan, removed = trace(torch, original, sample, axic, destination, version)
    rows = []

    def routed(query, key, value, g, beta, **kwargs):
        nonlocal fallback
        args = (query, key, value, g, beta)
        (result, state), applied = dispatch(torch, original, module, layout, args, kwargs)
        if not applied:
            fallback += 1
            return result, state
        expected = calls[len(rows)][1]
        if not torch.isfinite(result).all() or not torch.equal(result.view(torch.int16), expected.view(torch.int16)):
            raise RuntimeError("intermediate mismatch, reject rewrite")
        rows.append(result.numel())
        return result, state

    with patch.object(qwen, "torch_chunk_gated_delta_rule", routed):
        actual = forward(ids)
    if fallback or len(rows) != len(calls) or not torch.equal(reference.view(torch.int16), actual.view(torch.int16)):
        raise RuntimeError("incomplete coverage or last-logit mismatch")
    report = {"checkpoint": REVISION, "threads": torch.get_num_threads(),
              "plan": plan, "removed_per_call": removed, "distinct_sequences": len(texts),
              "layers": len(rows), "intermediate_elements": sum(rows), "logits": actual.numel(),
              "mismatches": 0, "route": "validation only", "speedup": None}
    save(destination, "report.json", report)
    print(json.dumps(report))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("pilot", type=Path)
    parser.add_argument("destination", type=Path)
    args = thread_options(parser)
    sys.path.insert(0, str(args.pilot.resolve()))
    from playground import Playground, MODEL_PATH
    import torch
    import transformers
    torch.set_num_threads(args.threads)
    if (MODEL_PATH / "REVISION").read_text().strip() != REVISION:
        raise ValueError("unexpected checkpoint")
    args.destination.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory() as work:
        axic = compiler(Path(work))
        pilot = Playground()
        pilot.load()
        try:
            pilot.model.requires_grad_(False)
            with torch.inference_mode():
                experiment(torch, pilot, axic, args.destination, transformers.__version__)
        finally:
            pilot.unload()


if __name__ == "__main__":
    main()
