"""Exercise the real native guard with tiny CPU fixtures. No checkpoint needed."""

from pathlib import Path
import tempfile
import unittest

import torch

from evaluate import common_prefix
from native import build
from readout import same_ids
from reuse import Entry, install, matches, route


class ReuseTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.work = tempfile.TemporaryDirectory()
        cls.addClassCleanup(cls.work.cleanup)
        cls.difference, _ = build(Path(cls.work.name), "guard.axi", "difference", "u32", "xor.bits")

    def setUp(self):
        self.x = torch.zeros(1, 2, 1024, dtype=torch.bfloat16)
        self.entry = Entry(self.x.clone(), self.x + 1)

    def test_exact_bits_and_failure(self):
        for index in (0, 1, 1023, 2047):
            x = self.x.clone()
            x.view(-1)[index] = -0.0
            self.assertFalse(matches(torch, self.difference, x, self.x))
        self.assertFalse(matches(torch, lambda *args: 1, self.x, self.x))
        self.assertFalse(matches(torch, self.difference, self.x.float(), self.x.float()))

    def test_full_request_guard(self):
        key = torch.tensor([[2, 8, 77]], dtype=torch.long)
        self.assertTrue(same_ids(torch, self.difference, key.clone(), key))
        for changed in (key[:, :2], key.int(), key + 1, key + (1 << 32)):
            self.assertFalse(same_ids(torch, self.difference, changed, key))
        self.assertFalse(same_ids(torch, lambda *args: 1, key, key))

    def test_skip_only_matching_rows(self):
        counts = []

        def original(x):
            counts.append(x.size(1))
            return x + 1

        extra = torch.cat((self.x, self.x), dim=1)
        changed = extra.clone()
        changed[0, 1, 512] = -2
        for x in (self.x, self.x[:, :1], extra, changed, extra.float(), extra.expand(2, -1, -1)):
            y = route(torch, self.difference, original, self.entry, x)
            self.assertTrue(torch.equal(y, x + 1))
            self.assertNotEqual(y.data_ptr(), self.entry.update.data_ptr())
        self.assertEqual(counts, [1, 2, 4, 4, 4])

    def test_restore_even_on_error(self):
        layer = torch.nn.Module()
        layer.mlp = torch.nn.Identity()
        with torch.inference_mode():
            with self.assertRaises(RuntimeError):
                with install(torch, [layer], {0: self.entry}, self.difference):
                    pass
            layer.eval()
            with self.assertRaisesRegex(ValueError, "interrupted"):
                with install(torch, [layer], {0: self.entry}, self.difference):
                    self.assertTrue(torch.equal(layer.mlp(self.x), self.entry.update))
                    raise ValueError("interrupted")
            self.assertTrue(torch.equal(layer.mlp(self.x), self.x))
            self.assertNotIn("forward", vars(layer.mlp))

    def test_prefix(self):
        self.assertEqual(common_prefix([[0, 2], [1, 2, 3], [1, 2, 4]]), [1, 2])
        with self.assertRaises(ValueError):
            common_prefix([[1, 2], [2, 3]])


if __name__ == "__main__":
    unittest.main()
