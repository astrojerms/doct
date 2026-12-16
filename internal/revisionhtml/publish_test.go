//go:build darwin || linux

package revisionhtml

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/astrojerms/doct/internal/revision"
)

func TestExclusivePublication(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	const dest = "private.HTML"
	start := make(chan struct{})
	type result struct {
		choice string
		err    error
	}
	results := make(chan result, 2)
	for _, choice := range []string{"version-one", "version-two"} {
		go func() {
			<-start
			results <- result{choice, Write(dest, revision.Comparison{Before: revision.Side{Selector: choice}})}
		}()
	}
	close(start)
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || loser.err == nil {
		t.Fatalf("want one publisher; got %v and %v", winner.err, loser.err)
	}
	if err := Write(dest, revision.Comparison{}); err == nil {
		t.Fatal("overwrote existing report")
	}
	data, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(winner.choice)) || bytes.Contains(data, []byte(loser.choice)) || !bytes.Contains(data, []byte("</html>")) {
		t.Fatal("destination did not contain only the complete winning report")
	}
	info, err := os.Lstat(dest)
	if err != nil {
		t.Fatal(err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 {
		t.Errorf("report mode %v", info.Mode())
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Errorf("extra files after race: %v (%v)", files, err)
	}
}

func TestRejectUnsafeOutput(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	if err := os.Symlink(".", "alias"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", "dangling.htm"); err != nil {
		t.Fatal(err)
	}
	for _, dest := range []string{"alias/out.html", "dangling.htm", "notes.md", "plan.md.doct.json"} {
		if err := Write(dest, revision.Comparison{}); err == nil {
			t.Errorf("published to %s", dest)
		}
	}
	if link, err := os.Readlink("dangling.htm"); err != nil || link != "missing" {
		t.Fatal("replaced dangling symlink")
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 2 {
		t.Errorf("files created on refusal: %v (%v)", files, err)
	}
}
