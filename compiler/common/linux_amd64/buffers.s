.Lcore_realloc:
  # Growth only. Reserve a 16-byte aligned header for the mapping size.
  addq $4111, %rsi
  js .Lcore_failed
  andq $-4096, %rsi
  testq %rdi, %rdi
  jnz .Lcore_resize
  # mmap(NULL, size, PROT_READ|PROT_WRITE, MAP_PRIVATE|MAP_ANONYMOUS, -1, 0)
  movl $3, %edx
  movl $34, %r10d
  movq $-1, %r8
  xorl %r9d, %r9d
  movl $9, %eax
  syscall
  movq %rsi, %rdx
  jmp .Lcore_mapped
.Lcore_resize:
  movq %rdi, %rax
  cmpq %rsi, -16(%rdi)
  jae .Lcore_return
  # mremap(base, old_size, new_size, MREMAP_MAYMOVE)
  subq $16, %rdi
  movq %rsi, %rdx
  movq (%rdi), %rsi
  movl $1, %r10d
  movl $25, %eax
  syscall
.Lcore_mapped:
  testq %rax, %rax
  js .Lcore_failed
  movq %rdx, (%rax)
  addq $16, %rax
.Lcore_return:
  ret
.Lcore_failed:
  xorl %eax, %eax
  ret
.Lcore_free:
  testq %rdi, %rdi
  jz .Lcore_return
  subq $16, %rdi
  movq (%rdi), %rsi
  movl $11, %eax
  syscall
  ret
