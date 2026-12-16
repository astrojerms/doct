//go:build !linux && !darwin

package editor

import "errors"

func runTerminal(*model) error {
	return errors.New("Markdown editing requires Linux or macOS")
}
