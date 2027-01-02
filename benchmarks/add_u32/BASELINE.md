# First C baseline for add_u32

This run compares two GCC builds of the same checked operation. It establishes a baseline for later language implementations. It provides no measurement of Axi code generation or inference savings.

## Conditions

- Source revision `eadffa05d78a9272799f69f5861d9690806735ef`
- Intel Core i5-1335U, x86-64 Linux 6.8.0, GCC 11.4.0
- One thread, normal OS scheduling, powersave frequency governor, shared host, no CPU pinning
- C17 with `-O3 -fno-lto` for both variants and `-fno-tree-vectorize` for scalar C
- Repeated calls on the same buffers, one warm-up batch and 12 timed batches per variant per size, alternating order
- [Commands, input generation and measurement scope](README.md#timing)

## Results

Times are nanoseconds per element. Brackets give the observed minimum and maximum across batches. The last column divides the scalar median by the optimized median.

| Elements | Calls per batch | Scalar median [min, max] | Optimized median [min, max] | Throughput ratio |
|---:|---:|---:|---:|---:|
| 8 | 1,048,576 | 0.48549 [0.46807, 0.50991] | 0.44454 [0.43691, 0.47376] | 1.09× |
| 9 | 932,067 | 0.51277 [0.49368, 0.53470] | 0.41699 [0.40830, 0.42458] | 1.23× |
| 1,024 | 8,192 | 0.20963 [0.20544, 0.21708] | 0.06705 [0.06595, 0.06840] | 3.13× |
| 65,536 | 128 | 0.25517 [0.24803, 0.26095] | 0.08535 [0.07927, 0.09798] | 2.99× |
| 1,048,576 | 8 | 0.39484 [0.36768, 0.51010] | 0.30740 [0.28379, 0.39005] | 1.28× |

Both builds passed the shared checks. Disassembly showed packed integer addition (`paddd`) in the optimized object and no such instruction in the scalar object.

The largest median ratio occurred at 1,024 elements. At 1,048,576 elements the observed ranges overlapped. Recheck that case on the target machine before selecting an implementation. The experiment does not isolate cache effects, scheduling or memory bandwidth. It has no held-out optimization result.
