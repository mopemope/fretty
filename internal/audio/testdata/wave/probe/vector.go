package nam

import (
	"simd/archsimd"
	"unsafe"
)

// The upstream mac contract guarantees n contiguous samples at each row
// pointer. Keep the order of input channels and add the bias only at the end.
func mac(dst matrix, rows []*float32, w weights, n int) {
	if !archsimd.X86.AVX2() || n%8 != 0 || w.out%4 != 0 {
		scalarMAC(dst, rows, w, n)
		return
	}
	for o := 0; o < w.out; o += 4 {
		packed := w.packed[o*w.in : (o+4)*w.in]
		y0, y1 := dst.row(o, 0, n), dst.row(o+1, 0, n)
		y2, y3 := dst.row(o+2, 0, n), dst.row(o+3, 0, n)
		for t := 0; t < n; t += 8 {
			var a, b, c, d archsimd.Float32x8
			for i, r := range rows[:w.in] {
				x := archsimd.LoadFloat32x8(unsafe.Slice(r, n)[t:])
				v := packed[4*i : 4*i+4]
				a = a.Add(x.Mul(archsimd.BroadcastFloat32x8(v[0])))
				b = b.Add(x.Mul(archsimd.BroadcastFloat32x8(v[1])))
				c = c.Add(x.Mul(archsimd.BroadcastFloat32x8(v[2])))
				d = d.Add(x.Mul(archsimd.BroadcastFloat32x8(v[3])))
			}
			archsimd.LoadFloat32x8(y0[t:]).Add(a).Store(y0[t:])
			archsimd.LoadFloat32x8(y1[t:]).Add(b).Store(y1[t:])
			archsimd.LoadFloat32x8(y2[t:]).Add(c).Store(y2[t:])
			archsimd.LoadFloat32x8(y3[t:]).Add(d).Store(y3[t:])
		}
	}
}
