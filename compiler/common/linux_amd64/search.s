.Lcore_memchr:
  testq %rdx, %rdx
  jz .Lcore_absent
  movq %rdx, %rcx
  movl %esi, %eax
  repne scasb
  jne .Lcore_absent
  leaq -1(%rdi), %rax
  ret
.Lcore_absent:
  xorl %eax, %eax
  ret
