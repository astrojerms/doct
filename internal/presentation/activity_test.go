//go:build darwin || linux

package presentation

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/session"
)

func TestHostActivityRequiresPrivateBoundEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		base := indexEnv(t)
		l, err := Create("", strings.NewReader("Review"), "", "", true)
		indexMust(t, err)
		t.Cleanup(func() { l.Close() })
		dir := filepath.Join(base, "worker")
		indexMust(t, os.Mkdir(dir, 0700))
		alias := dir + "-alias"
		indexMust(t, os.Symlink(dir, alias))
		for _, unsafe := range []string{alias, alias + "/../worker", dir + "-missing"} {
			if a, err := OpenActivity(unsafe); err == nil {
				a.Close()
				t.Fatal("accepted unsafe activity directory")
			}
		}
		a, err := OpenActivity(dir)
		indexMust(t, err)
		done := make(chan struct{})
		go func() {
			defer close(done)
			a.Watch(t.Context(), l, "live", func() {})
		}()
		t.Cleanup(func() { <-done; a.Close() })
		check := func(phase string) {
			t.Helper()
			time.Sleep(300 * time.Millisecond)
			synctest.Wait()
			p := session.Presentation{ReviewID: l.ReviewID}
			a.Project(&p)
			if p.Host == nil || p.Host.Phase != phase || p.Host.Cursor != 0 {
				t.Fatalf("want %s, got %+v", phase, p.Host)
			}
		}
		name := filepath.Join(dir, l.ReviewID+".json")
		beat := func(n int) string {
			return fmt.Sprintf(`{"review_id":%q,"document_id":%q,"instance":"live","phase":"waiting","cursor":0,"beat":%d}`, l.ReviewID, l.DocumentID, n)
		}
		for i, bad := range [][2]string{
			{l.ReviewID, "other"}, {l.DocumentID, "other"}, {"live", "previous"},
			{`"waiting"`, `"finished"`}, {`"waiting"`, `"reviewing"`},
			{`"cursor":0,`, ""}, {`"cursor":0`, `"cursor":null`}, {`"cursor":0`, `"cursor":0.5`},
			{`"beat":`, `"Beat":`}, {`"beat":`, `"beat":1,"beat":`}, {`"beat":`, `"task":"private","beat":`},
			{`"beat":`, `"beat":-`}, {`}`, `} {}`}, {`}`, `}` + strings.Repeat(" ", 4096)},
		} {
			indexMust(t, os.WriteFile(name, []byte(strings.Replace(beat(i+1), bad[0], bad[1], 1)), 0600))
			check("disconnected")
		}
		indexMust(t, os.WriteFile(name, []byte(beat(100)), 0600))
		check("waiting")
		indexMust(t, os.Remove(name))
		check("disconnected")
		// Disappearance revokes evidence even if the previous bytes return.
		indexMust(t, os.WriteFile(name, []byte(beat(100)), 0600))
		check("disconnected")
		indexMust(t, os.Remove(name))
		private := filepath.Join(base, "outside")
		indexMust(t, os.WriteFile(private, []byte(beat(101)), 0600))
		indexMust(t, os.Symlink(private, name))
		check("disconnected")
		indexMust(t, os.Remove(name))
		indexMust(t, os.Link(private, name))
		check("disconnected")
		indexMust(t, os.Remove(name))
		indexMust(t, os.WriteFile(name, []byte(beat(102)), 0600))
		indexMust(t, os.Chmod(name, 0644))
		check("disconnected")
		indexMust(t, os.Chmod(name, 0600))
		indexMust(t, os.Chmod(dir, 0755))
		check("disconnected")
		indexMust(t, os.Chmod(dir, 0700))
		indexMust(t, os.WriteFile(name, []byte(beat(103)), 0600))
		check("waiting")
		indexMust(t, os.Rename(dir, dir+"-moved"))
		indexMust(t, os.Mkdir(dir, 0700))
		indexMust(t, os.WriteFile(name, []byte(beat(104)), 0600))
		check("disconnected")
	})
}
