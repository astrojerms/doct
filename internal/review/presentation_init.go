package review

import (
	"errors"
	"path"

	"github.com/astrojerms/doct/internal/boundfs"
)

// PresentationID adopts an existing adjacent review without rewriting it, or
// initializes one under the ordinary writer lock. A fresh managed copy must
// never adopt an existing sidecar. Return the newly published snapshot so an
// abandoned startup can remove only its own unchanged managed files.
func PresentationID(root *boundfs.Root, source string, fresh bool, validate func() error) (string, boundfs.File, error) {
	unlock, err := root.Lock(path.Dir(source))
	if err != nil {
		return "", boundfs.File{}, err
	}
	defer unlock()
	if err := validate(); err != nil {
		return "", boundfs.File{}, err
	}
	if err := root.Absent(source + intentSuffix); err != nil {
		return "", boundfs.File{}, interrupted(source)
	}
	original, err := readSource(root, source)
	if err != nil {
		return "", boundfs.File{}, err
	}
	name := source + sidecarSuffix
	if fresh {
		if err := root.Absent(name); err != nil {
			return "", boundfs.File{}, err
		}
	} else {
		file, _, err := readReview(root, name)
		if err == nil {
			if err := file.ValidateSource(source, original.data); err != nil {
				return "", boundfs.File{}, err
			}
			return file.DocumentID, boundfs.File{}, nil
		}
		if !errors.Is(err, errMissingReview) {
			return "", boundfs.File{}, err
		}
	}
	file := NewFile()
	store, err := NewStore(root, source, file.DocumentID, false, validate)
	if err != nil {
		return "", boundfs.File{}, err
	}
	data, err := encodeReview(&file)
	if err != nil {
		return "", boundfs.File{}, err
	}
	stage, err := root.Stage(name, data, 0600)
	if err != nil {
		return "", boundfs.File{}, err
	}
	defer stage.Discard()
	published, err := stage.PublishChecked(nil, func() error {
		if err := original.check(); err != nil {
			return err
		}
		if err := store.ready(); err != nil {
			return err
		}
		return store.uninterrupted()
	})
	return file.DocumentID, published, err
}
