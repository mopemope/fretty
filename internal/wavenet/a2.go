package wavenet

// A2Layout returns the per-layer tap counts and dilations shared by the
// A2 shape check and the A2 weight reader. Each call owns its slices.
func A2Layout() (kernels, dilations []int) {
	return []int{6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 15, 15, 6, 6, 6, 6, 6, 6, 6},
		[]int{1, 3, 7, 17, 41, 101, 239, 1, 3, 7, 17, 41, 101, 239, 1, 13, 1, 3, 7, 17, 41, 101, 239}
}

// A2Plan builds a validated Lite or Full layout with the pinned Go
// processor's rounding order and silence history. The caller checks all
// operators and selects the submodel before passing its weights.
func A2Plan(channels int, w []float32) *Plan {
	const headTaps = 16
	if leakyReLU == nil || !((channels == 3 && len(w) == 1871) || (channels == 8 && len(w) == 12146)) {
		return nil
	}
	take := weightReader(w)
	kernels, dilations := A2Layout()
	s := packedStack{
		channels: channels,
		input:    pack(take, 1, channels, 1, false, false),
		layers:   make([]packedLayer, len(kernels)),
		headTaps: headTaps,
	}
	warm := headTaps
	for i, k := range kernels {
		s.layers[i] = packLayer(take, channels, k, dilations[i])
		warm += (k - 1) * dilations[i]
	}
	s.head = pack(take, channels, 1, headTaps, true, false)
	return &Plan{wide: wideA2, stacks: []packedStack{s}, scale: take(1)[0], warm: warm}
}
