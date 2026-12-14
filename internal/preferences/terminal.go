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
	// Length prefixes also distinguish paths containing invalid UTF-8.
	h := sha256.New()
	for _, s := range []string{location, source, instance, document, author} {
		fmt.Fprintf(h, "%d:%s", len(s), s)
	}
	scope := fmt.Sprintf("%x", h.Sum(nil))
	return &Terminal{filepath.Join(root, scope), scope}, nil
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

// One atomic file per draft or visited thread: saving a reply must not
// overwrite another terminal's work, including on a different thread.
func (s *Terminal) write(name string, value any) error {
	if err := s.checkDir(true); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > maxRecord {
		return errors.New("terminal record too large")
	}
	f, err := os.CreateTemp(s.dir, ".writing-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, name))
}

const maxRecord = 8 << 20

// Draft contains text and evidence only. No cached operation, authority or
// request is trusted on restore. A reply has a thread instead of a range.
type Draft struct {
	Key         string `json:"key"`
	Scope       string `json:"scope"`
	Revision    string `json:"revision"`
	Thread      string `json:"thread,omitempty"`
	Start       *int   `json:"start,omitempty"`
	Quote       string `json:"quote,omitempty"`
	Body        string `json:"body"`
	Unconfirmed bool   `json:"unconfirmed,omitempty"`
}

func (s *Terminal) SaveDraft(d *Draft) error {
	if d.Key == "" {
		d.Key, d.Scope = rand.Text(), s.scope
	}
	if !validKey(d.Key) || d.Scope != s.scope {
		return errors.New("wrong draft profile")
	}
	return s.write("draft-"+d.Key, d)
}

func validKey(key string) bool {
	return key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") == ""
}

func (s *Terminal) Discard(key string) error {
	if !validKey(key) {
		return errors.New("invalid draft key")
	}
	if err := s.checkDir(false); err != nil {
		return err
	}
	err := os.Remove(filepath.Join(s.dir, "draft-"+key))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type visit struct {
	Thread   string          `json:"thread"`
	Messages map[string]bool `json:"messages"`
}

func visitName(thread string) string {
	return fmt.Sprintf("visit-%x", sha256.Sum256([]byte(thread)))
}

func (s *Terminal) Visit(thread string, messages map[string]bool) error {
	return s.write(visitName(thread), visit{thread, messages})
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
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Size() > maxRecord || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
			continue
		}
		data, err := os.ReadFile(filepath.Join(s.dir, name))
		if err != nil {
			continue
		}
		if strings.HasPrefix(name, "draft-") {
			var d Draft
			if strictjson.Decode(data, &d, nil) == nil && d.Scope == s.scope && validKey(d.Key) && name == "draft-"+d.Key && d.Body != "" {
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
