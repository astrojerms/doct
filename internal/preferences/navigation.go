package preferences

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/astrojerms/doct/internal/strictjson"
)

// OpenWorkspace binds private state to the chosen root or live instance,
// never to a document's display path. An empty document is the navigator.
func OpenWorkspace(target, instance, document, author string) (*Terminal, error) {
	if instance == "" {
		root, err := filepath.Abs(target)
		if err != nil {
			return nil, err
		}
		target = root
	}
	root, err := preferencePath("workspaces")
	if err != nil {
		return nil, err
	}
	if instance != "" {
		target = strings.TrimSuffix(target, "/")
	}
	return terminalProfile(root, target, instance, document, author), nil
}

// Navigation stores portable references only. Labels and destination evidence
// come from a new authorized view every time the reviewer opens a list.
type Navigation struct {
	Bookmarks []string `json:"bookmarks,omitempty"`
	Recent    []string `json:"recent,omitempty"`
}

const (
	bookmarkLimit = 32
	recentLimit   = 16
)

func (n *Navigation) Change(fragment string, bookmark, remove bool) {
	list, limit := &n.Recent, recentLimit
	if bookmark {
		list, limit = &n.Bookmarks, bookmarkLimit
	}
	if i := slices.Index(*list, fragment); i >= 0 {
		*list = slices.Delete(*list, i, i+1)
	}
	if !remove {
		*list = slices.Insert((*list)[:min(len(*list), limit-1)], 0, fragment)
	}
}

type navigationRecord struct {
	Scope string `json:"scope"`
	Navigation
}

func (s *Terminal) Navigation() (Navigation, error) {
	var record navigationRecord
	err := s.checkDir(false)
	if err == nil {
		var data []byte
		data, err = s.read("navigation")
		if err == nil {
			if strictjson.Decode(data, &record, nil) != nil || record.Scope != s.scope ||
				len(record.Bookmarks) > bookmarkLimit || len(record.Recent) > recentLimit {
				return Navigation{}, errors.New("invalid navigation profile")
			}
			return record.Navigation, nil
		}
	}
	if errors.Is(err, os.ErrNotExist) {
		return Navigation{}, nil
	}
	return Navigation{}, err
}

// Merge each operation with changes made in other terminals; a stale session
// must not drop another bookmark or resurrect a removed reference.
func (s *Terminal) ChangeNavigation(fragment string, bookmark, remove bool) (Navigation, error) {
	lock, err := s.lockDrafts(true)
	if err != nil {
		return Navigation{}, err
	}
	defer lock.Close()
	n, err := s.Navigation()
	if err != nil {
		return Navigation{}, err
	}
	n.Change(fragment, bookmark, remove)
	data, err := json.Marshal(navigationRecord{s.scope, n})
	if err != nil {
		return Navigation{}, err
	}
	return n, s.write("navigation", data)
}
