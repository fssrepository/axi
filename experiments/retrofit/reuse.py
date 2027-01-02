"""Exact activation reuse in a single frozen, single-request Qwen session."""

from contextlib import contextmanager, ExitStack
from dataclasses import dataclass
from unittest.mock import patch


@dataclass
class Entry:
    source: object
    update: object


def supported(torch, x):
    return (x.device.type == "cpu" and x.dtype == torch.bfloat16 and
            x.ndim == 3 and x.size(0) == 1 and x.size(1) > 0 and
            x.size(2) == 1024 and x.is_contiguous())


def matches(torch, difference, current, stored):
    # Compare every bit, including both halves of each packed word.
    if (current.shape != stored.shape or not supported(torch, current)
            or not supported(torch, stored)):
        return False
    n = current.numel() // 2
    mask = torch.empty(n, dtype=torch.int32)
    status = difference(current.data_ptr(), n, stored.data_ptr(), n, mask.data_ptr(), n)
    return status == 0 and torch.count_nonzero(mask).item() == 0


def route(torch, difference, original, entry, x):
    if not supported(torch, x):
        return original(x)
    n = entry.source.size(1)
    if not matches(torch, difference, x[:, :n], entry.source):
        return original(x)
    if n == x.size(1):
        return entry.update.clone()
    return torch.cat((entry.update, original(x[:, n:])), dim=1)


def capture(torch, layers, forward):
    bank = {}

    def record(index):
        def hook(module, args, y):
            x = args[0]
            if (not supported(torch, x) or not supported(torch, y) or y.shape != x.shape
                    or not torch.isfinite(x).all() or not torch.isfinite(y).all()):
                raise ValueError("unsupported activation")
            bank[index] = Entry(x.clone(), y.clone())
        return hook

    with ExitStack() as stack:
        for i, layer in enumerate(layers):
            stack.callback(layer.mlp.register_forward_hook(record(i)).remove)
        forward()
    if len(bank) != len(layers):
        raise RuntimeError("incomplete MLP coverage")
    return bank


@contextmanager
def install(torch, layers, bank, difference):
    # The model belongs exclusively to this experiment. Keep __call__ and
    # its hooks intact and restore every forward even on an exception.
    if not torch.is_inference_mode_enabled() or any(layer.training for layer in layers):
        raise RuntimeError("requires frozen evaluation in inference mode")
    with ExitStack() as stack:
        for i, layer in enumerate(layers):
            def routed(x, original=layer.mlp.forward, entry=bank[i]):
                return route(torch, difference, original, entry, x)
            stack.enter_context(patch.object(layer.mlp, "forward", routed))
        yield
