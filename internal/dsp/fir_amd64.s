//go:build !purego

#include "textflag.h"

// Accumulate 16 adjacent outputs in tap order. The caller provides
// len(taps)+15 samples, newest first, and may resume a partial sum.
TEXT ·dot16AVX2(SB), NOSPLIT, $0-56
	MOVQ sum+0(FP), DI
	MOVQ taps_base+8(FP), SI
	MOVQ taps_len+16(FP), CX
	MOVQ history_base+32(FP), DX
	VMOVUPD (DI), Y0
	VMOVUPD 32(DI), Y1
	VMOVUPD 64(DI), Y2
	VMOVUPD 96(DI), Y3
	XORQ AX, AX
	PCALIGN $32
taps:
	VBROADCASTSS (SI)(AX*4), X4
	VCVTPS2PD X4, Y4
	VCVTPS2PD (DX)(AX*4), Y5
	VCVTPS2PD 16(DX)(AX*4), Y6
	VCVTPS2PD 32(DX)(AX*4), Y7
	VCVTPS2PD 48(DX)(AX*4), Y8
	VMULPD Y4, Y5, Y5
	VMULPD Y4, Y6, Y6
	VMULPD Y4, Y7, Y7
	VMULPD Y4, Y8, Y8
	VADDPD Y5, Y0, Y0
	VADDPD Y6, Y1, Y1
	VADDPD Y7, Y2, Y2
	VADDPD Y8, Y3, Y3
	INCQ AX
	CMPQ AX, CX
	JL taps
	VMOVUPD Y0, (DI)
	VMOVUPD Y1, 32(DI)
	VMOVUPD Y2, 64(DI)
	VMOVUPD Y3, 96(DI)
	VZEROUPPER
	RET
