//go:build cgo && (a2bench || a2simd)

#include <a2full/nam_a2full.c>

#if defined(A2_SIMD_SET_X86)
// Instantiate the pinned kernel with 16 independent frames per vector.
// Keep the AVX2 FMA order, prewarm and history layout unchanged.
#define K_NAME(x) fretty_avx512_##x
#define K_TARGET A2_SIMD_TARGET("avx512f,fma")
#define VF __m512
#define VL 16
#define V_LOAD(p) _mm512_loadu_ps(p)
#define V_STORE(p, v) _mm512_storeu_ps(p, v)
#define V_SPLAT(x) _mm512_set1_ps(x)
#define V_ADD(a, b) _mm512_add_ps(a, b)
#define V_MUL(a, b) _mm512_mul_ps(a, b)
#define V_MAX(a, b) _mm512_max_ps(a, b)
#define V_MADD(c, a, b) _mm512_fmadd_ps(a, b, c)
#define NV_LAYER 1
#define NV_HEAD 4
#include <src/a2_simd_kernel.h>
#endif

void fretty_full_process(nam_a2full_t *engine, const float *in, float *out, int n, int wide) {
#if defined(A2_SIMD_SET_X86)
    // Upstream reserves only eight padding slots. Never round a partial
    // vector up to 16. Both kernels can advance the same history.
    if (wide && n % 16 == 0) {
        fretty_avx512_run(engine, in, out, n);
        return;
    }
#endif
    nam_a2full_process(engine, &in, &out, n);
}
