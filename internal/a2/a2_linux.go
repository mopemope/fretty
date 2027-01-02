//go:build cgo && (a2bench || a2simd)

package a2

/*
// These limits size the engine and its history. Set both for every C
// translation unit, including the two upstream implementations.
#cgo CFLAGS: -O3 -DNAM_A2LITE_MAX_BUFFER_SIZE=256 -DNAM_A2FULL_MAX_BUFFER_SIZE=256
#include <stdlib.h>
#include <time.h>
#include <a2lite/nam_a2lite.h>
#include <a2full/nam_a2full.h>

_Static_assert(NAM_A2LITE_MAX_BUFFER_SIZE == 256 && NAM_A2FULL_MAX_BUFFER_SIZE == 256,
               "unexpected A2 buffer size");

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

void fretty_full_process(nam_a2full_t *engine, const float *in, float *out, int n, int wide);

// One cgo crossing per host block. Neither Go slice escapes this call.
static void run_a2(void *p, int channels, int wide, const float *in, float *out, size_t len) {
    enum { limit = NAM_A2LITE_MAX_BUFFER_SIZE };
    while (len) {
        int n = len > limit ? limit : (int)len;
        if (channels == 3)
            nam_a2lite_process(&((lite_instance *)p)->engine, &in, &out, n);
        else
            fretty_full_process(&((full_instance *)p)->engine, in, out, n, wide);
        in += n;
        out += n;
        len -= n;
    }
}
*/
import "C"

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/cpu"
)

// Initialize both engines' lazy static CPU dispatch before concurrent loads.
var liteISA = C.GoString(C.nam_a2lite_instruction_set())
var fullISA = C.GoString(C.nam_a2full_instruction_set())

// Available reports whether both official kernels have SIMD support.
func Available() bool { return liteISA != "scalar" && fullISA != "scalar" }

// Model owns one C allocation. Never copy it or process it concurrently.
type Model struct {
	instance unsafe.Pointer
	channels C.int
	wide     C.int
	cleanup  runtime.Cleanup
}

func New(channels int, weights []float32) *Model {
	if !((channels == 3 && len(weights) == 1871) || (channels == 8 && len(weights) == 12146)) {
		return nil
	}
	p := C.create_a2(C.int(channels), (*C.float)(unsafe.Pointer(&weights[0])), C.int(len(weights)))
	if p == nil {
		return nil
	}
	m := &Model{instance: p, channels: C.int(channels)}
	// Respect upstream ISA limits and the OS support for saving ZMM state.
	if channels == 8 && fullISA == "avx2+fma" && cpu.X86.HasAVX512 && cpu.X86.HasAVX512F {
		m.wide = 1
	}
	m.cleanup = runtime.AddCleanup(m, release, p)
	return m
}

func release(p unsafe.Pointer) { C.free(p) }

// Close is only for exclusive owners outside playback. Shared rigs rely on
// cleanup once the last stage and any in-flight processing are unreachable.
func (m *Model) Close() {
	if m.instance != nil {
		m.cleanup.Stop()
		release(m.instance)
		m.instance = nil
	}
}
func (m *Model) ISA() string {
	if m.channels == 3 {
		return liteISA
	}
	if m.wide != 0 {
		return "avx512f+fma"
	}
	return fullISA
}
func (m *Model) Process(in, out []float32) {
	if len(in) != len(out) || m.instance == nil {
		panic("invalid A2 block or instance")
	}
	if len(in) == 0 {
		return
	}
	C.run_a2(m.instance, m.channels, m.wide, (*C.float)(unsafe.Pointer(&in[0])), (*C.float)(unsafe.Pointer(&out[0])), C.size_t(len(in)))
	runtime.KeepAlive(m)
}

func ThreadCPU() int64 { return int64(C.cpu_ns()) }
