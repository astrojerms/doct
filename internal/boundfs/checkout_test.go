//go:build darwin || linux

package boundfs

import (
	"errors"
	"os"
	"testing"
)

func TestCheckoutDirectoryPublication(t *testing.T) {
	for _, change := range []string{"late empty destination", "changed state", "foreign entry", "loose permissions", "lost authority", "success"} {
		t.Run(change, func(t *testing.T) {
			dir := temp(t)
			root := bind(t, dir)
			stage, err := root.StageCheckout("away", map[string][]byte{"plan.md": []byte("draft")}, ".doct-sync/state", []byte("base"))
			must(t, err)
			defer stage.Discard()
			staged := dir + "/" + stage.dir + "/.doct-sync"
			target := dir + "/away"
			err = stage.Publish(func() error {
				switch change {
				case "late empty destination":
					must(t, os.Mkdir(target, 0700))
				case "changed state":
					write(t, staged+"/state", "corrupt")
				case "foreign entry":
					write(t, staged+"/extra", "unrelated")
				case "loose permissions":
					must(t, os.Chmod(staged, 0755))
				case "lost authority":
					return os.ErrPermission
				}
				return nil
			})
			stage.Discard()
			if change == "success" {
				must(t, err)
				expect(t, target+"/plan.md", "draft")
				expect(t, target+"/.doct-sync/state", "base")
				return
			}
			if err == nil {
				t.Fatal("published after staging inputs changed")
			}
			if change == "late empty destination" {
				must(t, root.CheckEntries("away"))
				must(t, root.CheckEntries(".", "away"))
				return
			}
			if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("unexpected checkout: %v", err)
			}
			switch change {
			case "lost authority":
				must(t, root.CheckEntries("."))
			case "changed state":
				expect(t, staged+"/state", "corrupt")
			case "foreign entry":
				expect(t, staged+"/extra", "unrelated")
			}
		})
	}
}
