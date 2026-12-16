package review

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// ProjectForSync returns the canonical editable checkout review and its
// non-content lineage. Never use these bytes to replace hub recovery data.
func ProjectForSync(hub []byte) ([]byte, string, error) {
	f, err := DecodeShared(hub)
	if err != nil {
		return nil, "", err
	}
	shared := f.SharingCopy()
	data, err := encodeSync(&shared)
	if err != nil {
		return nil, "", err
	}
	return data, syncLineage(&f, &shared), nil
}

func encodeSync(f *File) ([]byte, error) {
	data, err := encodeReview(f)
	if err != nil {
		return nil, errors.New("inconsistent discussion identities or history in sync result")
	}
	if err := checkSharedLimits(data); err != nil {
		return nil, err
	}
	return data, nil
}

// Distinguish actual archive actions from synthetic ones introduced by
// SharingCopy. Only the latter can still be undone on the original hub.
// One flag per terminal archive action, in history index order. Hidden
// discussions lose ownership tags when shared. Commit to the original tags
// as a group so a later hub undo can't silently change protected authorship.
// Each digest requires a thread, history, two actions and a retired child,
// keeping even the worst case under 512 KiB at MaxSharedRecords.
func syncLineage(hub, shared *File) string {
	var out strings.Builder
	for _, h := range shared.History {
		if h.last().Op != "archive" {
			continue
		}
		if hub.history(h.Target).last().ID == h.last().ID {
			out.WriteByte('a')
			continue
		}
		out.WriteByte('s')
		if len(h.Retired) != 0 {
			out.WriteString(hiddenOwners(hub, h.Retired))
		}
	}
	return out.String()
}

func hiddenOwners(f *File, records []retired) string {
	sum := sha256.New()
	enc := json.NewEncoder(sum)
	for _, child := range records {
		if child.Decision == "" {
			_ = enc.Encode([2]string{child.ID, f.history(child.ID).Owner})
		}
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// ValidateSyncBase checks both the shareable representation and its
// non-content lineage before trusting a private checkout's common state.
func ValidateSyncBase(base []byte, lineage string) (File, error) {
	f, err := DecodeShared(base)
	if err != nil {
		return File{}, err
	}
	if _, _, err := syncAncestor(&f, base, lineage); err != nil {
		return File{}, err
	}
	return f, nil
}

// Restore only the lengths of hub action chains, not any recovery payloads.
// The result is evidence for ancestry checks, never a writable review.
func syncAncestor(f *File, data []byte, lineage string) (File, map[string]string, error) {
	invalid := errors.New("invalid common discussion or archive lineage")
	for _, h := range f.History {
		if h.Saved != nil || h.last().Op == "unhighlight" {
			return File{}, nil, invalid
		}
		for _, s := range h.Steps {
			if s.Prior != nil {
				return File{}, nil, invalid
			}
		}
	}
	projection, err := encodeReview(f)
	if err != nil || !bytes.Equal(data, projection) {
		return File{}, nil, invalid
	}
	root := *f
	if len(lineage) != 0 {
		root.History = slices.Clone(f.History)
	}
	recoverable := make(map[string]string)
	for i := range root.History {
		h := &root.History[i]
		last := h.last()
		if last.Op != "archive" {
			continue
		}
		if len(lineage) == 0 || lineage[0] != 'a' && lineage[0] != 's' {
			return File{}, nil, invalid
		}
		flag := lineage[0]
		lineage = lineage[1:]
		if flag == 'a' {
			continue
		}
		h.Steps = h.Steps[:len(h.Steps)-1]
		if last.Snapshot != "" {
			var owners string
			if len(h.Retired) != 0 {
				if len(lineage) < 64 || strings.Trim(lineage[:64], "0123456789abcdef") != "" {
					return File{}, nil, invalid
				}
				owners, lineage = lineage[:64], lineage[64:]
			}
			recoverable[h.Target] = owners
		}
	}
	if len(lineage) != 0 {
		return File{}, nil, invalid
	}
	return root, recoverable, nil
}
