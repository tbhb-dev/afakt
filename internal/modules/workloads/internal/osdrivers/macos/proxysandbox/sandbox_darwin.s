// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// A jump to sandbox_init, whose address syscall.syscall calls. The same lines work on arm64 and amd64.

#include "textflag.h"

TEXT sandbox_init_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_sandbox_init(SB)

GLOBL	·sandboxInitAddress(SB), RODATA, $8
DATA	·sandboxInitAddress(SB)/8, $sandbox_init_trampoline<>(SB)
