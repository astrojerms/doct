// Package presentation binds a foreground review to its private local record.
package presentation

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/astrojerms/doct/internal/boundfs"
	"github.com/astrojerms/doct/internal/strictjson"
)

const (
	sourceName     = "review.md"
	htmlSourceName = "review.html"
	metaName       = "session.json"
	lockName       = "active.lock"
	maxRecord      = 128 << 10
)

// Record is the host-visible part of a session. The directory and lock
// identities are private, and never travel with the review.
type Record struct {
	ReviewID   string `json:"review_id"`
	DocumentID string `json:"document_id"`
	Path       string `json:"path"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	Temporary  bool   `json:"temporary"`
	Archived   bool   `json:"archived"`
}

type registration struct {
	Record
	Home   string `json:"home"`
	Parent string `json:"parent"`
	Lock   string `json:"lock"`
}

func label(s string) bool {
	return len(s) <= 4096 && utf8.ValidString(s) && strings.TrimSpace(s) != ""
}

func registryPath() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	config = strings.TrimRight(config, "/")
	if !filepath.IsAbs(config) || filepath.Clean(config) != config || !utf8.ValidString(config) {
		return "", errors.New("expected an absolute user configuration directory without dot components")
	}
	if err := boundfs.OutsideHistory(config); err != nil {
		return "", err
	}
	return filepath.Join(config, "doct", "sessions"), nil
}

// managedSource returns a fixed managed filename only at its exact binding.
func managedSource(home, path string) string {
	name := filepath.Base(path)
	if (name == sourceName || name == htmlSourceName) && path == filepath.Join(home, name) {
		return name
	}
	return ""
}

func outsideRegistry(path string) error {
	base, err := registryPath()
	if err != nil {
		return err
	}
	// Changing XDG_CONFIG_HOME must not let a second catalog claim the
	// first one's managed review as an independent persistent document.
	parent := filepath.Dir(path)
	managed := managedSource(parent, path) != "" && boundfs.ManagedSessionDir(parent)
	if managed || path == base || strings.HasPrefix(path, base+"/") {
		return errors.New("cannot save a persistent presentation inside the session registry")
	}
	return boundfs.OutsideHistory(path)
}

// registry pins the path from /, including config directories that may have
// to be created during the first launch. Reads never create missing state.
type registry struct {
	*boundfs.Root
	path string
}

func openRegistry(create bool) (*registry, error) {
	name, err := registryPath()
	if err != nil {
		return nil, err
	}
	root, err := boundfs.Open("/")
	if err != nil {
		return nil, err
	}
	r := &registry{root, name}
	if err := r.validate(create); err != nil {
		root.Close()
		return nil, err
	}
	return r, nil
}

// Directory pins catch replacements but not changes of owner or permissions.
func (r *registry) validate(create bool) error {
	doct := filepath.Dir(r.path)
	for _, dir := range []string{filepath.Dir(doct), doct, r.path} {
		if create {
			if err := r.Dir(dir[1:], true); err != nil {
				return err
			}
		}
		mask := os.FileMode(0022)
		if dir == r.path {
			mask = 0077
		}
		if _, err := directoryID(r.Root, dir[1:], mask); err != nil {
			return err
		}
	}
	return nil
}

func directoryID(root *boundfs.Root, name string, mask os.FileMode) (string, error) {
	dir, key, err := root.OpenDir(name)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	if mask != 0 {
		info, err := dir.Stat()
		if err != nil {
			return "", err
		}
		if !owned(info) || info.Mode().Perm()&mask != 0 || info.Mode().Perm()&0500 != 0500 {
			if mask == 0022 {
				return "", errors.New("user configuration directory and its doct directory must be owned by this user and not writable by group or others")
			}
			return "", errors.New("presentation session directories must be private and owned by this user (chmod 700)")
		}
	}
	return key, nil
}

func (r *registry) directory(id string, create bool) (*boundfs.Root, string, error) {
	if create {
		parent, _, err := r.OpenDir(r.path[1:])
		if err != nil {
			return nil, "", err
		}
		defer parent.Close()
		if err := makeSession(parent, id); err != nil {
			return nil, "", err
		}
	}
	dir, err := boundfs.Open(filepath.Join(r.path, id))
	if err != nil {
		return nil, "", err
	}
	home, err := directoryID(dir, ".", 0077)
	if err == nil {
		err = r.Dir(r.path[1:], false)
	}
	if err != nil {
		dir.Close()
		return nil, "", err
	}
	return dir, home, nil
}

func readRegistration(dir *boundfs.Root, home, id string) (registration, boundfs.File, error) {
	file, err := dir.Read(metaName, maxRecord)
	if boundfs.Replaced(err, metaName) {
		// An archive transition can race the read itself. Discard the
		// interrupted snapshot; the new one still needs every check below.
		file, err = dir.Read(metaName, maxRecord)
	}
	if err != nil {
		return registration{}, boundfs.File{}, err
	}
	var reg registration
	err = strictjson.Decode(file.Data, &reg, func(field string, value any) error {
		if field == "" {
			keys := value.(map[string]bool)
			if !keys["archived"] || !keys["temporary"] {
				return errors.New("missing session storage state")
			}
		}
		return nil
	})
	if err != nil || !private(file) || reg.Home != home || reg.Parent == "" || reg.Lock == "" ||
		reg.ReviewID != id || reg.DocumentID == id || len(reg.DocumentID) > 256 || strings.TrimSpace(reg.DocumentID) == "" ||
		!label(reg.Title) || !label(reg.Author) || !filepath.IsAbs(reg.Path) || filepath.Clean(reg.Path) != reg.Path || !supportedSource(reg.Path) {
		return registration{}, boundfs.File{}, errors.New("invalid or replaced presentation record")
	}
	return reg, file, nil
}

func private(file boundfs.File) bool {
	return owned(file.Info) && file.Info.Mode().Perm()&0477 == 0400
}

// ErrSkippedSessions accompanies a usable partial listing. Do not expose
// names, contents or underlying errors from untrusted entries.
var ErrSkippedSessions = errors.New("skipped one or more unreadable or invalid session records")

// List only reads the registry. Loss of a source or its sidecar must not hide
// its record or prevent the owner from locating unrelated presentations.
func List() ([]Record, error) {
	r, err := openRegistry(false)
	if errors.Is(err, os.ErrNotExist) {
		return []Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer r.Close()
	dir, _, err := r.OpenDir(r.path[1:])
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	records := []Record{}
	var warning error
	for _, id := range names {
		if !boundfs.ValidSessionID(id) {
			continue
		}
		d, home, err := r.directory(id, false)
		if err == nil {
			var reg registration
			reg, _, err = readRegistration(d, home, id)
			d.Close()
			if err == nil {
				records = append(records, reg.Record)
				continue
			}
		}
		// A session being prepared or cleaned up may have no record.
		if !errors.Is(err, os.ErrNotExist) {
			warning = ErrSkippedSessions
		}
	}
	// A failure of the shared trust boundary invalidates every record.
	if err := r.validate(false); err != nil {
		return nil, err
	}
	return records, warning
}

// save is called only by the holder of the lifetime lock. Promotion pins the
// already published new directory; check revalidates both pairs before rename.
func (l *Lease) save(next Record, check func() error) error {
	root := l.root
	if next.Path != l.Path {
		if err := outsideRegistry(next.Path); err != nil {
			return err
		}
		var err error
		root, err = boundfs.Open(filepath.Dir(next.Path))
		if err != nil {
			return err
		}
		defer root.Close()
	}
	parent, err := directoryID(root, ".", 0)
	if err != nil {
		return err
	}
	data, err := json.Marshal(registration{next, l.homeID, parent, lockIdentity(l.lock)})
	if err != nil || len(data) > maxRecord {
		return errors.New("cannot encode session record within size limit")
	}
	stage, err := l.dir.Stage(metaName, data, 0600)
	if err != nil {
		return err
	}
	defer stage.Discard()
	var old *boundfs.File
	if l.meta.Info != nil {
		old = &l.meta
	}
	published, err := stage.PublishChecked(old, func() error {
		if check != nil {
			if err := check(); err != nil {
				return err
			}
		}
		if err := root.Dir(".", false); err != nil {
			return err
		}
		return l.validate()
	})
	if published.Info != nil {
		// A sync error can still mean the rename happened. Never roll back
		// the managed pair once there can be a registration referring to it.
		l.meta = published
		l.unpublished = nil
	}
	return err
}
