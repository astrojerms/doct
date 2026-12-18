package review

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/astrojerms/doct/internal/boundfs"
)

// Merge implements Git's low-level three-way driver protocol. The arguments
// are sidecars themselves, often temporary files with no document alongside.
// Only a clean merge can replace OURS. No source edits are applied here.
func Merge(base, ours, theirs string) error {
	for _, name := range [...]string{base, theirs} {
		if _, err := boundfs.LocalReviewPath(name, false); err != nil {
			return err
		}
	}
	lock, managed, err := lockReview(ours)
	if err != nil {
		return err
	}
	defer lock.Close()
	// A case alias of a sidecar can replace the real file. Keep the document
	// path verbatim and fold only the two extensions when checking its journal.
	stem := strings.TrimSuffix(ours, filepath.Ext(ours))
	path := strings.TrimSuffix(stem, filepath.Ext(stem))
	if strings.EqualFold(ours[len(path):], sidecarSuffix) {
		if err := checkLocalPending(path); err != nil {
			return err
		}
	}

	var files [3]File
	var inputs [3]diskFile
	for i, name := range [...]string{base, ours, theirs} {
		inputs[i], err = readRegularLimit(name, MaxSharedBytes)
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("missing merge input %q", name)
		}
		if errors.Is(err, errFileTooLarge) {
			return fmt.Errorf("merge input %q exceeds %d byte limit", name, MaxSharedBytes)
		}
		if err != nil {
			return err
		}
		files[i], err = DecodeShared(inputs[i].data)
		if err != nil {
			return fmt.Errorf("invalid review %q: %w", name, err)
		}
	}
	if os.SameFile(inputs[1].info, inputs[0].info) || os.SameFile(inputs[1].info, inputs[2].info) {
		return errors.New("merge output OURS must be a different file from BASE and THEIRS")
	}
	data, err := mergeReviews(files[0], files[1], files[2])
	if err != nil {
		return fmt.Errorf("merge conflict: %w", err)
	}
	if bytes.Equal(inputs[1].data, data) {
		return nil
	}
	if err := checkReviewOutput(data, managed); err != nil {
		return err
	}
	tmp, err := stage(lock.Name(), data, 0600)
	if err != nil {
		return err
	}
	defer tmp.discard()
	// As with local writes, recheck the destination last before rename.
	for _, i := range [...]int{0, 2, 1} {
		if err := inputs[i].check(); err != nil {
			return err
		}
	}
	return tmp.publish(ours)
}
