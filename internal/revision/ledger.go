package revision

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/portable"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/strictjson"
)

const (
	maxEntries = 256
	maxPayload = 256 << 20
	maxIndex   = 16 << 20
)

var (
	errLedger      = errors.New("unsafe, changed or damaged private revision history; check the original storage and its permissions before continuing")
	errCapacity    = errors.New("revision history limit (256 entries or 256 MiB); preserve wanted copies and move the inactive history directory aside before starting again")
	errInterrupted = errors.New("revision publication interrupted; inspect doct history and compare the last entry with current; preserve wanted copies and move the inactive history directory aside before writing again")
)

type ledger struct {
	binding
	directory   string
	entries     []Entry
	interrupted bool
	index       ledgerIndex
	dirty       bool
}

// One immutable file per observation: Markdown, then original images in
// evidence order. Keep sizes and change stamps in the checksummed inventory
// so listing history doesn't decode or read hundreds of MiB of images.
type record struct {
	Entry
	Size    int    `json:"size"`
	Lengths []int  `json:"lengths"`
	Stamp   string `json:"stamp"`
}

type ledgerIndex struct {
	Version int      `json:"version"`
	Binding binding  `json:"binding"`
	Home    string   `json:"home"`
	Records []record `json:"records"`
	// Reserve both possible payload names in advance. A crash while writing
	// one cannot turn an arbitrary extra file into a valid staging artifact.
	Next [2]string `json:"next"`
}

func ledgerPath(b binding) (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	config = strings.TrimRight(config, "/")
	if !filepath.IsAbs(config) || filepath.Clean(config) != config || !utf8.ValidString(config) {
		return "", errors.New("expected an absolute user configuration directory without dot components")
	}
	key, _ := json.Marshal(b)
	h := sha256.Sum256(key)
	return filepath.Join(config, "doct", "revisions", hex.EncodeToString(h[:])), nil
}

func reserveIDs() [2]string {
	var b [32]byte
	rand.Read(b[:])
	return [2]string{hex.EncodeToString(b[:16]), hex.EncodeToString(b[16:])}
}

func lowerHex(s string, n int) bool {
	return len(s) == n && strings.Trim(s, "0123456789abcdef") == ""
}

func (r record) bytes() int {
	n := r.Size
	for _, v := range r.Lengths {
		n += v
	}
	return n
}

func replacement(kind string) bool {
	return kind == "edit" || kind == "restore" || kind == "sync"
}

func (idx ledgerIndex) validate(b binding, home string) error {
	if idx.Version != 1 || idx.Home != home || idx.Binding != b || idx.Records == nil {
		return errLedger
	}
	if len(idx.Records) > maxEntries {
		return errCapacity
	}
	seen := make(map[string]string, len(idx.Records))
	total := 0
	for i, r := range idx.Records {
		created, err := time.Parse(time.RFC3339Nano, r.CreatedAt)
		if err != nil || created.UTC().Format(time.RFC3339Nano) != r.CreatedAt || !lowerHex(r.ID, 32) || seen[r.ID] != "" ||
			!strings.HasPrefix(r.Revision, "sha256:") || !lowerHex(r.Revision[7:], 64) || r.Stamp == "" ||
			r.Size < 0 || r.Size > review.MaxSharedBytes || r.Images == nil || !validImages(b.Path, r.Images) || len(r.Images) != len(r.Lengths) {
			return errLedger
		}
		remaining := portable.MaxImageBytes
		for _, n := range r.Lengths {
			if n <= 0 || n > asset.MaxBytes || n > remaining {
				return errLedger
			}
			remaining -= n
		}
		total += r.bytes()
		if total > maxPayload {
			return errCapacity
		}
		if r.Kind != "restore" && r.RestoredFrom != "" {
			return errLedger
		}
		switch r.Kind {
		case "checkpoint":
		case "before":
			if i+1 == len(idx.Records) || !replacement(idx.Records[i+1].Kind) {
				return errLedger
			}
		case "edit", "restore", "sync":
			if r.Kind == "sync" && (len(r.Images) != 0 || i > 0 && len(idx.Records[i-1].Images) != 0) {
				return errLedger
			}
			if i == 0 || idx.Records[i-1].Revision == r.Revision || r.Kind == "restore" && seen[r.RestoredFrom] != r.Revision {
				return errLedger
			}
		default:
			return errLedger
		}
		seen[r.ID] = r.Revision
	}
	for _, id := range idx.Next {
		if !lowerHex(id, 32) || seen[id] != "" || idx.Next[0] == idx.Next[1] {
			return errLedger
		}
	}
	return nil
}

// The checksum covers the binding, ordered metadata, lengths and reserved
// names. It detects corruption, not forgery by a user controlling the store.
func (idx ledgerIndex) encode() ([]byte, error) {
	data, err := json.Marshal(idx)
	if err != nil || len(data)+sha256.Size > maxIndex {
		return nil, errors.New("revision history metadata limit exceeded")
	}
	h := sha256.Sum256(data)
	return append(data, h[:]...), nil
}

func decodeIndex(data []byte, b binding, home string) (ledgerIndex, error) {
	var idx ledgerIndex
	if len(data) < sha256.Size {
		return idx, errLedger
	}
	body := data[:len(data)-sha256.Size]
	if sha256.Sum256(body) != [sha256.Size]byte(data[len(body):]) || strictjson.Decode(body, &idx, nil) != nil {
		return idx, errLedger
	}
	return idx, idx.validate(b, home)
}

func observation(id, kind, from string, s snapshot) record {
	e := Entry{ID: id, Kind: kind, RestoredFrom: from, CreatedAt: time.Now().UTC().Format(time.RFC3339Nano), Revision: sourceRevision(s.Markdown), Images: s.Media.Images}
	if e.Images == nil {
		e.Images = []Image{}
	}
	r := record{Entry: e, Size: len(s.Markdown), Lengths: make([]int, len(s.Media.Originals))}
	for i, data := range s.Media.Originals {
		r.Lengths[i] = len(data)
	}
	return r
}

func (r record) unpack(path string, data []byte) (snapshot, error) {
	if len(data) != r.bytes() {
		return snapshot{}, errLedger
	}
	text := data[:r.Size:r.Size]
	if validateSource(text) != nil || sourceRevision(text) != r.Revision {
		return snapshot{}, errLedger
	}
	originals := make([][]byte, len(r.Lengths))
	off := r.Size
	for i, n := range r.Lengths {
		originals[i] = data[off : off+n : off+n]
		off += n
	}
	m, err := verifyMedia(path, text, r.Images, originals)
	if err != nil {
		return snapshot{}, errLedger
	}
	return snapshot{Markdown: text, Media: m}, nil
}

// plan reserves capacity for both observations before staging either. Never
// let an identical Markdown digest hide an intervening image-only change.
func (l *ledger) plan(before *snapshot, after snapshot, from string) ([]record, []snapshot, error) {
	if l.interrupted {
		return nil, nil, errInterrupted
	}
	if l.dirty {
		return nil, nil, errors.New("incomplete private revision staging; inspect history and move the inactive directory aside before writing again")
	}
	var added []record
	var sources []snapshot
	kind := "checkpoint"
	if before != nil {
		kind = "edit"
		if from != "" {
			kind = "restore"
		}
		r := observation(l.index.Next[0], "before", "", *before)
		n := len(l.entries)
		if n == 0 || l.entries[n-1].Revision != r.Revision || !slices.Equal(l.entries[n-1].Images, r.Images) {
			added = append(added, r)
			sources = append(sources, *before)
		} else if _, _, err := l.get(l.entries[n-1].ID); err != nil {
			// This existing entry is about to become the sole recovery copy.
			return nil, nil, err
		}
	}
	added = append(added, observation(l.index.Next[len(added)], kind, from, after))
	sources = append(sources, after)
	total := 0
	for _, r := range l.index.Records {
		total += r.bytes()
	}
	for _, r := range added {
		total += r.bytes()
	}
	if total > maxPayload || len(l.entries)+len(added) > maxEntries {
		return nil, nil, errCapacity
	}
	return added, sources, nil
}
