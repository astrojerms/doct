// Package pathcheck validates portable names for sharing and workspaces.
package pathcheck

import (
	"fmt"
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
)

const (
	Sidecar      = ".doct.json"
	Journal      = ".doct.txn"
	Workspace    = "doct.workspace.json"
	maxNameBytes = 1024
)

// Reserved reports whether name has a review or recovery suffix.
func Reserved(name string) bool {
	// Both suffixes start at the penultimate dot. Equivalent runes can
	// occupy different numbers of bytes (e.g. s and ſ).
	last := strings.LastIndexByte(name, '.')
	if last <= 0 {
		return false
	}
	start := strings.LastIndexByte(name[:last], '.')
	return start >= 0 && (strings.EqualFold(name[start:], Sidecar) || strings.EqualFold(name[start:], Journal))
}

func checkoutPart(name string) bool {
	return strings.EqualFold(name, ".doct-sync") || strings.EqualFold(name, ".doct-checkout")
}

// CheckoutPath excludes private checkout evidence from editable archives,
// including retained publication stages (.doct-<crypto/rand.Text>/data).
func CheckoutPath(name string) bool {
	var parent string
	for part := range strings.SplitSeq(name, "/") {
		if checkoutPart(part) {
			return true
		}
		const prefix = ".doct-"
		if strings.EqualFold(part, "data") && len(parent) >= len(prefix)+26 &&
			strings.EqualFold(parent[:len(prefix)], prefix) &&
			strings.Trim(parent[len(prefix):], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ234567") == "" {
			return true
		}
		parent = part
	}
	return false
}

// PrivateImage detects private storage even in the document's parent path
// and even if the host has changed its configuration root.
func PrivateImage(name string) bool {
	return CheckoutPath(name) || boundfs.OutsideHistory(name) != nil || privateImage(name, false)
}

// PrivateCheckpointImage applies the exclusions in force when checkpoints
// first shipped. A stored image may predate doct/rounds and doct/passes;
// its name identifies bytes in the ledger, never a file to open.
func PrivateCheckpointImage(name string) bool {
	return CheckoutPath(name) || privateImage(name, true)
}

func privateImage(name string, checkpoint bool) bool {
	var previous string
	for part := range strings.SplitSeq(name, "/") {
		if strings.EqualFold(part, ".doct") || strings.HasPrefix(part, ".doct-") ||
			strings.EqualFold(part, Workspace) || Reserved(part) ||
			strings.EqualFold(previous, "doct") && (strings.EqualFold(part, "sessions") ||
				checkpoint && strings.EqualFold(part, "revisions")) {
			return true
		}
		previous = part
	}
	return false
}

// Keep names unambiguous even when carried to a different operating system.
func componentOK(s string) bool {
	if len(s) > 255 || strings.ContainsAny(s, `\:*?"<>|`) || strings.HasSuffix(s, ".") || strings.HasSuffix(s, " ") || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return false
	}
	base, _, _ := strings.Cut(s, ".")
	base = strings.ToUpper(strings.TrimRight(base, " "))
	switch base {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$":
		return false
	}
	if strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT") {
		digit, n := utf8.DecodeRuneInString(base[3:])
		return n != len(base)-3 || !strings.ContainsRune("123456789¹²³", digit)
	}
	return true
}

// Fold uses the lowest rune in each simple case-fold class (as in EqualFold).
func Fold(name string) string {
	return strings.Map(func(r rune) rune {
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < r {
				return next
			}
		}
		return r
	}, name)
}

// Paths records the spelling and kind of each portable path prefix. A file
// cannot double as a directory, including on case-insensitive volumes.
type Paths map[string]string

// Image applies the same portable restrictions to a reference in Markdown
// and an explicit grant. Only the latter has a set for checking collisions.
func (seen Paths) Image(name string, key func(string) string) bool {
	return len(name) <= maxNameBytes && !strings.ContainsAny(name, "#%") &&
		!strings.HasPrefix(name, ".") && !strings.Contains(name, "/.") &&
		// A stored target can predate reserved revision storage. Reject
		// access to it on admission, not its identity in an existing review.
		!privateImage(name, false) && seen.Check(name, key, false) == nil
}

// Check validates a portable name. A non-nil set also checks and records
// collisions under key. Only a declared review may use a reserved suffix.
func (seen Paths) Check(name string, key func(string) string, review bool) error {
	if len(name) > maxNameBytes || !fs.ValidPath(name) || name == "." || strings.Count(name, "/") >= 32 {
		return fmt.Errorf("unsafe portable path %q", name)
	}
	for pos := 0; pos < len(name); {
		part, _, dir := strings.Cut(name[pos:], "/")
		if !componentOK(part) || (Reserved(part) && !review) {
			return fmt.Errorf("unsafe or reserved portable path %q", name)
		}
		pos += len(part)
		prefix := name[:pos]
		if dir {
			pos++
		}
		if seen != nil {
			k := key(prefix)
			if previous, ok := seen[k]; ok && (!dir || previous != name[:pos]) {
				return fmt.Errorf("duplicate or conflicting paths %q and %q", previous, name)
			}
			seen[k] = name[:pos]
		}
	}
	return nil
}
