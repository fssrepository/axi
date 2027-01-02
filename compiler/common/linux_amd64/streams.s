.Lcore_read:
  xorl %eax, %eax
  jmp .Lcore_transfer
.Lcore_write:
  movl $1, %eax
.Lcore_transfer:
  syscall
  testq %rax, %rax
  jns .Lcore_transferred
  movq $-1, %rax
.Lcore_transferred:
  ret
