//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/unix"
)

func TestPresentationDirectoryPublication(t *testing.T) {
	for _, change := range []string{"late destination", "foreign file", "substitute", "publish"} {
		t.Run(change, func(t *testing.T) {
			dir := temp(t)
			root := bind(t, dir)
			write(t, dir+"/source", "original")
			write(t, dir+"/history", "private")
			source, err := root.Read("source", 100)
			must(t, err)
			history, err := root.Read("history", 100)
			must(t, err)
			stage, err := root.StageDir("saved", source, history)
			must(t, err)
			defer stage.Discard()
			staged := dir + "/" + stage.dir
			target := dir + "/saved"
			var arrived os.FileInfo
			switch change {
			case "late destination":
				must(t, os.Mkdir(target, 0700))
				arrived, err = os.Stat(target)
				must(t, err)
			case "foreign file":
				write(t, staged+"/notes", "unrelated")
			case "substitute":
				write(t, dir+"/new", "unrelated")
				must(t, os.Rename(dir+"/new", staged+"/history"))
			}
			err = stage.Publish(source.Check)
			if change == "publish" {
				must(t, err)
				expect(t, target+"/source", "original")
				expect(t, target+"/history", "private")
				fd, err := os.Open(target)
				must(t, err)
				defer fd.Close()
				if err := unix.Flock(int(fd.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != unix.EWOULDBLOCK {
					t.Fatalf("published directory not locked: %v", err)
				}
				stage.Discard()
				must(t, unix.Flock(int(fd.Fd()), unix.LOCK_EX|unix.LOCK_NB))
				return
			}
			if err == nil {
				t.Fatal("published despite a changed directory")
			}
			stage.Discard()
			if arrived != nil {
				current, err := os.Stat(target)
				must(t, err)
				if !os.SameFile(arrived, current) {
					t.Fatal("overwrote late empty directory")
				}
				must(t, root.CheckEntries("saved"))
			} else if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected publication: %v", err)
			}
			switch change {
			case "foreign file":
				expect(t, staged+"/notes", "unrelated")
			case "substitute":
				expect(t, staged+"/history", "unrelated")
			}
		})
	}
}
