//go:build !linux

package library

import "errors"

func replaceRig(dir, temp, target, hash string) error {
	return errors.New("Overwriting a Rig requires Linux")
}
