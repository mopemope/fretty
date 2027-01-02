//go:build !purego

#include "textflag.h"
#include "go_asm.h"

#define STRIDE (const_chunk * 4)

// Both weights are ready before consuming the four input vectors.
// Keep column order and round each multiply before adding (no FMA).
#define PAIR(input, a, b) \
	VMULPS input, Y12, Y14; \
	VMULPS input, Y13, Y15; \
	VADDPS Y14, a, a; \
	VADDPS Y15, b, b

#define COLUMN(ptr, offset) \
	VMOVUPS (ptr)(AX*4), Y8; \
	VMOVUPS 32(ptr)(AX*4), Y9; \
	VMOVUPS 64(ptr)(AX*4), Y10; \
	VMOVUPS 96(ptr)(AX*4), Y11; \
	VBROADCASTSS offset(R9), Y12; \
	VBROADCASTSS (offset+4)(R9), Y13; \
	PAIR(Y8, Y0, Y1); \
	PAIR(Y9, Y2, Y3); \
	PAIR(Y10, Y4, Y5); \
	PAIR(Y11, Y6, Y7)

// Each call computes the whole matrix. Reuse a 32-frame input tile
// across all output pairs before advancing to the next tile. Every row
// has chunk slots, so a partial tile cannot reach caller storage.
TEXT ·mac2AVX2(SB), NOSPLIT, $0-105
	MOVQ inputs_base+24(FP), SI
	MOVQ inputs_len+32(FP), CX
	MOVQ frames+96(FP), R8
	MOVBLZX residual+104(FP), R12
	// Process groups of four, with a single column for the mono
	// input or the condition at the end of a dilated convolution.
	MOVQ CX, R13
	ANDQ $-4, R13
	XORQ AX, AX
frames:
	MOVQ dst_base+0(FP), DI
	MOVQ dst_len+8(FP), DX
	LEAQ (DI)(DX*8), DX
	MOVQ weights_base+48(FP), R9
	MOVQ bias_base+72(FP), R11
	// DI walks the output pointers up to DX. R9 and R11 advance
	// through the packed weights and bias in the same order.
outputs:
	VXORPS Y0, Y0, Y0
	VXORPS Y1, Y1, Y1
	VXORPS Y2, Y2, Y2
	VXORPS Y3, Y3, Y3
	VXORPS Y4, Y4, Y4
	VXORPS Y5, Y5, Y5
	VXORPS Y6, Y6, Y6
	VXORPS Y7, Y7, Y7
	XORQ BX, BX
	TESTQ R13, R13
	JZ last
	PCALIGN $32
columns:
	MOVQ (SI)(BX*8), R10
	MOVQ 8(SI)(BX*8), R15
	COLUMN(R10, 0)
	COLUMN(R15, 8)
	MOVQ 16(SI)(BX*8), R10
	MOVQ 24(SI)(BX*8), R15
	COLUMN(R10, 16)
	COLUMN(R15, 24)
	ADDQ $32, R9
	ADDQ $4, BX
	CMPQ BX, R13
	JL columns
last:
	CMPQ BX, CX
	JE bias
	MOVQ (SI)(BX*8), R10
	COLUMN(R10, 0)
	ADDQ $8, R9
	INCQ BX
	JMP last
bias:
	// Residual rows have a history prefix. Use the two prepared
	// destinations so the kernel can write directly to either layout.
	MOVQ 0(DI), R15
	MOVQ 8(DI), R10
	// Match NAM's rounding order: bias + dot, or (input + bias) + dot.
	VBROADCASTSS 0(R11), Y8
	VBROADCASTSS 4(R11), Y9
	VMOVAPS Y8, Y10
	VMOVAPS Y9, Y11
	VMOVAPS Y8, Y12
	VMOVAPS Y9, Y13
	VMOVAPS Y8, Y14
	VMOVAPS Y9, Y15
	TESTL R12, R12
	JZ store
	VADDPS 0(R15)(AX*4), Y8, Y8
	VADDPS 0(R10)(AX*4), Y9, Y9
	VADDPS 32(R15)(AX*4), Y10, Y10
	VADDPS 32(R10)(AX*4), Y11, Y11
	VADDPS 64(R15)(AX*4), Y12, Y12
	VADDPS 64(R10)(AX*4), Y13, Y13
	VADDPS 96(R15)(AX*4), Y14, Y14
	VADDPS 96(R10)(AX*4), Y15, Y15
store:
	VADDPS Y8, Y0, Y0
	VMOVUPS Y0, 0(R15)(AX*4)
	VADDPS Y9, Y1, Y1
	VMOVUPS Y1, 0(R10)(AX*4)
	VADDPS Y10, Y2, Y2
	VMOVUPS Y2, 32(R15)(AX*4)
	VADDPS Y11, Y3, Y3
	VMOVUPS Y3, 32(R10)(AX*4)
	VADDPS Y12, Y4, Y4
	VMOVUPS Y4, 64(R15)(AX*4)
	VADDPS Y13, Y5, Y5
	VMOVUPS Y5, 64(R10)(AX*4)
	VADDPS Y14, Y6, Y6
	VMOVUPS Y6, 96(R15)(AX*4)
	VADDPS Y15, Y7, Y7
	VMOVUPS Y7, 96(R10)(AX*4)
	ADDQ $16, DI
	ADDQ $8, R11
	CMPQ DI, DX
	JL outputs
	ADDQ $32, AX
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

// A2 Full uses a fixed slope of .01. As in activateAVX2, partial
// vectors only touch private scratch. No padding enters the history.
DATA ·slope+0(SB)/4, $(0.01)
GLOBL ·slope(SB), RODATA|NOPTR, $4

TEXT ·leakyReLUAVX2(SB), NOSPLIT, $0-56
	MOVQ hidden_base+0(FP), SI
	MOVQ hidden_len+8(FP), CX
	MOVQ sum_base+24(FP), DI
	MOVQ frames+48(FP), DX
	VBROADCASTSS ·slope(SB), Y2
rows:
	XORQ AX, AX
lanes:
	VMOVUPS (SI)(AX*4), Y0
	VMULPS Y0, Y2, Y1
	VMAXPS Y1, Y0, Y0
	VADDPS (DI)(AX*4), Y0, Y1
	VMOVUPS Y0, (SI)(AX*4)
	VMOVUPS Y1, (DI)(AX*4)
	ADDQ $8, AX
	CMPQ AX, DX
	JL lanes
	ADDQ $STRIDE, SI
	ADDQ $STRIDE, DI
	DECQ CX
	JNZ rows
	VZEROUPPER
	RET
