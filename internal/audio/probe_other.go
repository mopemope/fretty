//go:build !linux

package audio

import "context"

func measureDoubleFade(_ context.Context, run func() (bool, error)) (bool, error) {
	return run()
}
