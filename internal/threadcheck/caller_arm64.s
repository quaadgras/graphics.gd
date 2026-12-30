//go:build go1.26 && !cpp

#include "textflag.h"

// func MainCaller() uintptr
TEXT ·MainCaller(SB),NOSPLIT,$0-8
	MOVD g, R0
	MOVD 48(R0), R0
	MOVD ·mainM(SB), R1
	CMP  R0, R1
	BNE  elsewhere
	MOVD 0(R29), R0
	MOVD 8(R0), R0
	MOVD R0, ret+0(FP)
	RET
elsewhere:
	MOVD ZR, ret+0(FP)
	RET
