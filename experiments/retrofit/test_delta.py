"""Small input-independent checks of the delta rewrite, without a checkpoint."""

from pathlib import Path
import tempfile
import unittest
from unittest.mock import Mock

import torch

from delta import dispatch, eligible, signature, trace
from native import compiler


def inputs(length, seed):
    rng = torch.Generator().manual_seed(seed)
    shape = (1, length, 16, 128)
    qkv = [torch.randn(shape, dtype=torch.bfloat16, generator=rng) for _ in range(3)]
    g = -torch.rand(shape[:3], generator=rng)
    beta = torch.rand(shape[:3], dtype=torch.bfloat16, generator=rng)
    return (*qkv, g, beta)


class DeltaTest(unittest.TestCase):
    @torch.inference_mode()
    def test_domain_and_fallback(self):
        args = inputs(4, 0)
        layout = signature(args)
        normal = {"use_qk_l2norm_in_kernel": True}
        self.assertTrue(eligible(torch, args, **normal))
        self.assertFalse(eligible(torch, inputs(65, 1), **normal))
        sentinel = (object(), object())
        original = Mock(return_value=sentinel)
        candidate = Mock(side_effect=AssertionError("unexpected rewrite"))
        for change in ({"initial_state": object()}, {"output_final_state": True},
                       {"use_cache": True}, {"chunk_size": 32}, {"cu_seqlens": object()},
                       {"use_qk_l2norm_in_kernel": False}, {"unknown": 1}):
            self.assertEqual(dispatch(torch, original, candidate, layout, args, normal | change),
                             (sentinel, False))
        changed = inputs(5, 2)
        self.assertEqual(dispatch(torch, original, candidate, layout, changed, normal),
                         (sentinel, False))
        for index, value in ((0, float("inf")), (2, float("nan")), (3, .1), (4, 2)):
            invalid = inputs(4, 3)
            invalid[index].fill_(value)
            self.assertFalse(eligible(torch, invalid, **normal))
        candidate.assert_not_called()

    @torch.inference_mode()
    def test_unseen_values(self):
        import transformers
        from transformers.models.qwen3_5.modeling_qwen3_5 import torch_chunk_gated_delta_rule as original

        first = inputs(4, 12)
        kwargs = {"use_qk_l2norm_in_kernel": True}
        with tempfile.TemporaryDirectory() as work:
            folder = Path(work)
            module, plan, removed = trace(torch, original, first, compiler(folder),
                                           folder, transformers.__version__)
        self.assertEqual(len(plan["zero_ports"]), 2)
        self.assertEqual(removed, {"aten.bmm.default": 2,
                                   "aten.linalg_solve_triangular.default": 1})
        for seed in (23, 45, 67):
            args = inputs(4, seed)
            expected, _ = original(*args, **kwargs)
            (actual, state), applied = dispatch(torch, original, module, signature(first), args, kwargs)
            self.assertTrue(applied)
            self.assertIsNone(state)
            self.assertTrue(torch.equal(actual.view(torch.int16), expected.view(torch.int16)))


if __name__ == "__main__":
    unittest.main()
