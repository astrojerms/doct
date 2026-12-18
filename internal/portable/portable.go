// Package portable transfers one local document and explicitly selected files
// in a versioned ZIP. Only manifest paths, never ZIP metadata, name outputs.
package portable

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"hash/crc32"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/portable/pathcheck"
	"github.com/astrojerms/doct/internal/review"
)

const (
	manifestName = "manifest.json"
	prefix       = "files/"
	sidecar      = pathcheck.Sidecar
	journal      = pathcheck.Journal
	maxAssets    = 256
	maxManifest  = 1 << 20
	maxText      = 16 << 20
	maxPayload   = 128 << 20
	maxArchive   = 132 << 20
)

type manifest struct {
	Version     int      `json:"version"`
	Document    string   `json:"document"`
	Assets      []string `json:"assets"`
	Discussions bool     `json:"discussions"`
}

func (m manifest) paths(root string) ([]string, error) {
	if m.Version != 1 {
		return nil, fmt.Errorf("unsupported manifest version %d", m.Version)
	}
	if m.Assets == nil || len(m.Assets) > maxAssets {
		return nil, fmt.Errorf("manifest requires an array of up to %d assets", maxAssets)
	}
	if strings.Contains(m.Document, "/") || len(m.Document)+len(sidecar) > 255 || pathcheck.Reserved(m.Document) {
		return nil, fmt.Errorf("invalid document basename %q", m.Document)
	}
	names := make([]string, 0, 2+len(m.Assets))
	names = append(names, m.Document)
	if m.Discussions {
		names = append(names, m.Document+sidecar)
	}
	names = append(names, m.Assets...)
	seen := make(pathcheck.Paths)
	for i, name := range names {
		if pathcheck.CheckoutPath(name) {
			return nil, errors.New("cannot package private checkout files")
		}
		if err := seen.Check(name, pathcheck.Fold, m.Discussions && i == 1); err != nil {
			return nil, err
		}
		if err := boundfs.OutsideHistory(filepath.Join(root, name)); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// Split retains symlink/.. semantics in a caller's explicit local parent.
func split(name string) (dir, base string, err error) {
	first, _, _ := strings.Cut(name, "/")
	if strings.Contains(first, ":") || strings.HasPrefix(name, "//") || strings.HasPrefix(name, `\\`) {
		return "", "", fmt.Errorf("expected a local path, not a URL: %q", name)
	}
	dir, base = filepath.Split(name)
	if dir == "" {
		dir = "."
	}
	if base == "" || base == "." || base == ".." || pathcheck.Reserved(base) {
		return "", "", fmt.Errorf("invalid or reserved path %q", name)
	}
	return dir, base, nil
}

// A bare basename from inside the private directory or a parent alias
// must not bypass the archive inventory's reserved component checks.
func archivePath(name string) (dir, base string, err error) {
	_, base, err = split(name)
	if err != nil {
		return "", "", err
	}
	abs, err := boundfs.LocalReviewPath(name, false)
	if err != nil {
		return "", "", err
	}
	if pathcheck.CheckoutPath(filepath.ToSlash(abs)) {
		return "", "", errors.New("cannot package private checkout files")
	}
	return filepath.Dir(abs), base, nil
}

func destination(name string) (string, error) {
	dir, _, err := archivePath(name)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(name); err == nil {
		return "", fmt.Errorf("output %q already exists", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return dir, nil
}

// The source and review are validated in memory before any writes. Binary
// assets stream from a bounded reader into private staging instead.
type entry struct {
	name         string
	size         int64
	open         func() (io.ReadCloser, error)
	data         []byte
	checkZeroCRC bool
}

func (e entry) copyTo(w io.Writer) error {
	if e.open == nil {
		_, err := w.Write(e.data)
		return err
	}
	r, err := e.open()
	if err != nil {
		return err
	}
	defer r.Close()
	// archive/zip treats a zero checksum without a data descriptor as
	// absent. A package requires a checksum even in that case.
	var crc hash.Hash32
	if e.checkZeroCRC {
		crc = crc32.NewIEEE()
		w = io.MultiWriter(w, crc)
	}
	n, err := io.Copy(w, io.LimitReader(r, e.size+1))
	if err != nil {
		return err
	}
	if n != e.size {
		return fmt.Errorf("size of %q differs from expected %d bytes", e.name, e.size)
	}
	if crc != nil && crc.Sum32() != 0 {
		return fmt.Errorf("checksum mismatch for %q", e.name)
	}
	return nil
}

func (e *entry) read(limit int64) error {
	if e.size > limit {
		return fmt.Errorf("%q exceeds %d byte limit", e.name, limit)
	}
	var b bytes.Buffer
	b.Grow(int(e.size) + bytes.MinRead)
	if err := e.copyTo(&b); err != nil {
		return fmt.Errorf("read %q: %w", e.name, err)
	}
	e.data, e.open = b.Bytes(), nil
	return nil
}

// Strip on both pack and unpack: an incoming ZIP may have been made from a
// raw, recovery-bearing sidecar. V1 has no private history; keep its bytes.
func (e *entry) shareReview(source *entry) error {
	if err := e.read(review.MaxSharedBytes); err != nil {
		return err
	}
	file, err := review.DecodeShared(e.data)
	if err != nil || file.Version == 1 {
		return err
	}
	// Validate recovery evidence before removing it from the sharing copy.
	if err := file.ValidateSource(source.name, source.data); err != nil {
		return err
	}
	out := bytes.NewBuffer(e.data[:0])
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(file.SharingCopy()); err != nil {
		return err
	}
	// Recording the redactions can grow both the byte and record counts.
	e.data, e.size = out.Bytes(), int64(out.Len())
	_, err = review.DecodeShared(e.data)
	return err
}

var errPayloadLimit = errors.New("package exceeds 128 MiB payload limit")

func validate(entries []entry, discussions bool) error {
	var total int64
	for _, e := range entries {
		if e.size < 0 || e.size > maxPayload-total {
			return errPayloadLimit
		}
		total += e.size
	}
	if err := entries[0].read(maxText); err != nil {
		return err
	}
	if !utf8.Valid(entries[0].data) {
		return fmt.Errorf("%q is not valid UTF-8", entries[0].name)
	}
	if discussions {
		storage := &entries[1]
		originalSize := storage.size
		if err := storage.shareReview(&entries[0]); err != nil {
			return fmt.Errorf("invalid review %q: %w", storage.name, err)
		}
		if total-originalSize+storage.size > maxPayload {
			return errPayloadLimit
		}
	}
	return nil
}
