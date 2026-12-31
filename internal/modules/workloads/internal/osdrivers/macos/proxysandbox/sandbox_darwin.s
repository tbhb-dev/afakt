// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

// A jump to sandbox_init, whose address syscall.syscall calls.

#include "textflag.h"

TEXT sandbox_init_trampoline<>(SB),NOSPLIT,$0-0
	JMP	libc_sandbox_init(SB)

// func sandboxInitAddress() uintptr
TEXT ·sandboxInitAddress(SB),NOSPLIT,$0-8
#ifdef GOARCH_arm64
	MOVD	$sandbox_init_trampoline<>(SB), R0
	MOVD	R0, ret+0(FP)
#else
	MOVQ	$sandbox_init_trampoline<>(SB), AX
	MOVQ	AX, ret+0(FP)
#endif
	RET
