//go:build go1.26

#include "textflag.h"

// func currentm() uintptr
//
// Returns the m (OS thread) pointer by dereferencing g.m at offset 24.
// The current g is in the thread's own storage on 386.
TEXT ·currentm(SB),NOSPLIT,$0-4
	MOVL TLS, CX
	MOVL 0(CX)(TLS*1), AX
	MOVL 24(AX), AX
	MOVL AX, ret+0(FP)
	RET
