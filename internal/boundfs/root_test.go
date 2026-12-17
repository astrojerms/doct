//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func temp(t *testing.T) string {
	t.Helper()
	// On macOS the temporary directory itself may be under /var.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	return dir
}

func bind(t *testing.T, dir string, private ...string) *Root {
	t.Helper()
	r, err := Open(dir, private...)
	must(t, err)
	t.Cleanup(func() { must(t, r.Close()) })
	return r
}

func write(t *testing.T, name, data string) {
	t.Helper()
	must(t, os.WriteFile(name, []byte(data), 0600))
}

func expect(t *testing.T, name, data string) {
	t.Helper()
	got, err := os.ReadFile(name)
	must(t, err)
	if string(got) != data {
		t.Fatalf("%s: got %q, want %q", name, got, data)
	}
}

func TestNoFollowingOrCleaningAwayLinks(t *testing.T) {
	base := temp(t)
	dir := base + "/workspace"
	must(t, os.Mkdir(dir, 0700))
	write(t, base+"/outside", "not for review")
	must(t, os.Symlink(dir, base+"/alias"))
	for _, name := range []string{base + "/alias", base + "/alias/../workspace"} {
		if root, err := Open(name); err == nil {
			root.Close()
			t.Fatalf("opened root through %s", name)
		}
	}
	r := bind(t, dir)
	must(t, os.Symlink(base, dir+"/sub"))
	must(t, os.Symlink(base+"/outside", dir+"/link"))
	must(t, os.Symlink(base+"/missing", dir+"/dangling"))
	must(t, os.Link(base+"/outside", dir+"/hard"))
	must(t, unix.Mkfifo(dir+"/pipe", 0600))
	for _, name := range []string{"", ".", "..", "../outside", "/absolute", "sub/../outside", "a//b", "a\\b", "sub/outside", "link", "dangling", "hard", "pipe"} {
		if file, err := r.Read(name, 1024); err == nil || errors.Is(err, os.ErrNotExist) || file.Info != nil {
			t.Fatalf("unsafe input %q treated as valid or absent: %v", name, err)
		}
		if r.Absent(name) == nil {
			t.Fatalf("unsafe input %q treated as absent", name)
		}
		if s, err := r.Stage(name, []byte("overwritten"), 0600); err == nil {
			s.Discard()
			t.Fatalf("staged through %q", name)
		}
	}
	if r.Dir("sub/reviews", true) == nil {
		t.Fatal("created a directory through an alias")
	}
	if _, err := os.Stat(base + "/reviews"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("outside directory touched: %v", err)
	}
	expect(t, base+"/outside", "not for review")
}

func TestNamedStatDuringAtomicReplacement(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	const name = "activity.json"
	path := dir + "/" + name
	write(t, path, "first")
	var old unix.Stat_t
	must(t, unix.Fstatat(r.fd, name, &old, unix.AT_SYMLINK_NOFOLLOW))
	before, err := metadata(&old)
	must(t, err)
	write(t, path+".new", "second")
	must(t, os.Rename(path+".new", path))

	// Model the lookup returning the original inode's attributes just
	// after rename unlinked it, without depending on syscall scheduling.
	old.Nlink = 0
	after, err := namedMetadata(r.fd, name, &old)
	must(t, err)
	if err := before.match(name, after); !Replaced(err, name) {
		t.Fatalf("lost the replacement: %v", err)
	}
	fresh, err := r.Read(name, 6)
	must(t, err)
	if after != fresh.stat || string(fresh.Data) != "second" {
		t.Fatal("did not identify the newly published file")
	}

	reject := func() {
		t.Helper()
		if _, err := namedMetadata(r.fd, name, &old); err == nil || errors.Is(err, os.ErrNotExist) {
			t.Fatalf("accepted unsafe replacement or treated it as absent: %v", err)
		}
	}
	must(t, os.Chmod(path, 0400))
	reject()
	must(t, os.Chmod(path, 0600))
	must(t, os.Link(path, path+".link"))
	reject()
	must(t, os.Remove(path))
	reject()
	must(t, os.Symlink(path+".link", path))
	reject()
}

func TestPinsAncestorsAndParentsAcrossOperations(t *testing.T) {
	for _, part := range []string{"ancestor", "root", "parent"} {
		t.Run(part, func(t *testing.T) {
			ancestor := temp(t) + "/ancestor"
			dir := ancestor + "/root"
			parent := dir + "/docs"
			must(t, os.MkdirAll(parent, 0700))
			write(t, parent+"/a", "first")
			r := bind(t, dir)
			original, err := r.Read("docs/a", 5)
			must(t, err)
			s, err := r.Stage("docs/a", []byte("second"), 0644)
			must(t, err)
			defer s.Discard()
			// Keep the final directory inode the same when replacing its
			// ancestors. Comparing only the containing directory would pass.
			switch part {
			case "ancestor":
				must(t, os.Rename(ancestor, ancestor+".old"))
				must(t, os.Mkdir(ancestor, 0700))
				must(t, os.Rename(ancestor+".old/root", dir))
			case "root":
				must(t, os.Rename(dir, dir+".old"))
				must(t, os.Mkdir(dir, 0700))
				must(t, os.Rename(dir+".old/docs", parent))
			case "parent":
				must(t, os.Rename(parent, parent+".old"))
				if r.Absent("docs/a") == nil || r.Dir("docs", true) == nil {
					t.Fatal("silently recreated or forgot the bound directory")
				}
				must(t, os.Mkdir(parent, 0700))
				write(t, parent+"/a", "first")
			}
			if r.CheckFile("docs/a", 5) == nil || original.Remove() == nil {
				t.Fatal("lost an ancestor binding")
			}
			if file, err := s.Publish(&original); err == nil || file.Info != nil {
				t.Fatal("published after a directory substitution")
			}
			expect(t, parent+"/a", "first")
		})
	}
}

func TestRegisteredCredentialsStayPrivate(t *testing.T) {
	dir := temp(t)
	secret := dir + "/priv.md"
	write(t, secret, "private")
	write(t, dir+"/public.md", "public")
	r := bind(t, dir, secret)
	f, err := r.OpenPrivate(secret)
	must(t, err)
	must(t, f.Close())
	if _, err := r.OpenPrivate(dir + "/public.md"); err == nil {
		t.Fatal("unregistered private path accepted")
	}
	if r.CheckFile("priv.md", 100) == nil || r.Absent("PRIV.md") == nil {
		t.Fatal("credential path or alias eligible for document I/O")
	}
	public, err := r.Read("public.md", 100)
	must(t, err)
	must(t, os.Rename(secret, dir+"/alias.md"))
	write(t, secret, "private")
	if _, err := r.OpenPrivate(secret); err == nil || public.Check() == nil {
		t.Fatal("adopted a new credential inode with identical bytes")
	}
	if file, err := r.Read("alias.md", 100); err == nil || len(file.Data) != 0 {
		t.Fatal("exposed a renamed credential")
	}
}

func TestIndependentLocksCoverBothStoreDirectories(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	must(t, r.Absent(".doct/reviews/doc"))
	must(t, r.Dir(".doct/reviews", true))
	unlock, err := r.Lock(".doct/reviews", ".", ".doct/reviews", ".")
	must(t, err)
	defer unlock()
	// A legacy writer opens another descriptor for each directory. Use
	// nonblocking probes so a lost lock fails rather than hanging the test.
	probe := func(name string, locked bool) {
		t.Helper()
		f, err := os.Open(name)
		must(t, err)
		defer f.Close()
		err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if locked && err != unix.EWOULDBLOCK || !locked && err != nil {
			t.Fatalf("probe %s (locked=%t): %v", name, locked, err)
		}
	}
	probe(dir, true)
	probe(dir+"/.doct/reviews", true)
	unlock()
	probe(dir, false)
	probe(dir+"/.doct/reviews", false)
}
