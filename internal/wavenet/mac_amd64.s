//go:build !purego

#include "textflag.h"
#include "go_asm.h"

#define STRIDE (const_chunk * 4)

// Add four dot products across eight independent frames at a time.
// Keep the column order and round each multiply before adding (no FMA).
// All rows are private [chunk]float32, even for partial final vectors.
TEXT ·mac4AVX2(SB), NOSPLIT, $0-64
	MOVQ dst+0(FP), DI
	MOVQ inputs_base+8(FP), SI
	MOVQ inputs_len+16(FP), CX
	MOVQ weights_base+32(FP), DX
	MOVQ frames+56(FP), R8
	XORQ AX, AX
frames:
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y2, Y2, Y2
	VXORPS Y3, Y3, Y3
	MOVQ DX, R9
	XORQ BX, BX
columns:
	MOVQ (SI)(BX*8), R10
	VMOVUPS (R10)(AX*4), Y4
	VBROADCASTSS 0(R9), Y5
	VBROADCASTSS 4(R9), Y6
	VBROADCASTSS 8(R9), Y7
	VBROADCASTSS 12(R9), Y8
	VMULPS Y4, Y5, Y5
	VMULPS Y4, Y6, Y6
	VMULPS Y4, Y7, Y7
	VMULPS Y4, Y8, Y8
	VADDPS Y5, Y0, Y0
	VADDPS Y6, Y1, Y1
	VADDPS Y7, Y2, Y2
	VADDPS Y8, Y3, Y3
	ADDQ $16, R9
	INCQ BX
	CMPQ BX, CX
	JL columns

	VADDPS (DI), Y0, Y0
	VADDPS STRIDE(DI), Y1, Y1
	VADDPS (2*STRIDE)(DI), Y2, Y2
	VADDPS (3*STRIDE)(DI), Y3, Y3
	VMOVUPS Y0, (DI)
	VMOVUPS Y1, STRIDE(DI)
	VMOVUPS Y2, (2*STRIDE)(DI)
	VMOVUPS Y3, (3*STRIDE)(DI)
	ADDQ $32, DI
	ADDQ $8, AX
	CMPQ AX, R8
	JL frames
	VZEROUPPER
	RET
