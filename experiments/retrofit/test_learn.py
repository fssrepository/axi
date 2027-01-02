"""Check the gate and its fallback without loading Qwen."""

import unittest
from pathlib import Path
import tempfile
from types import SimpleNamespace
from unittest.mock import Mock

import torch

from consolidate import direct, specialize, step
from learn import DOMAIN, TRAIN, Gate, adder, discover, fit, greedy, native_sum, operands, run


TOKENS = {c: i + 15 for i, c in enumerate("0123456789+-=")}


def encode(text):
    return torch.tensor([[TOKENS[c] for c in text]])


class GateTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        with tempfile.TemporaryDirectory() as work:
            cls.fn, _ = adder(Path(work))

    def test_learn_and_reject(self):
        def row(op):
            return torch.tensor([1, -2 if op == "+" else 3], dtype=torch.bfloat16)
        examples = {(a, op, b): (row(op), TOKENS[str(a+b if op == "+" else 0)])
                    for a, op, b in TRAIN}
        gate, scores, winner = discover(torch, self.fn, examples, TOKENS)
        self.assertEqual((gate.channel, gate.direction, winner), (1, -1, "+"))
        self.assertEqual(scores["+"]["add.wrap"], 9)
        for a, op, b in DOMAIN:
            self.assertEqual(gate.accepts(row(op)), op == "+")
            self.assertEqual(native_sum(self.fn, a, b), a+b)
        examples[0, "+", 1] = (row("+"), TOKENS["7"])
        with self.assertRaises(ValueError):
            discover(torch, self.fn, examples, TOKENS)
        for labels in ([True, False], [True, True]):
            with self.assertRaises(ValueError):
                fit(torch, [row("+"), row("+")], labels)
        for value in (float("nan"), float("-inf"), float("inf")):
            self.assertFalse(gate.accepts(torch.tensor([0., value])))

    @torch.inference_mode()
    def test_guard(self):
        for text in ("1+1", "5+1=", "3+0=", "1+2+", "102=", "1+2=="):
            self.assertIsNone(operands(torch, encode(text), TOKENS))
            self.assertIsNone(direct(torch, encode(text), TOKENS, "+", self.fn))
        self.assertIsNone(operands(torch, encode("4+5=").int(), TOKENS))
        self.assertIsNone(operands(torch, encode("4+5=").expand(2, 4), TOKENS))
        for key in DOMAIN:
            data = encode("%d%s%d=" % key)
            self.assertEqual(operands(torch, data, TOKENS), (key[0], key[2]))
            expected = TOKENS[str(key[0]+key[2])] if key[1] == "+" else None
            self.assertEqual(direct(torch, data, TOKENS, "+", self.fn), expected)

    @torch.inference_mode()
    def test_early_exit_and_hook_cleanup(self):
        layer = torch.nn.Identity()
        tail = Mock(return_value=SimpleNamespace(logits=torch.ones(1, 1, 2)))

        def forward(input_ids, use_cache, logits_to_keep):
            hidden = torch.zeros(1, 4, 1024, dtype=torch.bfloat16)
            hidden[0, 1, 1] = 1 if int(input_ids[0, 1]) == TOKENS["+"] else -1
            return tail(layer(hidden))

        pilot = SimpleNamespace(layers=[layer], model=forward)
        rule = (Gate(1, 1, 0), self.fn)
        result = greedy(torch, pilot, encode("2+5="), TOKENS, rule)
        self.assertEqual(result, (TOKENS["7"], True))
        tail.assert_not_called()
        for text in ("2-5=", "5+1="):
            self.assertEqual(greedy(torch, pilot, encode(text), TOKENS, rule), (0, False))
        with self.assertRaises(RuntimeError):
            greedy(torch, pilot, encode("2+5="), TOKENS, (rule[0], Mock(return_value=1)))
        self.assertEqual(greedy(torch, pilot, encode("2+5="), TOKENS), (0, False))
        self.assertEqual(step(torch, pilot, encode("4+4="), TOKENS, "+", self.fn), (TOKENS["8"], True))
        self.assertEqual(step(torch, pilot, encode("4-4="), TOKENS, "+", self.fn), (0, False))
        self.assertEqual(tail.call_count, 4)

    @torch.inference_mode()
    def test_complete_experiment(self):
        layers = [torch.nn.Identity() for _ in range(24)]

        def text(value):
            if value in ("Warm up", "1*2=", "Water freezes at"):
                return {"input_ids": encode("0")}
            return {"input_ids": encode(value)}

        def forward(input_ids, use_cache, logits_to_keep):
            x = torch.zeros(1, input_ids.size(1), 1024, dtype=torch.bfloat16)
            digit = 0
            if input_ids.size(1) == 4 and int(input_ids[0, 1]) == TOKENS["+"]:
                x[0, 1, 0] = 1
                digit = int(input_ids[0, 0]+input_ids[0, 2])-2*TOKENS["0"]
            for layer in layers:
                x = layer(x)
            logits = torch.zeros(1, 1, 40)
            logits[0, 0, TOKENS[str(digit)]] = 1
            return SimpleNamespace(logits=logits)

        pilot = SimpleNamespace(encode=text, layers=layers, model=forward)
        with tempfile.TemporaryDirectory() as work:
            report, fn, aim = run(torch, pilot, Path(work))
            specialize(torch, pilot, report, fn, aim)
            self.assertEqual(report["held_out_exits"], 16)
            self.assertEqual(set(report["median_ns"]), {"original", "gate", "direct"})
            for field in ({"checked": 49}, {"native_graph": "stale"}, {"mismatches": 1}):
                with self.assertRaises(ValueError):
                    specialize(torch, pilot, report | field, fn, aim)



if __name__ == "__main__":
    unittest.main()
