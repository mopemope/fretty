//go:build !purego

#include "textflag.h"
#include "go_asm.h"

#define STRIDE (const_chunk * 4)

// Two adjacent vectors share one weight broadcast. Keep column order and
// round each multiply before adding (no FMA).
#define DOT(offset, lo, hi) \
	VBROADCASTSS offset(R9), Y10; \
	VMULPS Y8, Y10, Y11; \
	VMULPS Y9, Y10, Y12; \
	VADDPS Y11, lo, lo; \
	VADDPS Y12, hi, hi

#define COLUMN(ptr, offset) \
	VMOVUPS (ptr)(AX*4), Y8; \
	VMOVUPS 32(ptr)(AX*4), Y9; \
	DOT(offset, Y0, Y4); \
	DOT((offset+4), Y1, Y5); \
	DOT((offset+8), Y2, Y6); \
	DOT((offset+12), Y3, Y7)

// Compute four outputs over 16 frames. Every row is private and has
// chunk slots, so the last tile can extend beyond the active frames.
TEXT ·mac4AVX2(SB), NOSPLIT, $0-73
	MOVQ dst+0(FP), DI
	MOVQ inputs_base+8(FP), SI
	MOVQ inputs_len+16(FP), CX
	MOVQ weights_base+32(FP), DX
	MOVQ bias+56(FP), R11
	MOVQ frames+64(FP), R8
	MOVBLZX residual+72(FP), R12
	// Process pairs in order, with a single column for the mono
	// input or the condition at the end of a dilated convolution.
	MOVQ CX, R13
	ANDQ $-2, R13
	XORQ AX, AX
frames:
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y2, Y2, Y2
	VXORPS Y3, Y3, Y3
	VXORPS Y4, Y4, Y4
	VXORPS Y5, Y5, Y5
	VXORPS Y6, Y6, Y6
	VXORPS Y7, Y7, Y7
	MOVQ DX, R9
	XORQ BX, BX
	TESTQ R13, R13
	JZ last
	PCALIGN $32
columns:
	MOVQ (SI)(BX*8), R10
	MOVQ 8(SI)(BX*8), R15
	COLUMN(R10, 0)
	COLUMN(R15, 16)
	ADDQ $32, R9
	ADDQ $2, BX
	CMPQ BX, R13
	JL columns
last:
	CMPQ BX, CX
	JE bias
	MOVQ (SI)(BX*8), R10
	COLUMN(R10, 0)
bias:
	// Match NAM's rounding order: bias + dot, or (input + bias) + dot.
	VBROADCASTSS 0(R11), Y8
	VBROADCASTSS 4(R11), Y9
	VBROADCASTSS 8(R11), Y10
	VBROADCASTSS 12(R11), Y11
	VMOVAPS Y8, Y12
	VMOVAPS Y9, Y13
	VMOVAPS Y10, Y14
	VMOVAPS Y11, Y15
	TESTL R12, R12
	JZ store
	VADDPS (DI), Y8, Y8
	VADDPS STRIDE(DI), Y9, Y9
	VADDPS (2*STRIDE)(DI), Y10, Y10
	VADDPS (3*STRIDE)(DI), Y11, Y11
	VADDPS 32(DI), Y12, Y12
	VADDPS (STRIDE+32)(DI), Y13, Y13
	VADDPS (2*STRIDE+32)(DI), Y14, Y14
	VADDPS (3*STRIDE+32)(DI), Y15, Y15
store:
	VADDPS Y8, Y0, Y0
	VADDPS Y9, Y1, Y1
	VADDPS Y10, Y2, Y2
	VADDPS Y11, Y3, Y3
	VADDPS Y12, Y4, Y4
	VADDPS Y13, Y5, Y5
	VADDPS Y14, Y6, Y6
	VADDPS Y15, Y7, Y7
	VMOVUPS Y0, (DI)
	VMOVUPS Y1, STRIDE(DI)
	VMOVUPS Y2, (2*STRIDE)(DI)
	VMOVUPS Y3, (3*STRIDE)(DI)
	VMOVUPS Y4, 32(DI)
	VMOVUPS Y5, (STRIDE+32)(DI)
	VMOVUPS Y6, (2*STRIDE+32)(DI)
	VMOVUPS Y7, (3*STRIDE+32)(DI)
	ADDQ $64, DI
	ADDQ $16, AX
	CMPQ AX, R8
	JL frames
	VZEROUPPER
	RET

// Both Tanh and Fasttanh use the rational approximation in
// vst3go/v2/pkg/dsp/nam v2.2.3 (see vst3go.LICENSE).
DATA ·tanh+0(SB)/4, $(2.45550750702956)
DATA ·tanh+4(SB)/4, $(0.893229853513558)
DATA ·tanh+8(SB)/4, $(0.821226666969744)
DATA ·tanh+12(SB)/4, $(2.44506634652299)
DATA ·tanh+16(SB)/4, $(0.814642734961073)
DATA ·tanh+20(SB)/4, $0x7fffffff
GLOBL ·tanh(SB), RODATA|NOPTR, $24

// Apply the activation in place and add the same values to the head.
// Hidden and sum always have the same number of private rows.
TEXT ·activateAVX2(SB), NOSPLIT, $0-56
	MOVQ hidden_base+0(FP), SI
	MOVQ hidden_len+8(FP), CX
	MOVQ sum_base+24(FP), DI
	MOVQ frames+48(FP), DX
	VBROADCASTSS ·tanh+0(SB), Y10
	VBROADCASTSS ·tanh+4(SB), Y11
	VBROADCASTSS ·tanh+8(SB), Y12
	VBROADCASTSS ·tanh+12(SB), Y13
	VBROADCASTSS ·tanh+16(SB), Y14
	VBROADCASTSS ·tanh+20(SB), Y15
rows:
	XORQ AX, AX
lanes:
	VMOVUPS (SI)(AX*4), Y0
	VANDPS Y15, Y0, Y1
	VMULPS Y0, Y0, Y2
	// x * (A + A*abs(x) + (B + C*abs(x))*x²)
	VMULPS Y1, Y10, Y3
	VMULPS Y1, Y12, Y4
	VADDPS Y10, Y3, Y3
	VADDPS Y11, Y4, Y4
	VMULPS Y2, Y4, Y4
	VADDPS Y4, Y3, Y3
	VMULPS Y0, Y3, Y3
	// D + (D + x²)*abs(x + E*x*abs(x))
	VMULPS Y0, Y14, Y5
	VMULPS Y1, Y5, Y5
	VADDPS Y0, Y5, Y5
	VANDPS Y15, Y5, Y5
	VADDPS Y13, Y2, Y6
	VMULPS Y6, Y5, Y5
	VADDPS Y13, Y5, Y5
	VDIVPS Y5, Y3, Y3
	VADDPS (DI)(AX*4), Y3, Y4
	VMOVUPS Y3, (SI)(AX*4)
	VMOVUPS Y4, (DI)(AX*4)
	ADDQ $8, AX
	CMPQ AX, DX
	JL lanes
	ADDQ $STRIDE, SI
	ADDQ $STRIDE, DI
	DECQ CX
	JNZ rows
	VZEROUPPER
	RET
