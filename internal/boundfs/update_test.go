//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestUpdateDirRefusesBusyPackage(t *testing.T) {
	for _, action := range []string{"upgrade", "uninstall"} {
		t.Run(action, func(t *testing.T) {
			dir := temp(t)
			r := bind(t, dir)
			must(t, os.Mkdir(dir+"/pkg", 0700))
			write(t, dir+"/pkg/SKILL.md", "original")
			unlock, err := r.Lock(".")
			must(t, err)
			defer unlock()
			skill, err := r.Read("pkg/SKILL.md", 100)
			must(t, err)

			// A review writer has locked the package but not published yet.
			release, err := r.Lock("pkg")
			must(t, err)
			defer release()
			var data map[string][]byte
			if action == "upgrade" {
				data = map[string][]byte{"SKILL.md": []byte("new")}
			}
			done := make(chan error, 1)
			go func() { done <- r.UpdateDir("pkg", data, skill) }()
			select {
			case err := <-done:
				if !errors.Is(err, unix.EWOULDBLOCK) {
					t.Fatalf("update while writer holds package lock: %v", err)
				}
			case <-time.After(5 * time.Second):
				release()
				<-done
				t.Fatal("waited for package lock while holding parent lock")
			}
			must(t, skill.Check())
			write(t, dir+"/pkg/SKILL.md.doct.json", "review")
			release()

			if err := r.UpdateDir("pkg", data, skill); err == nil {
				t.Fatal("retired a package with a newly published review")
			}
			must(t, r.CheckEntries(".", "pkg"))
			must(t, skill.Check())
			expect(t, dir+"/pkg/SKILL.md.doct.json", "review")
		})
	}
}

func TestUpdateDirProtectsChangedSnapshots(t *testing.T) {
	for _, change := range []string{"replacement", "extra file", "read-only", "after rename"} {
		t.Run(change, func(t *testing.T) {
			dir := temp(t)
			r := bind(t, dir)
			must(t, os.Mkdir(dir+"/pkg", 0700))
			write(t, dir+"/pkg/a", "first")
			write(t, dir+"/pkg/b", "second")
			a, err := r.Read("pkg/a", 100)
			must(t, err)
			b, err := r.Read("pkg/b", 100)
			must(t, err)
			switch change {
			case "replacement":
				write(t, dir+"/new", "second")
				must(t, os.Rename(dir+"/new", dir+"/pkg/b"))
			case "extra file":
				write(t, dir+"/pkg/mine", "notes")
			case "read-only":
				must(t, os.Chmod(dir+"/pkg/b", 0400))
			case "after rename":
				info, err := os.Stat(dir + "/pkg")
				must(t, err)
				must(t, os.Rename(dir+"/pkg", dir+"/retired"))
				write(t, dir+"/retired/b", "late edit")
				if err := r.finishUpdate("pkg", "retired", info, nil, []string{"a", "b"}, []File{a, b}); err == nil {
					t.Fatal("cleaned a changed retired package")
				}
				expect(t, dir+"/retired/a", "first")
				expect(t, dir+"/retired/b", "late edit")
				return
			}
			for _, data := range []map[string][]byte{{"a": []byte("upgrade")}, nil} {
				if err := r.UpdateDir("pkg", data, a, b); err == nil {
					t.Fatal("changed a package with stale inputs")
				}
				must(t, r.CheckEntries(".", "pkg"))
				expect(t, dir+"/pkg/a", "first")
				expect(t, dir+"/pkg/b", "second")
				if change == "extra file" {
					expect(t, dir+"/pkg/mine", "notes")
				}
			}
		})
	}
}
