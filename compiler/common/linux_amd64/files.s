# rdi points to the owner's descriptor slot. A negative slot is closed.
# rsi and rdx supply a byte slice. Return the kernel's negative error code.
.Lcore_openRead:
  movl $524288, %r8d
  jmp .Lcore_open_path
.Lcore_createFile:
  # O_CLOEXEC | O_WRONLY | O_CREAT | O_EXCL
  movl $524481, %r8d
.Lcore_open_path:
  movq $-16, %rax
  cmpq $0, (%rdi)
  jns .Lcore_file_done
  movq $-36, %rax
  cmpq $4095, %rdx
  ja .Lcore_file_done
  movq %rdi, %r9
  subq $4096, %rsp
  movq %rsp, %rdi
  movq %rdx, %rcx
  rep movsb
  xorl %eax, %eax
  movb %al, (%rdi)
  # Check the private copy, excluding the terminator just written.
  movq %rsp, %rdi
  leaq 1(%rdx), %rcx
  repne scasb
  movq $-22, %rax
  testq %rcx, %rcx
  jnz .Lcore_path_done
  movq $-100, %rdi
  movq %rsp, %rsi
  movq %r8, %rdx
  movl $384, %r10d
  movl $257, %eax
  syscall
  testq %rax, %rax
  js .Lcore_path_done
  movq %rax, (%r9)
  xorl %eax, %eax
.Lcore_path_done:
  addq $4096, %rsp
.Lcore_file_done:
  ret

.Lcore_closeFile:
  movq (%rdi), %rax
  movq $-1, (%rdi)
  movq %rax, %rdi
  movl $3, %eax
  jmp .Lcore_file_io
.Lcore_readBytes:
  xorl %eax, %eax
  jmp .Lcore_file_fd
.Lcore_writeBytes:
  movl $1, %eax
.Lcore_file_fd:
  movq (%rdi), %rdi
.Lcore_file_io:
  testq %rdi, %rdi
  js .Lcore_file_closed
  syscall
  ret
.Lcore_file_closed:
  movq $-9, %rax
  ret
