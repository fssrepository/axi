.text
.globl _start
_start:
  xorl %ebp, %ebp
  andq $-16, %rsp
  call main
  movl %eax, %edi
  movl $231, %eax
  syscall
  ud2
