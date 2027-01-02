# Squared difference

A map computes one squared difference per pair of observations. The [unsigned](axi/u32.axi) and [floating-point](axi/f32.axi) maps import [metrics.axi](axi/metrics.axi). Each metric calls its matching unary function from [squares.axi](axi/squares.axi). The compiler expands both calls into one pass over the inputs. The intermediate difference stays in a register.

The unsigned program wraps after subtraction and multiplication. For example, the difference between 0 and 1 wraps to 4,294,967,295 and its square wraps to 1. The floating-point program rounds each operation separately to binary32 under the caller's floating-point environment.

Run the language checks from the repository root on x86-64 Linux with Go, GNU binutils and a C23 compiler.

```sh
cd compiler
go test -count=1 -run 'Test(Functions|InvalidFunctions|SquaredDifferenceC|RegisterReuse|ModuleChanges|ImportBoundaries|DiamondImports)$' ./maps
go run ./cmd/axic -emit deps ../benchmarks/squared_difference/axi/u32.axi
go run ./cmd/axic -emit axi ../benchmarks/squared_difference/axi/u32.axi
go run ./cmd/axic -emit aim ../benchmarks/squared_difference/axi/u32.axi
go run ./cmd/axic -emit impact -port 2 ../benchmarks/squared_difference/axi/u32.axi
```

The [C reference](c/check.c) compares lengths 0 through 257, including scalar remainders and unaligned vector starts. It checks full unsigned results, floating-point bits, surrounding sentinels and mismatched length rejection. The [driver](../../compiler/maps/functions_test.go) runs the scalar and SSE2 implementations. A separate chain of 66 operations keeps the initial value live until the last operation to test register reuse.

The [module tests](../../compiler/maps/modules_test.go) also change an internal helper, recompile the affected program and compare both versions with their respective C expressions. An incompatible signature or removed export must reject the affected caller while the other program still builds unchanged. See [the change query](../../compiler/README.md#modules-and-change-impact).

This is a correctness comparison. It establishes no speed ranking or guarantee for all floating-point inputs.
