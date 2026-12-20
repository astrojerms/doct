package preferences

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/dirlock"
	"github.com/astrojerms/doct/internal/strictjson"
)

// Terminal is the private, local/open profile for one reviewer and review.
// The directory name carries the binding, not a basename, quote or timestamp.
type Terminal struct {
	dir, scope string
}

func OpenTerminal(target, instance, document, author string) (*Terminal, error) {
	root, err := preferencePath("terminal")
	if err != nil {
		return nil, err
	}
	// The session client has already validated remote root URLs. Local
	// sidecars are siblings of the named file, not of a symlink destination.
	// Bind both locations, resolving '..' only after following symlinks.
	location, source := strings.TrimSuffix(target, "/"), ""
	if instance == "" {
		if !filepath.IsAbs(target) {
			cwd, err := os.Getwd()
			if err != nil {
				return nil, err
			}
			target = cwd + string(filepath.Separator) + target
		}
		source, err = filepath.EvalSymlinks(target)
		if err != nil {
			return nil, err
		}
		dir, base := filepath.Split(target)
		parent, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, err
		}
		location = filepath.Join(parent, base)
	}
	return terminalProfile(root, location, source, instance, document, author), nil
}

func terminalProfile(root string, binding ...string) *Terminal {
	// Length prefixes also distinguish paths containing invalid UTF-8.
	h := sha256.New()
	for _, s := range binding {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	scope := fmt.Sprintf("%x", h.Sum(nil))
	return &Terminal{filepath.Join(root, scope), scope}
}

func (s *Terminal) checkDir(create bool) error {
	root := filepath.Dir(s.dir)
	for _, dir := range []string{filepath.Dir(root), root, s.dir} {
		if create {
			if err := os.MkdirAll(dir, 0700); err != nil {
				return err
			}
		}
		info, err := os.Lstat(dir)
		if err != nil {
			return err
		}
		if !info.IsDir() || runtime.GOOS != "windows" && (info.Mode().Perm()&0022 != 0 || dir != filepath.Dir(root) && info.Mode().Perm()&0077 != 0) {
			return errors.New("unsafe terminal profile directory")
		}
	}
	return nil
}

// Publish a complete record in the checked profile directory.
func (s *Terminal) write(name string, data []byte) error {
	_, err := s.publish(name, data, nil)
	return err
}

func (s *Terminal) publish(name string, data []byte, claim func() bool) (bool, error) {
	if len(data) > maxRecord {
		return false, errors.New("terminal record too large")
	}
	f, err := os.CreateTemp(s.dir, ".writing-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return false, err
	}
	// Nothing irreversible has happened. A waiting writer can still be
	// fenced while taking the directory lock or preparing the replacement.
	if claim != nil && !claim() {
		return false, nil
	}
	if err := os.Rename(f.Name(), filepath.Join(s.dir, name)); err != nil {
		return false, err
	}
	return true, nil
}

const maxRecord = 8 << 20

func (s *Terminal) read(name string) ([]byte, error) {
	path := filepath.Join(s.dir, name)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxRecord || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		return nil, errors.New("unsafe terminal record")
	}
	return os.ReadFile(path)
}

// Draft contains text and evidence only. No cached operation, authority or
// request is trusted on restore. Store only one selector: a thread for a
// reply, a semantic target, or a range. Older clients reject unknown fields.
type Draft struct {
	Key         string          `json:"key"`
	Scope       string          `json:"scope"`
	Revision    string          `json:"revision"`
	Thread      string          `json:"thread,omitempty"`
	Target      artifact.Target `json:"target,omitzero"`
	Start       *int            `json:"start,omitempty"`
	Quote       string          `json:"quote,omitempty"`
	Body        string          `json:"body"`
	Unconfirmed bool            `json:"unconfirmed,omitempty"`

	// Distinguish edits even when the text returns to an earlier value.
	// The digest binds the entire last checkpoint, not just this counter.
	Generation uint64 `json:"generation,omitempty"`
	digest     [sha256.Size]byte
}

// current compares the last checkpoint we read or wrote, under the
// directory lock. A missing file also means we've lost ownership.
func (s *Terminal) current(d *Draft) (bool, error) {
	if !validKey(d.Key) || d.Scope != s.scope {
		return false, errors.New("wrong draft profile")
	}
	data, err := s.read("draft-" + d.Key)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return sha256.Sum256(data) == d.digest, nil
}

func (s *Terminal) lockDrafts(create bool) (*os.File, error) {
	if err := s.checkDir(create); err != nil {
		return nil, err
	}
	return dirlock.Lock(s.dir)
}

// SaveDraft forks instead of overwriting another terminal's checkpoint.
func (s *Terminal) SaveDraft(d *Draft) error {
	_, err := s.saveDraft(d, false, nil)
	return err
}

// MarkDraftSending validates the exact checkpoint and calls claim under the
// draft lock just before publishing its Unconfirmed replacement. If claim
// declines, it returns false without changing the checkpoint. A changed or
// discarded record is never forked or recreated.
func (s *Terminal) MarkDraftSending(d *Draft, claim func() bool) (bool, error) {
	return s.saveDraft(d, true, claim)
}

func (s *Terminal) saveDraft(d *Draft, exact bool, claim func() bool) (bool, error) {
	lock, err := s.lockDrafts(!exact)
	if err != nil {
		if exact && errors.Is(err, os.ErrNotExist) {
			return false, ErrDraftChanged
		}
		return false, err
	}
	defer lock.Close()

	next := *d
	if exact || d.Key != "" {
		current, err := s.current(d)
		if err != nil {
			return false, err
		}
		if !current {
			if exact {
				return false, ErrDraftChanged
			}
			next.Key = ""
		}
	}
	if next.Key == "" {
		next.Key, next.Scope = rand.Text(), s.scope
	}
	next.Unconfirmed = exact || next.Unconfirmed
	next.Generation++
	data, err := json.Marshal(&next)
	if err != nil {
		return false, err
	}
	published, err := s.publish("draft-"+next.Key, data, claim)
	if !published {
		return false, err
	}
	next.digest = sha256.Sum256(data)
	*d = next
	return true, nil
}

func validKey(key string) bool {
	return key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") == ""
}

// ErrDraftChanged means another terminal updated or removed the draft.
var ErrDraftChanged = errors.New("draft changed")

func (s *Terminal) Discard(d Draft) error {
	lock, err := s.lockDrafts(false)
	if err != nil {
		return err
	}
	defer lock.Close()

	current, err := s.current(&d)
	if err != nil {
		return err
	}
	if !current {
		return ErrDraftChanged
	}
	return os.Remove(filepath.Join(s.dir, "draft-"+d.Key))
}

type visit struct {
	Thread   string          `json:"thread"`
	Messages map[string]bool `json:"messages"`
}

func visitName(thread string) string {
	return fmt.Sprintf("visit-%x", sha256.Sum256([]byte(thread)))
}

func (s *Terminal) Visit(thread string, messages map[string]bool) error {
	if err := s.checkDir(true); err != nil {
		return err
	}
	data, err := json.Marshal(visit{thread, messages})
	if err != nil {
		return err
	}
	return s.write(visitName(thread), data)
}

// Load skips individual malformed records without hiding other work.
func (s *Terminal) Load(visits map[string]map[string]bool) ([]Draft, error) {
	if err := s.checkDir(false); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	var drafts []Draft
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, "draft-") && (visits == nil || !strings.HasPrefix(name, "visit-")) {
			continue
		}
		data, err := s.read(name)
		if err != nil {
			continue
		}
		if strings.HasPrefix(name, "draft-") {
			var d Draft
			if strictjson.Decode(data, &d, nil) == nil && d.Scope == s.scope && validKey(d.Key) && name == "draft-"+d.Key && d.Body != "" {
				d.digest = sha256.Sum256(data)
				drafts = append(drafts, d)
			}
		} else {
			var v visit
			if json.Unmarshal(data, &v) == nil && name == visitName(v.Thread) && v.Messages != nil {
				visits[v.Thread] = v.Messages
			}
		}
	}
	return drafts, nil
}
