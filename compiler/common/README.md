# Axi common runtime

The compiler embeds the [Linux x86-64 routines](linux_amd64). Standalone builds use only the groups reached by generated host calls. The internal encoder resolves the private symbols and writes a static ELF image. Neither the compiler invocation nor the generated program needs a C library, assembler, external linker or Go installation.

- Entry uses the Linux process stack, calls `fn main() -> i32` and passes its result to `exit_group`.
- Byte streams use `read` and `write`. Short counts survive and kernel errors become −1. File descriptors are borrowed.
- [Owned files](../PROGRAMS.md#owned-files) use direct Linux system calls in both build modes. An owner starts closed, preserves negative error codes and releases its descriptor on ordinary scope exit.
- Each owned buffer uses a private anonymous mapping with a 16-byte header. Small growth can reuse page capacity. Larger growth uses `mremap` and keeps the original allocation on failure. Cleanup uses `munmap`. The Axi growth operation initializes newly visible bytes.
- Bounded byte search uses a local scan, including a zero-length check.

The [native encoder](../native) accepts the instruction forms emitted by the structured program backend. Unsupported instructions and unresolved symbols stop the build. The current ELF target is a fixed-address executable with read/execute text, a non-executable stack and non-allocated AIM. This target has no dynamic loader or external symbol resolution. Select AVX2 only for a compatible processor.
