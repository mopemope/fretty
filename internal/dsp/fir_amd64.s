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

// Two complex bins per vector. Use separate multiplies and adds to
// preserve rounding. The final bin of a real spectrum is unpaired.
TEXT ·addSpectrumAVX2(SB), NOSPLIT, $0-72
	MOVQ sum_base+0(FP), DI
	MOVQ sum_len+8(FP), CX
	MOVQ a_base+24(FP), SI
	MOVQ b_base+48(FP), DX
	XORQ AX, AX
	CMPQ CX, $2
	JL last
	PCALIGN $32
bins:
	VMOVUPD (SI)(AX*1), Y0
	VMOVUPD (DX)(AX*1), Y1
	VPERMILPD $0, Y0, Y2
	VPERMILPD $15, Y0, Y3
	VPERMILPD $5, Y1, Y4
	VMULPD Y1, Y2, Y2
	VMULPD Y4, Y3, Y3
	VADDSUBPD Y3, Y2, Y2
	VADDPD (DI)(AX*1), Y2, Y2
	VMOVUPD Y2, (DI)(AX*1)
	ADDQ $32, AX
	SUBQ $2, CX
	CMPQ CX, $2
	JGE bins
last:
	TESTQ CX, CX
	JZ done
	VMOVUPD (SI)(AX*1), X0
	VMOVUPD (DX)(AX*1), X1
	VPERMILPD $0, X0, X2
	VPERMILPD $3, X0, X3
	VPERMILPD $1, X1, X4
	VMULPD X1, X2, X2
	VMULPD X4, X3, X3
	VADDSUBPD X3, X2, X2
	VADDPD (DI)(AX*1), X2, X2
	VMOVUPD X2, (DI)(AX*1)
done:
	VZEROUPPER
	RET
