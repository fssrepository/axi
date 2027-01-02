"""Build a native map and verify its embedded AIM before calling it."""

import ctypes
import json
import os
from pathlib import Path
import subprocess

HERE = Path(__file__).resolve().parent


def compiler(directory):
    axic = directory / "axic"
    subprocess.run(["go", "build", "-trimpath", "-o", axic, "./cmd/axic"],
                   cwd=HERE.parents[1] / "compiler", check=True)
    return axic


def build(directory, filename, symbol, element, operation):
    source = HERE / filename
    axic = compiler(directory)
    assembly = subprocess.check_output([axic, source])
    obj = directory / f"{symbol}.o"
    subprocess.run(["as", "--64", "-o", obj], input=assembly, check=True)
    lib = directory / f"{symbol}.so"
    subprocess.run(["ld", "-shared", obj, "-o", lib], check=True)
    aim = json.loads(subprocess.check_output([axic, "-emit", "aim", obj]))
    expected = {"contract": "map.read2.unique1.v1", "element": element, "length": "n",
                "nodes": [{"op": operation, "inputs": [0, 1]}]}
    if (aim["schema"] != "axi.aim/v1" or aim["symbol"] != symbol or
            aim["graph"] != expected or aim["equivalence"] != "unproven"):
        raise ValueError("unexpected Axi kernel descriptor")
    fn = getattr(ctypes.CDLL(str(lib)), symbol)
    fn.argtypes = [ctypes.c_void_p, ctypes.c_size_t] * 3
    fn.restype = ctypes.c_int
    return fn, aim


def thread_options(parser):
    allowed = sorted(os.sched_getaffinity(0))
    parser.add_argument("--threads", type=int, default=len(allowed),
                        help="PyTorch intra-op workers, defaults to available CPUs")
    args = parser.parse_args()
    if not 1 <= args.threads <= len(allowed):
        parser.error(f"--threads must be between 1 and {len(allowed)}")
    args.cpus = allowed
    return args
