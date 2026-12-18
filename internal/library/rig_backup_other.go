//go:build !linux

package library

import "errors"

func publishRigDirectory(stage, target string) error {
	return errors.New("Publishing a restored Rig directory requires Linux")
}
