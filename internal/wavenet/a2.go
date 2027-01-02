package wavenet

// A2Layout returns the per-layer tap counts and dilations shared by the
// A2 shape check and the Full weight reader. Each call owns its slices.
func A2Layout() (kernels, dilations []int) {
	return []int{6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 15, 15, 6, 6, 6, 6, 6, 6, 6},
		[]int{1, 3, 7, 17, 41, 101, 239, 1, 3, 7, 17, 41, 101, 239, 1, 13, 1, 3, 7, 17, 41, 101, 239}
}

// A2FullPlan builds the validated eight-channel layout with the pinned Go
// processor's rounding order and silence history. The caller checks all
// operators and selects the submodel before passing its weights.
func A2FullPlan(w []float32) *Plan {
	const channels, headTaps = 8, 16
	if leakyReLU == nil || len(w) != 12146 {
		return nil
	}
	take := weightReader(w)
	kernels, dilations := A2Layout()
	s := packedStack{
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
	return &Plan{stacks: []packedStack{s}, scale: take(1)[0], warm: warm}
}
