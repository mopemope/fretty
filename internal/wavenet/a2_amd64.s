//go:build !purego

#include "textflag.h"

// Four 16-frame vectors of one input column feed every output in
// the group. Each accumulator follows Go's column order without FMA.
#define LOAD_COLUMN \
	MOVQ (SI)(BX*8), R15; \
	VMOVUPS 0(R15)(AX*4), Z16; \
	VMOVUPS 64(R15)(AX*4), Z17; \
	VMOVUPS 128(R15)(AX*4), Z18; \
	VMOVUPS 192(R15)(AX*4), Z19

#define DOT(weight, a, b, c, d) \
	VBROADCASTSS weight, Z20; \
	VMULPS Z16, Z20, Z21; \
	VMULPS Z17, Z20, Z22; \
	VMULPS Z18, Z20, Z23; \
	VMULPS Z19, Z20, Z24; \
	VADDPS Z21, a, a; \
	VADDPS Z22, b, b; \
	VADDPS Z23, c, c; \
	VADDPS Z24, d, d

#define ZERO(a, b, c, d) \
	VPXORD a, a, a; \
	VPXORD b, b, b; \
	VPXORD c, c, c; \
	VPXORD d, d, d

// Add bias to the current input before the dot product for residuals.
#define STORE(i, a, b, c, d, label) \
	MOVQ (8*i)(DI), R15; \
	VBROADCASTSS (4*i)(R11), Z16; \
	VMOVAPS Z16, Z17; \
	VMOVAPS Z16, Z18; \
	VMOVAPS Z16, Z19; \
	TESTL R12, R12; \
	JZ label; \
	VADDPS 0(R15)(AX*4), Z16, Z16; \
	VADDPS 64(R15)(AX*4), Z17, Z17; \
	VADDPS 128(R15)(AX*4), Z18, Z18; \
	VADDPS 192(R15)(AX*4), Z19, Z19; \
label: \
	VADDPS Z16, a, a; \
	VADDPS Z17, b, b; \
	VADDPS Z18, c, c; \
	VADDPS Z19, d, d; \
	VMOVUPS a, 0(R15)(AX*4); \
	VMOVUPS b, 64(R15)(AX*4); \
	VMOVUPS c, 128(R15)(AX*4); \
	VMOVUPS d, 192(R15)(AX*4)

// Only for A2. The padded destination lengths 2, 4 and 8 identify
// the mono head, three-channel Lite and eight-channel Full respectively.
// R9 and R10 point to consecutive output pairs in the AVX2 weight layout.
TEXT ·macA2AVX512(SB), NOSPLIT, $0-105
	MOVQ inputs_base+24(FP), SI
	MOVQ inputs_len+32(FP), CX
	MOVQ frames+96(FP), R8
	MOVBLZX residual+104(FP), R12
	XORQ AX, AX
frames:
	MOVQ dst_base+0(FP), DI
	MOVQ dst_len+8(FP), DX
	MOVQ weights_base+48(FP), R9
	MOVQ bias_base+72(FP), R11
group:
	ZERO(Z0, Z1, Z2, Z3)
	XORQ BX, BX
	CMPQ DX, $2
	JE mono
	LEAQ (R9)(CX*8), R10
	ZERO(Z4, Z5, Z6, Z7)
	ZERO(Z8, Z9, Z10, Z11)
	CMPQ DX, $4
	JE lite
	ZERO(Z12, Z13, Z14, Z15)
full:
	LOAD_COLUMN
	DOT(0(R9)(BX*8), Z0, Z1, Z2, Z3)
	DOT(4(R9)(BX*8), Z4, Z5, Z6, Z7)
	DOT(0(R10)(BX*8), Z8, Z9, Z10, Z11)
	DOT(4(R10)(BX*8), Z12, Z13, Z14, Z15)
	INCQ BX
	CMPQ BX, CX
	JL full
	STORE(3, Z12, Z13, Z14, Z15, bias3)
	JMP three
lite:
	LOAD_COLUMN
	DOT(0(R9)(BX*8), Z0, Z1, Z2, Z3)
	DOT(4(R9)(BX*8), Z4, Z5, Z6, Z7)
	DOT(0(R10)(BX*8), Z8, Z9, Z10, Z11)
	INCQ BX
	CMPQ BX, CX
	JL lite
three:
	STORE(2, Z8, Z9, Z10, Z11, bias2)
	STORE(1, Z4, Z5, Z6, Z7, bias1)
	JMP one
mono:
	LOAD_COLUMN
	DOT(0(R9)(BX*8), Z0, Z1, Z2, Z3)
	INCQ BX
	CMPQ BX, CX
	JL mono
one:
	STORE(0, Z0, Z1, Z2, Z3, bias0)
	CMPQ DX, $8
	JNE next
	// Full alone needs a second group. DX = 0 selects four more
	// outputs and ends the tile after that group.
	LEAQ (R10)(CX*8), R9
	ADDQ $32, DI
	ADDQ $16, R11
	XORQ DX, DX
	JMP group
next:
	ADDQ $64, AX
	CMPQ AX, R8
	JL frames
	VZEROUPPER
	RET
