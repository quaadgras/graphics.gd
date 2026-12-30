//go:build go1.26 && !cpp

#include "textflag.h"

// func MainCaller() uintptr
TEXT ·MainCaller(SB),NOSPLIT,$0-8
	MOVQ 48(R14), AX
	CMPQ AX, ·mainM(SB)
	JNE  elsewhere
	MOVQ 0(BP), BX
	MOVQ 8(BX), AX
	MOVQ AX, ret+0(FP)
	RET
elsewhere:
	MOVQ $0, ret+0(FP)
	RET
