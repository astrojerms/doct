//go:build darwin || linux

package boundfs

import (
	"os"
	"testing"
)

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
