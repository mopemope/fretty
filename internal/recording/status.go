package recording

// Status is a value snapshot. The UI never sees the writer or callback buffers.
type Status struct {
	Generation                uint64
	Frames                    int
	DI, Pair                  bool
	DIPath                    string
	Preparing, Active, Saving bool
	Path                      string
	Err                       error
}

func (s Status) Busy() bool { return s.Preparing || s.Active || s.Saving }
