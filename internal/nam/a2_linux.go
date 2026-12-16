//go:build cgo && a2bench

package nam

/*
#cgo CFLAGS: -O3
#include <stdlib.h>
#include <time.h>
#include <a2lite/nam_a2lite.h>
#include <a2full/nam_a2full.h>

_Static_assert(NAM_A2LITE_MAX_BUFFER_SIZE == 64 && NAM_A2FULL_MAX_BUFFER_SIZE == 64,
               "benchmark requires the default 64-frame ABI");

static long long cpu_ns(void) {
    struct timespec t;
    if (clock_gettime(CLOCK_THREAD_CPUTIME_ID, &t)) return -1;
    return t.tv_sec * 1000000000LL + t.tv_nsec;
}

// All retained pointers (including the engine's weights and history) point
// into the same C allocation. The source weights are copied by load_weights.
typedef struct {
    nam_a2lite_t engine;
    nam_a2lite_weights_t weights;
    nam_a2lite_state_t state;
} lite_instance;

typedef struct {
    nam_a2full_t engine;
    nam_a2full_weights_t weights;
    nam_a2full_state_t state;
} full_instance;

static void *create_a2(int channels, const float *weights, int count) {
    if (channels == 3) {
        lite_instance *p = calloc(1, sizeof(*p));
        if (!p || nam_a2lite_load_weights(&p->weights, weights, count)) {
            free(p);
            return NULL;
        }
        nam_a2lite_init(&p->engine, &p->weights, &p->state);
        nam_a2lite_prewarm(&p->engine);
        return p;
    }
    if (channels == 8) {
        full_instance *p = calloc(1, sizeof(*p));
        if (!p || nam_a2full_load_weights(&p->weights, weights, count)) {
            free(p);
            return NULL;
        }
        nam_a2full_init(&p->engine, &p->weights, &p->state);
        nam_a2full_prewarm(&p->engine);
        return p;
    }
    return NULL;
}

// One cgo crossing per host block. Neither Go slice escapes this call.
static void run_a2(void *p, int channels, const float *in, float *out, size_t len) {
    while (len) {
        int n = len > 64 ? 64 : (int)len;
        if (channels == 3)
            nam_a2lite_process(&((lite_instance *)p)->engine, &in, &out, n);
        else
            nam_a2full_process(&((full_instance *)p)->engine, &in, &out, n);
        in += n;
        out += n;
        len -= n;
    }
}
*/
import "C"

import "unsafe"

type simdA2 struct {
	instance unsafe.Pointer
	channels C.int
}

func newSIMDA2(channels int, weights []float32) *simdA2 {
	if !((channels == 3 && len(weights) == 1871) || (channels == 8 && len(weights) == 12146)) {
		return nil
	}
	p := C.create_a2(C.int(channels), (*C.float)(unsafe.Pointer(&weights[0])), C.int(len(weights)))
	if p == nil {
		return nil
	}
	return &simdA2{p, C.int(channels)}
}

func (m *simdA2) close() { C.free(m.instance); m.instance = nil }
func (m *simdA2) isa() string {
	if m.channels == 3 {
		return C.GoString(C.nam_a2lite_instruction_set())
	}
	return C.GoString(C.nam_a2full_instruction_set())
}
func (m *simdA2) process(in, out []float32) {
	if len(in) != len(out) || m.instance == nil {
		panic("invalid A2 block or instance")
	}
	if len(in) == 0 {
		return
	}
	C.run_a2(m.instance, m.channels, (*C.float)(unsafe.Pointer(&in[0])), (*C.float)(unsafe.Pointer(&out[0])), C.size_t(len(in)))
}

func threadCPU() int64 { return int64(C.cpu_ns()) }
