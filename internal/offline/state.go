package offline

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/review"
)

const (
	checkoutIDPath = ".doct-checkout"
	stateDir       = ".doct-sync"
	statePath      = stateDir + "/state"
	maxHeader      = 1 << 20
	checksumSize   = 2 * sha256.Size
	maxState       = maxHeader + 1 + 2*review.MaxSharedBytes + checksumSize
)

var errCheckout = errors.New("missing, damaged or non-private checkout evidence; restore the complete trusted checkout with directories 0700 and files 0600")

// The document ID is in the validated base review. Neither the absolute hub
// path nor any other stored evidence is ever used to open a destination.
type stateHeader struct {
	Version     int    `json:"version"`
	ID          string `json:"checkout"`
	Hub         string `json:"hub"`
	HubDir      string `json:"hub_dir"`
	SourceBytes int    `json:"source_bytes"`
	Lineage     string `json:"lineage"`
	Deferred    string `json:"deferred,omitempty"`
}

type checkoutState struct {
	stateHeader
	DocumentID, StateDir, Binding string
	Source, Review                []byte
	File                          boundfs.File
	marker                        boundfs.File
	root                          *boundfs.Root
}

func stateDigest(s string) bool {
	return len(s) == checksumSize && strings.Trim(s, "0123456789abcdef") == ""
}

// Store one atomic record: canonical JSON header, newline, raw Markdown and
// projected review, then a fixed-width checksum. No base64 expansion or
// second mutable record to reconcile after an interruption. The checksum
// detects damage, not a forgery by a writer with access to the checkout.
func (h stateHeader) encode(source, shared []byte) ([]byte, error) {
	if len(source) > review.MaxSharedBytes || !utf8.Valid(source) || len(shared) > review.MaxSharedBytes || h.Deferred != "" && !stateDigest(h.Deferred) {
		return nil, errCheckout
	}
	h.SourceBytes = len(source)
	header, err := json.Marshal(h)
	if err != nil || len(header) > maxHeader {
		return nil, errCheckout
	}
	data := make([]byte, 0, len(header)+1+len(source)+len(shared)+checksumSize)
	data = append(data, header...)
	data = append(data, '\n')
	data = append(data, source...)
	data = append(data, shared...)
	sum := sha256.Sum256(data)
	return hex.AppendEncode(data, sum[:]), nil
}

// Next accepts a full hub review only to derive the same shareable state
// as a fresh checkout. Never store the supplied sidecar or its undo history.
func (s *checkoutState) Next(source, hubReview []byte) ([]byte, error) {
	data, _, err := s.project(source, hubReview)
	return data, err
}

func (h stateHeader) project(source, hubReview []byte) ([]byte, []byte, error) {
	shared, lineage, err := review.ProjectForSync(hubReview)
	if err != nil {
		return nil, nil, err
	}
	h.Deferred = ""
	h.Lineage = lineage
	data, err := h.encode(source, shared)
	return data, shared, err
}

func (s *checkoutState) decode() error {
	data := s.File.Data
	if len(data) < checksumSize {
		return errCheckout
	}
	body, checksum := data[:len(data)-checksumSize], data[len(data)-checksumSize:]
	sum := sha256.Sum256(body)
	if string(checksum) != hex.EncodeToString(sum[:]) {
		return errCheckout
	}
	header, content, ok := bytes.Cut(body, []byte{'\n'})
	if !ok || len(header) > maxHeader || json.Unmarshal(header, &s.stateHeader) != nil {
		return errCheckout
	}
	canonical, err := json.Marshal(s.stateHeader)
	if err != nil || !bytes.Equal(header, canonical) || s.Version != 1 || !stateDigest(s.ID) || string(s.marker.Data) != s.ID ||
		s.Deferred != "" && !stateDigest(s.Deferred) || s.SourceBytes < 0 || s.SourceBytes > review.MaxSharedBytes || s.SourceBytes > len(content) {
		return errCheckout
	}
	s.Source = content[:s.SourceBytes:s.SourceBytes]
	s.Review = content[s.SourceBytes:len(content):len(content)]
	if !utf8.Valid(s.Source) || len(s.Review) > review.MaxSharedBytes {
		return errCheckout
	}
	base, err := review.ValidateSyncBase(s.Review, s.Lineage)
	if err != nil || base.ValidateSource(s.Hub, s.Source) != nil {
		return errCheckout
	}
	s.DocumentID = base.DocumentID
	// A deferred plan must still match after its own reminder is saved.
	// Bind the immutable seal and directory to this visit, not to the
	// original travel path. Include every other byte of the common state.
	if s.Deferred != "" {
		h := s.stateHeader
		h.Deferred = ""
		header, err = json.Marshal(h)
		if err != nil {
			return errCheckout
		}
	}
	binding := sha256.New()
	// Plans, unlike recovery receipts, must detect even a change to the
	// seal's permissions that was undone before the next command.
	fmt.Fprintf(binding, "%s:%s:", s.marker.Fingerprint(), s.StateDir)
	binding.Write(header)
	binding.Write(content)
	s.Binding = hex.EncodeToString(binding.Sum(nil))
	return nil
}

func checkoutDir(root *boundfs.Root) (string, error) {
	dir, id, err := root.OpenDir(stateDir)
	if err != nil {
		return "", errCheckout
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || info.Mode() != os.ModeDir|0700 || boundfs.CheckOwner(info) != nil || boundfs.CheckWritableDir(dir) != nil {
		return "", errCheckout
	}
	return id, nil
}

func checkoutFile(root *boundfs.Root, name string, limit int64) (boundfs.File, error) {
	f, err := root.Read(name, limit)
	if err != nil || f.Info.Mode() != 0600 || boundfs.CheckOwner(f.Info) != nil || f.CheckWritable() != nil {
		return boundfs.File{}, errCheckout
	}
	return f, nil
}

func loadState(work, hub *pair) (*checkoutState, error) {
	s := &checkoutState{root: work.Root}
	var err error
	s.StateDir, err = checkoutDir(s.root)
	if err != nil {
		return nil, err
	}
	s.marker, err = checkoutFile(s.root, checkoutIDPath, checksumSize)
	if err != nil {
		return nil, err
	}
	s.File, err = checkoutFile(s.root, statePath, maxState)
	if err != nil {
		return nil, err
	}
	if err := s.decode(); err != nil {
		return nil, err
	}
	if s.Hub != hub.Path || s.HubDir != hub.ParentID || s.DocumentID != hub.DocumentID || work.DocumentID != s.DocumentID || work.Name != hub.Name {
		return nil, errors.New("checkout does not match this working file and original hub; restore the original paths, directory and review")
	}
	return s, nil
}

func (s *checkoutState) Check() error {
	id, err := checkoutDir(s.root)
	if err != nil || id != s.StateDir || s.marker.Check() != nil || s.File.Check() != nil || s.marker.CheckWritable() != nil || s.File.CheckWritable() != nil {
		return errCheckout
	}
	return nil
}

func deferState(work, hub *pair, s *checkoutState, plan string) error {
	check := func() error {
		if err := s.Check(); err != nil {
			return err
		}
		if err := work.finalCheck(); err != nil {
			return err
		}
		if err := hub.finalCheck(); err != nil {
			return err
		}
		if err := work.Root.Absent(journalPath); err != nil {
			return ErrPending
		}
		return nil
	}
	if s.Deferred == plan {
		return check()
	}
	h := s.stateHeader
	h.Deferred = plan
	data, err := h.encode(s.Source, s.Review)
	if err != nil {
		return err
	}
	stage, err := work.Root.Stage(statePath, data, 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	_, err = stage.PublishChecked(&s.File, check)
	return err
}
