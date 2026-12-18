package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/astrojerms/doct/internal/boundfs"
)

// PresenceIdentity belongs to one listener binding, not one client or
// request. Share validation of a changed sidecar, never access decisions,
// discussion bytes or decoded reviews. It cannot authorize a document view.
type PresenceIdentity struct {
	mu    sync.Mutex
	proof identityProof
	local os.FileInfo
	ctime int64
	bound *boundfs.File
}

// Even inode and change time can coincide for an in-place edit within one
// filesystem clock tick. Re-read the actual ID field on every cache hit.
type identityProof struct {
	id     string
	offset int64
	size   int
	digest [sha256.Size]byte
}

func (p identityProof) matches(data []byte) bool {
	return p.size != 0 && sha256.Sum256(data) == p.digest
}

// Called only on fully validated JSON. Do not assume a field order, spelling
// of escapes, or that the ID occurs in the first block. Only a key (not a
// string value) is followed by a colon. A pathological span is not cached.
func proveIdentity(data []byte, id string) identityProof {
	dec := json.NewDecoder(bytes.NewReader(data))
	for {
		start := dec.InputOffset()
		token, err := dec.Token()
		if err != nil {
			return identityProof{}
		}
		if token != "document_id" {
			continue
		}
		after := bytes.TrimLeft(data[dec.InputOffset():], " \t\r\n")
		if len(after) == 0 || after[0] != ':' {
			continue
		}
		if _, err := dec.Token(); err != nil {
			return identityProof{}
		}
		end := dec.InputOffset()
		span := bytes.TrimLeft(data[start:end], ", \t\r\n")
		// Excess whitespace between key and value need not make a valid
		// short ID expensive. Bound even fully escaped presence IDs.
		if len(span) > 32<<10 {
			start = int64(len(data) - len(bytes.TrimLeft(after[1:], " \t\r\n")))
			span = data[start:end]
			if len(span) > 32<<10 {
				return identityProof{}
			}
		}
		return identityProof{id: id, offset: end - int64(len(span)), size: len(span), digest: sha256.Sum256(span)}
	}
}

func openPresenceFile(path string) (*os.File, os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, ErrDenied
	}
	f, err := os.OpenFile(path, os.O_RDONLY|reviewOpenFlags, 0)
	if err != nil {
		return nil, nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		f.Close()
		return nil, nil, ErrBusy
	}
	return f, opened, nil
}

// PresenceID verifies both readable files without reading Markdown or
// creating a sidecar. The empty ID is valid only before initialization.
func (p *PresenceIdentity) PresenceID(path string) (string, error) {
	if _, err := boundfs.LocalReviewPath(path, false); err != nil {
		return "", err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	source, _, err := openPresenceFile(path)
	if err != nil {
		return "", err
	}
	defer source.Close()
	name := path + sidecarSuffix
	f, info, err := openPresenceFile(name)
	if errors.Is(err, os.ErrNotExist) {
		p.local = nil
		if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
			return "", ErrBusy
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	ctime, stampErr := presenceChangeTime(f)
	original := diskFile{name: name, info: info}
	current := func() bool {
		if stampErr == nil {
			if now, err := presenceChangeTime(f); err != nil || now != ctime {
				return false
			}
		}
		return original.checkIdentity() == nil
	}
	if stampErr == nil && p.local != nil && p.ctime == ctime && os.SameFile(p.local, info) &&
		p.local.Mode() == info.Mode() && p.local.Size() == info.Size() && p.local.ModTime().Equal(info.ModTime()) {
		buf := make([]byte, p.proof.size)
		if _, err := f.ReadAt(buf, p.proof.offset); err != nil {
			return "", err
		}
		if p.proof.matches(buf) {
			if !current() {
				return "", ErrBusy
			}
			return p.proof.id, nil
		}
	}
	p.local = nil
	data, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	file, err := Decode(data)
	if err != nil {
		return "", err
	}
	if stampErr == nil {
		p.proof = proveIdentity(data, file.DocumentID)
	}
	if !current() {
		return "", ErrBusy
	}
	if stampErr == nil && p.proof.size != 0 {
		p.local, p.ctime, p.bound = info, ctime, nil
	}
	return file.DocumentID, nil
}

// CheckPresence verifies the bound review ID and access to both files.
// Unlike Check, it needs neither the Markdown nor any target evidence.
func (p *PresenceIdentity) CheckPresence(s *Store, authorized func() bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for range 2 {
		if !authorized() {
			return ErrDenied
		}
		sidecar, err := p.currentReview(s)
		if err == nil {
			err = s.root.CheckFile(s.source, MaxSharedBytes)
		}
		if err == nil {
			err = s.checkRead(sidecar)
		}
		if !s.snapshotChanged(err) {
			return err
		}
	}
	return ErrBusy
}

func (p *PresenceIdentity) currentReview(s *Store) (diskFile, error) {
	if p.bound != nil && p.proof.id == s.id {
		if err := s.ready(); err != nil {
			return diskFile{}, err
		}
		buf := make([]byte, p.proof.size)
		same, err := s.root.ReadUnchanged(s.stem+sidecarSuffix, MaxSharedBytes, *p.bound, buf, p.proof.offset)
		if err != nil {
			return diskFile{}, err
		}
		if same && p.proof.matches(buf) {
			return diskFile{bound: p.bound}, nil
		}
	}
	p.bound = nil
	file, sidecar, err := s.currentReview()
	if err != nil {
		return diskFile{}, err
	}
	p.proof = proveIdentity(sidecar.data, file.DocumentID)
	p.bound, p.local = sidecar.bound, nil
	p.bound.Data = nil
	return sidecar, nil
}
