//go:build !linux && !darwin

package revision

import "errors"

func readPass(binding, string) (passState, error) { return passState{}, errors.ErrUnsupported }

func writePass(binding, string, passState, passRecord, func() error) error {
	return errors.ErrUnsupported
}
