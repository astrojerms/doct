//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestStagePreservesTeamGroup(t *testing.T) {
	for _, tc := range []struct {
		name   string
		parent os.FileMode
		keep   bool
	}{
		{"revision", os.ModeSetgid | 0770, false},
		{"exchange", os.ModeSetgid | 0770, true},
		{"owned-sticky-exchange", os.ModeSetgid | os.ModeSticky | 0770, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := temp(t)
			// A supplementary group exposes lost inheritance on Linux. If
			// unavailable, still exercise privacy and exact permission bits.
			groups, err := os.Getgroups()
			must(t, err)
			if os.Geteuid() == 0 {
				groups = append(groups, 1)
			}
			for _, gid := range groups {
				if gid != os.Getegid() && os.Chown(dir, -1, gid) == nil {
					break
				}
			}
			must(t, os.Chmod(dir, tc.parent))
			parent, err := os.Stat(dir)
			must(t, err)
			if parent.Mode()&os.ModeSetgid == 0 {
				t.Skip("filesystem does not support setgid directories")
			}
			const name = "doc.md"
			file := dir + "/" + name
			write(t, file, "before")
			must(t, os.Chmod(file, 0660))
			r := bind(t, dir)
			old, err := r.Read(name, 6)
			must(t, err)
			group := old.Info.Sys().(*syscall.Stat_t).Gid
			s, err := r.Stage(name, []byte("after"), old.Info.Mode().Perm())
			must(t, err)
			defer s.Discard()
			private, err := os.Stat(dir + "/" + s.dir)
			must(t, err)
			if private.Mode() != os.ModeDir|0700 {
				t.Fatalf("stage mode: %v", private.Mode())
			}
			if tc.keep {
				kept, err := s.Keep(nil)
				must(t, err)
				_, err = kept.ReplaceChecked(old, nil)
				must(t, err)
				must(t, r.RemoveEmptyDir(s.dir))
			} else {
				_, err = s.Publish(&old)
				must(t, err)
				s.Discard()
			}
			must(t, r.CheckEntries(".", name))
			expect(t, file, "after")
			info, err := os.Stat(file)
			must(t, err)
			if gid := info.Sys().(*syscall.Stat_t).Gid; gid != group || info.Mode() != 0660 {
				t.Fatalf("published gid %d mode %v, want gid %d mode 0660", gid, info.Mode(), group)
			}
			parent, err = os.Stat(dir)
			must(t, err)
			if parent.Mode() != os.ModeDir|tc.parent {
				t.Fatalf("changed team directory mode: %v", parent.Mode())
			}
		})
	}
}

func TestFreshReadsButNoStaleWrites(t *testing.T) {
	dir := temp(t)
	path := dir + "/doc.md"
	write(t, path, "first")
	r := bind(t, dir)
	if file, err := r.Read("doc.md", 4); err == nil || len(file.Data) != 0 || r.CheckFile("doc.md", 4) == nil {
		t.Fatal("oversized file admitted")
	}
	old, err := r.Read("doc.md", 5)
	must(t, err)
	write(t, path, "other")
	must(t, os.Chtimes(path, old.Info.ModTime(), old.Info.ModTime()))
	if old.Check() == nil || old.Remove() == nil {
		t.Fatal("same-size edit with restored timestamp missed")
	}
	write(t, dir+"/save", "first")
	must(t, os.Rename(dir+"/save", path))
	if err := old.CheckIdentity(); !Replaced(err, "doc.md") || Replaced(err, "other.md") {
		t.Fatalf("did not identify the replaced snapshot: %v", err)
	}
	// The same save can land after checking an entry but before opening
	// its descriptor. The stale open must report conflict, not read it.
	if file, err := openRegular(r.fd, "doc.md", old.stat); file != nil || !Replaced(err, "doc.md") {
		t.Fatalf("stale open did not report the replacement: %v", err)
	}
	current, err := r.Read("doc.md", 5)
	must(t, err)
	if string(current.Data) != "first" || os.SameFile(old.Info, current.Info) {
		t.Fatal("did not reopen the editor's replacement")
	}
	s, err := r.Stage("doc.md", []byte("third"), 0640)
	must(t, err)
	defer s.Discard()
	info, err := os.Stat(dir + "/" + s.dir)
	must(t, err)
	if info.Mode().Perm()&0077 != 0 {
		t.Fatal("stage directory is not private")
	}
	if file, err := s.Publish(&old); err == nil || file.Info != nil {
		t.Fatal("stale update published over a save")
	}
	expect(t, path, "first")
	file, err := s.Publish(&current)
	must(t, err)
	published, err := os.Stat(path)
	must(t, err)
	if !os.SameFile(published, s.Info) || published.Mode().Perm() != 0640 {
		t.Fatal("staged inode or permissions not preserved")
	}
	expect(t, path, "third")
	must(t, file.Check())
	must(t, file.Sync())
	must(t, file.Remove())
	must(t, r.Absent("doc.md"))
}

func TestChangesBetweenStatAndOpen(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	for _, name := range []string{"doc.md", "doc.md.doct.txn"} {
		t.Run(name, func(t *testing.T) {
			write(t, dir+"/"+name, "before")
			want, err := r.entry(r.fd, name)
			must(t, err)
			// Also hold an open descriptor to exercise a change just after
			// openat, before the descriptor and entry are compared.
			opened, err := os.Open(dir + "/" + name)
			must(t, err)
			defer opened.Close()
			changed := Modified
			if name == "doc.md" {
				write(t, dir+"/"+name, "new")
			} else {
				must(t, os.Remove(dir+"/"+name))
				changed = Disappeared
			}
			f, err := openRegular(r.fd, name, want)
			if f != nil || !changed(err, name) || changed(err, "other") || errors.Is(err, os.ErrNotExist) {
				t.Fatalf("lost concurrent change between stat and open: %v", err)
			}
			if err := checkOpened(r.fd, int(opened.Fd()), name, name, want); !changed(err, name) {
				t.Fatalf("lost concurrent change after open: %v", err)
			}
			if name == "doc.md" {
				must(t, os.Remove(dir+"/"+name))
			}
			must(t, os.Symlink("missing", dir+"/"+name))
			if err := checkOpened(r.fd, int(opened.Fd()), name, name, want); err == nil || changed(err, name) {
				t.Fatalf("treated unsafe substitution as a concurrent save: %v", err)
			}
		})
	}
}

func TestJournalLifecycleBetweenStatAndOpen(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	const name = "doc.md.doct.txn"
	file := dir + "/" + name
	write(t, file, "")
	empty, err := r.entry(r.fd, name)
	must(t, err)
	write(t, file, "pending")
	if f, err := openRegular(r.fd, name, empty); f != nil || !Modified(err, name) || !Initializing(err, name) {
		t.Fatalf("opened a journal written after stat: %v", err)
	}
	// The writer sets the final mode after writing. An unchanged mode
	// may advance only ctime. Model the earlier stamp even on coarse clocks.
	written, err := r.entry(r.fd, name)
	must(t, err)
	written.ctime.Sec--
	if f, err := openRegular(r.fd, name, written); f != nil || !Initializing(err, name) || Modified(err, name) {
		t.Fatalf("lost the final same-mode chmod: %v", err)
	}
	opened, err := os.Open(file)
	must(t, err)
	defer opened.Close()
	check := func(f *os.File) error {
		return checkOpened(r.fd, int(f.Fd()), name, name, empty)
	}
	write(t, file+".new", "restaged")
	must(t, os.Rename(file+".new", file))
	if err := check(opened); !Replaced(err, name) {
		t.Fatalf("lost replacement after journal initialization: %v", err)
	}
	replacement, err := os.Open(file)
	must(t, err)
	defer replacement.Close()
	must(t, os.Remove(file))
	for _, f := range []*os.File{opened, replacement} {
		if err := check(f); !Disappeared(err, name) {
			t.Errorf("lost cleanup after journal initialization or replacement: %v", err)
		}
	}
	must(t, opened.Chmod(0400))
	if err := check(opened); err == nil || Disappeared(err, name) || Modified(err, name) || Initializing(err, name) {
		t.Fatalf("ignored permissions on the unlinked descriptor: %v", err)
	}
}

func TestReadInterruptedByInPlaceSave(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	const name = "doc.md"
	for _, saved := range []string{"", "short", "same len", "a longer version"} {
		write(t, dir+"/"+name, "original")
		f, st, err := r.open(name, 100)
		must(t, err)
		write(t, dir+"/"+name, saved)
		if len(saved) == len("original") {
			// Ensure a distinct timestamp even with coarse file clocks.
			earlier := time.Now().Add(-time.Hour)
			must(t, os.Chtimes(dir+"/"+name, earlier, earlier))
		}
		file, err := r.readOpened(name, f, st)
		must(t, f.Close())
		if file.Data != nil || !Modified(err, name) {
			t.Fatalf("read raced a save to %q: got %q, %v", saved, file.Data, err)
		}
	}
}

func TestGuardedPublicationDoesNotOverwriteLateArrivals(t *testing.T) {
	dir := temp(t)
	r := bind(t, dir)
	for _, name := range []string{"new", "existing"} {
		t.Run(name, func(t *testing.T) {
			var old *File
			if name == "existing" {
				write(t, dir+"/existing", "original")
				file, err := r.Read(name, 100)
				must(t, err)
				old = &file
			}
			s, err := r.Stage(name, []byte("published"), 0600)
			must(t, err)
			defer s.Discard()
			denied := errors.New("authorization revoked")
			if result, err := s.PublishChecked(old, func() error { return denied }); err != denied || result.Info != nil {
				t.Fatalf("revoked publication: %v", err)
			}
			result, err := s.PublishChecked(old, func() error {
				write(t, dir+"/save", "concurrent")
				return os.Rename(dir+"/save", dir+"/"+name)
			})
			if err == nil || result.Info != nil {
				t.Fatal("overwrote a concurrent publication")
			}
			expect(t, dir+"/"+name, "concurrent")
		})
	}
}

func TestStageCredentialLossBeforePublication(t *testing.T) {
	for _, target := range []string{"unchanged stage", "replaced file", "replaced directory"} {
		t.Run(target, func(t *testing.T) {
			dir := temp(t)
			credential := dir + "/access"
			write(t, credential, "original")
			write(t, dir+"/review", "before")
			r := bind(t, dir, credential)
			old, err := r.Read("review", 100)
			must(t, err)
			s, err := r.Stage("review", []byte("private update"), 0600)
			must(t, err)
			defer s.Discard()
			stage := dir + "/" + s.dir
			data := stage + "/" + stagedName
			result, err := s.PublishChecked(&old, func() error {
				return os.Remove(credential)
			})
			if err == nil || result.Info != nil {
				t.Fatal("published despite credential loss during final checks")
			}
			switch target {
			case "replaced file":
				write(t, dir+"/replacement", "unrelated")
				must(t, os.Rename(dir+"/replacement", data))
			case "replaced directory":
				must(t, os.Rename(stage, stage+".old"))
				must(t, os.Mkdir(stage, 0700))
				write(t, data, "unrelated")
			}
			s.Discard()
			expect(t, dir+"/review", "before")
			if old.Check() == nil || old.Remove() == nil {
				t.Fatal("discard restored access to a revoked root")
			}
			if target == "unchanged stage" {
				if _, err := os.Lstat(stage); !os.IsNotExist(err) {
					t.Fatalf("discard left private staged data after revocation: %v", err)
				}
			} else {
				expect(t, data, "unrelated")
			}
		})
	}
}

func TestStagingPathSubstitutions(t *testing.T) {
	for _, target := range []string{"directory", "file", "contents"} {
		t.Run(target, func(t *testing.T) {
			dir := temp(t)
			r := bind(t, dir)
			s, err := r.Stage("review", []byte("candidate"), 0600)
			must(t, err)
			defer s.Discard()
			stage := dir + "/" + s.dir
			file := stage + "/" + stagedName
			switch target {
			case "directory":
				must(t, os.Rename(stage, stage+".old"))
				must(t, os.Mkdir(stage, 0700))
				write(t, file, "unrelated")
			case "file":
				write(t, dir+"/outside", "unrelated")
				must(t, os.Remove(file))
				must(t, os.Symlink(dir+"/outside", file))
			case "contents":
				write(t, file, "tampering")
			}
			if result, err := s.Publish(nil); err == nil || result.Info != nil {
				t.Fatal("published substituted stage")
			}
			s.Discard()
			must(t, r.Absent("review"))
			if target != "contents" {
				expect(t, file, "unrelated")
			}
		})
	}
}
