package preferences

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
)

// ErrUnlock deliberately doesn't say which part of the binding was wrong,
// or even whether the profile contains a draft for this reviewer.
var ErrUnlock = errors.New("cannot unlock review draft")

// ErrUnlockPass is the comparison pass equivalent of ErrUnlock.
var ErrUnlockPass = errors.New("cannot restore comparison pass")

// ErrRecoveryUncertain means the checkpoint may already be visible, but
// publication or durability could not be confirmed. Keep the recovery handle.
var ErrRecoveryUncertain = errors.New("recovery checkpoint durability uncertain")

const (
	codeBytes       = 32
	generationBytes = 4
)

// A namespace keys, names and locks its records apart from every other
// kind. A code derives a different key and file in each, so no code opens
// more than one kind of record.
type recoveryKind struct {
	format, dir, noun string
	unlock            error
}

var (
	reviewDrafts     = recoveryKind{"doct terminal recovery v1", "recovery", "review draft", ErrUnlock}
	comparisonPasses = recoveryKind{"doct comparison pass v1", "passes", "comparison pass", ErrUnlockPass}
)

// Recovery is one terminal's handle to one private presentation draft.
// The caller serializes saves and encodes and validates the full UI state,
// including the listener binding and any frozen operation. Unlike an ordinary
// Draft, a conflict must never fork or revive the saved work.
type Recovery struct {
	kind              *recoveryKind
	box               cipher.AEAD
	name              string
	scope             [sha256.Size]byte
	home, fingerprint string
	generation        uint32
}

// ProtectReview generates the code before writing anything. The reviewer can
// keep it separately or cancel enrollment before the first explicit Save.
func ProtectReview(reviewID, documentID, author string) (*Recovery, string, error) {
	if validate(reviewID) != nil {
		return nil, "", unsupportedOr(ErrUnlock)
	}
	return protect(&reviewDrafts, reviewID, documentID, author)
}

// ProtectPass enrolls one live comparison pass, bound to the exact reviewer
// and document and to the presentation review ID, which is empty outside a
// presentation. It shares no key, file or directory with review drafts.
func ProtectPass(documentID, reviewID, author string) (*Recovery, string, error) {
	return protect(&comparisonPasses, reviewID, documentID, author)
}

func unsupportedOr(err error) error {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return errors.ErrUnsupported
	}
	return err
}

func protect(kind *recoveryKind, reviewID, documentID, author string) (*Recovery, string, error) {
	var seed [codeBytes]byte
	rand.Read(seed[:])
	r, err := newRecovery(kind, reviewID, documentID, author, seed[:])
	if err != nil {
		return nil, "", err
	}
	return r, base64.RawURLEncoding.EncodeToString(seed[:]), nil
}

func newRecovery(kind *recoveryKind, reviewID, documentID, author string, seed []byte) (*Recovery, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil, errors.ErrUnsupported
	}
	if !utf8.ValidString(reviewID) || validate(documentID) != nil || validate(author) != nil || len(author) > 4096 {
		return nil, kind.unlock
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	// Don't let Join erase a link followed by /.. before the checked walk.
	config = strings.TrimRight(config, "/")
	if !filepath.IsAbs(config) || filepath.Clean(config) != config || !utf8.ValidString(config) {
		return nil, errors.New("expected an absolute user configuration directory without dot components")
	}
	if err := boundfs.OutsideStorage(config); err != nil {
		return nil, err
	}

	// Derive independent key and opaque draft ID from the reviewer-held
	// secret. Locating a draft needs no index of names or review identities.
	format := kind.format
	material, err := hkdf.Key(sha256.New, seed, nil, format, 64)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(material[:32])
	if err != nil {
		return nil, err
	}
	box, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	r := &Recovery{kind: kind, box: box, name: filepath.Join(config[1:], "doct", kind.dir, hex.EncodeToString(material[32:]))}
	h := sha256.New()
	for _, field := range []string{format, r.name, reviewID, documentID, author} {
		fmt.Fprintf(h, "%d:%s", len(field), field)
	}
	h.Sum(r.scope[:0])
	return r, nil
}

// The generation prefix is authenticated, not trusted. The AEAD prepends
// a fresh 96-bit nonce to the ciphertext and appends its authentication tag.
func (r *Recovery) aad(generation uint32) []byte {
	return fmt.Appendf(nil, "%x:%s:%d", r.scope, r.home, generation)
}

// UnlockReview authenticates one complete checkpoint without creating or
// changing storage. It does not authorize adopting the saved live listener.
func UnlockReview(reviewID, documentID, author, code string) (*Recovery, []byte, error) {
	if validate(reviewID) != nil {
		return nil, nil, unsupportedOr(ErrUnlock)
	}
	return unlock(&reviewDrafts, reviewID, documentID, author, code)
}

// UnlockPass authenticates one saved comparison pass under the exact binding
// it was saved with. It never reads or changes review drafts.
func UnlockPass(documentID, reviewID, author, code string) (*Recovery, []byte, error) {
	return unlock(&comparisonPasses, reviewID, documentID, author, code)
}

func unlock(kind *recoveryKind, reviewID, documentID, author, code string) (*Recovery, []byte, error) {
	if len(code) != base64.RawURLEncoding.EncodedLen(codeBytes) {
		return nil, nil, kind.unlock
	}
	seed, err := base64.RawURLEncoding.Strict().DecodeString(code)
	if err != nil || len(seed) != codeBytes {
		return nil, nil, kind.unlock
	}
	r, err := newRecovery(kind, reviewID, documentID, author, seed)
	if err != nil {
		return nil, nil, err
	}
	var data []byte
	err = r.locked(false, func(root *boundfs.Root) error {
		file, err := r.read(root)
		if err != nil {
			return err
		}
		if len(file.Data) < generationBytes || binary.BigEndian.Uint32(file.Data) == 0 {
			return kind.unlock
		}
		r.generation = binary.BigEndian.Uint32(file.Data)
		data, err = r.box.Open(nil, nil, file.Data[generationBytes:], r.aad(r.generation))
		if err != nil {
			return kind.unlock
		}
		r.fingerprint = file.Fingerprint()
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		err = kind.unlock
	}
	if err != nil {
		return nil, nil, err
	}
	return r, data, nil
}

// Save publishes only over the exact checkpoint last unlocked or saved.
// A generation fits the per-key message limit for random-nonce GCM.
func (r *Recovery) Save(data []byte) error {
	if len(data) > maxRecord {
		return errors.New(r.kind.noun + " exceeds 8 MiB")
	}
	if r.generation == math.MaxUint32 {
		return errors.New(r.kind.noun + " save limit reached")
	}
	return r.locked(r.generation == 0, func(root *boundfs.Root) error {
		var old *boundfs.File
		if r.generation != 0 {
			file, err := r.current(root)
			if err != nil {
				return err
			}
			old = &file
		}
		next := r.generation + 1
		frame := make([]byte, generationBytes, generationBytes+len(data)+r.box.Overhead())
		binary.BigEndian.PutUint32(frame, next)
		frame = r.box.Seal(frame, nil, data, r.aad(next))
		stage, err := root.Stage(r.name, frame, 0600)
		if err != nil {
			return err
		}
		defer stage.Discard()
		file, err := stage.PublishChecked(old, func() error { return r.checkDir(root, false) })
		return r.saveResult(next, file, err)
	})
}

func (r *Recovery) saveResult(next uint32, file boundfs.File, err error) error {
	if file.Info != nil {
		// Rename committed, even if the directory sync or recheck failed.
		// Future saves and discard must compare against the new generation.
		r.generation, r.fingerprint = next, file.Fingerprint()
	}
	if err != nil && (file.Info != nil || errors.Is(err, boundfs.ErrRenameUncertain)) {
		return errors.Join(ErrRecoveryUncertain, err)
	}
	if errors.Is(err, os.ErrExist) {
		return ErrDraftChanged
	}
	return err
}

// Discard removes only the matching generation, including on receipt cleanup.
func (r *Recovery) Discard() error {
	return r.locked(false, func(root *boundfs.Root) error {
		file, err := r.current(root)
		if err != nil {
			return err
		}
		if err := r.checkDir(root, false); err != nil {
			return err
		}
		return file.Remove()
	})
}

func (r *Recovery) read(root *boundfs.Root) (boundfs.File, error) {
	file, info, err := root.ReadOrStat(r.name, int64(maxRecord+generationBytes+r.box.Overhead()))
	if err != nil {
		return boundfs.File{}, err
	}
	if info.Mode() != 0600 || boundfs.CheckOwner(info) != nil {
		return boundfs.File{}, errors.New("review recovery requires a private file owned by this user (chmod 600)")
	}
	if file.Info == nil {
		return boundfs.File{}, r.kind.unlock
	}
	return file, nil
}

func (r *Recovery) current(root *boundfs.Root) (boundfs.File, error) {
	file, err := r.read(root)
	if errors.Is(err, os.ErrNotExist) || err == nil && file.Fingerprint() != r.fingerprint {
		return boundfs.File{}, ErrDraftChanged
	}
	return file, err
}

func (r *Recovery) locked(create bool, action func(*boundfs.Root) error) error {
	root, err := boundfs.Open("/")
	if err != nil {
		return err
	}
	defer root.Close()
	if err := r.checkDir(root, create); err != nil {
		return err
	}
	// The terminal checkpoints synchronously. Don't hang the editor if an
	// unrelated process holds the directory lock indefinitely.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	unlock, err := root.LockContext(ctx, filepath.Dir(r.name))
	if err != nil {
		return err
	}
	defer unlock()
	if err := r.checkDir(root, false); err != nil {
		return err
	}
	return action(root)
}

// Use the registry's trust boundary for shared config parents, but a
// dedicated owner-only directory, never the registry or ordinary drafts.
// Check permissions as well as boundfs pins: a chmod doesn't change identity.
func (r *Recovery) checkDir(root *boundfs.Root, create bool) error {
	profile := filepath.Dir(r.name)
	doct := filepath.Dir(profile)
	var home string
	for _, name := range []string{filepath.Dir(doct), doct, profile} {
		if create {
			if err := root.Dir(name, true); err != nil {
				return err
			}
		}
		dir, id, err := root.OpenDir(name)
		if err != nil {
			return err
		}
		info, err := dir.Stat()
		dir.Close()
		if err != nil {
			return err
		}
		if boundfs.CheckOwner(info) != nil || info.Mode().Perm()&0522 != 0500 || name == profile && info.Mode() != os.ModeDir|0700 {
			return errors.New("review recovery requires trusted user-owned config parents and a private directory (chmod 700)")
		}
		home += "/" + id
	}
	if r.home != "" && r.home != home {
		return ErrDraftChanged
	}
	r.home = home
	return nil
}
