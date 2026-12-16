//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"path"
	"testing"
)

func TestExchangeRetainsAndPublishesLocalFiles(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode os.FileMode
	}{{"design.md", 0640}, {"design.md.doct.json", 0600}} {
		t.Run(tc.name, func(t *testing.T) {
			dir := temp(t)
			write(t, dir+"/"+tc.name, "before")
			must(t, os.Chmod(dir+"/"+tc.name, tc.mode))
			first, err := Open(dir)
			must(t, err)
			stage, err := first.Stage(tc.name, []byte("after"), tc.mode)
			must(t, err)
			kept, err := stage.Keep(nil)
			must(t, err)
			name := kept.name
			stage.Discard()
			must(t, first.Close())
			// Resume with no live descriptors or cached root.
			r := bind(t, dir)
			staged, err := r.Read(name, 5)
			must(t, err)
			old, err := r.Read(tc.name, 6)
			must(t, err)
			if err := r.RemoveEmptyDir(path.Dir(name)); err == nil {
				t.Fatal("removed nonempty stage directory")
			}
			denied := errors.New("authority changed")
			if f, err := staged.ReplaceChecked(old, func() error { return denied }); !errors.Is(err, denied) || f.Info != nil {
				t.Fatal("ignored publication guard")
			}
			expect(t, dir+"/"+tc.name, "before")
			result, err := staged.ReplaceChecked(old, nil)
			must(t, err)
			must(t, result.Sync())
			reopened, err := r.Read(tc.name, 5)
			must(t, err)
			if reopened.ObjectID() != staged.ObjectID() || result.Fingerprint() != reopened.Fingerprint() || reopened.Info.Mode() != tc.mode {
				t.Fatal("lost staged identity, published snapshot or file permissions")
			}
			expect(t, dir+"/"+tc.name, "after")
			must(t, r.RemoveEmptyDir(path.Dir(name)))
		})
	}
}

func TestExchangeRejectsLooseStageBeforeHandoff(t *testing.T) {
	dir := temp(t)
	root := bind(t, dir)
	stage, err := root.Stage("file", []byte("private draft"), 0600)
	must(t, err)
	defer stage.Discard()
	f, err := stage.Keep(func(name string) error {
		return os.Chmod(dir+"/"+path.Dir(name), 0755)
	})
	if err == nil || f.Info != nil {
		t.Fatal("released an unsafe stage")
	}
	stage.Discard()
	must(t, root.CheckEntries("."))
}

func TestExchangeRejectsRacingSubstitution(t *testing.T) {
	for _, target := range []string{"destination", "stage", "directory", "permissions"} {
		t.Run(target, func(t *testing.T) {
			dir := temp(t)
			r := bind(t, dir)
			write(t, dir+"/file", "original")
			old, err := r.Read("file", 8)
			must(t, err)
			s, err := r.Stage("file", []byte("new"), 0600)
			must(t, err)
			defer s.Discard()
			staged, err := s.Keep(nil)
			must(t, err)
			name := staged.name
			want := "original"
			f, err := staged.ReplaceChecked(old, func() error {
				write(t, dir+"/save", "external")
				switch target {
				case "destination":
					want = "external"
					must(t, os.Rename(dir+"/save", dir+"/file"))
				case "stage":
					must(t, os.Rename(dir+"/save", dir+"/"+name))
				case "permissions":
					must(t, os.Chmod(dir+"/"+path.Dir(name), 0755))
				case "directory":
					parent := dir + "/" + path.Dir(name)
					must(t, os.Rename(parent, parent+"-moved"))
					must(t, os.Mkdir(parent, 0700))
					if err := r.RemoveEmptyDir(path.Dir(name)); err == nil {
						t.Fatal("removed substituted directory")
					}
				}
				return nil
			})
			if err == nil || f.Info != nil {
				t.Fatal("published after substitution")
			}
			expect(t, dir+"/file", want)
		})
	}
}
