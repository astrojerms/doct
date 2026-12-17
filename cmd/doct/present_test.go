package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/presentation"
)

func TestPresentationRejectsArgumentsBeforeInput(t *testing.T) {
	isolatePreferences(t)
	for _, args := range [][]string{
		{"present", ""}, {"present", "-", "a.md"}, {"present", "a.md", "b.md"},
		{"present", "--temporary", "--persistent"}, {"present", "--persistent", "--persistent"},
		{"present", "--title"}, {"present", "--title", "--wait"}, {"present", "--title=A", "--title=B"},
		{"present", "--author= "}, {"present", "--author", "\xff"}, {"present", "--addr="},
		{"present", "--host-activity"}, {"present", "--host-activity= "}, {"present", "--host-activity", "--wait"},
		{"present", "--host-activity=one", "--host-activity=two"},
		{"present", "--wait=false"}, {"present", "--json", "--json"}, {"present", "--wait", "--wait"},
		{"present", "--access", "secret"}, {"present", "https://example.org/a.md"},
		{"present", "--asset"}, {"present", "--asset="}, {"present", "--asset", "--json"},
		{"present", "--asset", "-"}, {"present", "--asset=\xff"},
		{"present", "file.md", "--asset", "a.png", "-"}, {"present", "--asset=a.png", "one.md", "two.md"},
		{"resume"}, {"resume", "-"}, {"resume", "id", "--title", "other"},
		{"resume", "id", "--author=other"}, {"resume", "id", "--temporary"},
	} {
		in := strings.NewReader("# Private")
		var out bytes.Buffer
		if err := present(args, in, &out); err == nil || out.Len() != 0 || in.Len() != int(in.Size()) {
			t.Errorf("%q: want rejection before reading or announcing, got %v, %q, %d unread bytes", args, err, out.String(), in.Len())
		}
	}
}

func presentationHome(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	// Let doct create a private config directory even under umask 0002.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	return home
}

func isolatePresentation(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("presentations require Linux or macOS")
	}
	presentationHome(t)
	t.Setenv("DOCT_AUTHOR", "")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
}

func rejectPresentationGrant(t *testing.T, args ...string) {
	t.Helper()
	in := strings.NewReader("Private stdin")
	var out bytes.Buffer
	// Abort an unexpected ready event rather than leave a server running.
	r, w := io.Pipe()
	r.Close()
	defer w.Close()
	err := present(args, in, io.MultiWriter(&out, w))
	if err == nil || !strings.Contains(err.Error(), "asset") || strings.Contains(err.Error(), "private.svg") ||
		out.Len() != 0 || in.Len() != int(in.Size()) {
		t.Fatalf("expected private rejection before reading or announcing: %v, %q, %d unread bytes", err, out.String(), in.Len())
	}
}

func TestPresentationGrantsFailBeforeInitialization(t *testing.T) {
	isolatePresentation(t)
	if err := os.WriteFile("notes.md", []byte("# Notes"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"present", "--asset", "private.svg"},
		{"present", "--persistent", "--asset=private.svg", "-"},
		{"present", "-", "--asset", "private.svg", "--temporary"},
		{"present", "notes.md", "--temporary", "--asset=private.svg"},
		{"present", "--asset", "private.svg", "notes.md", "--persistent", "--json"},
	} {
		rejectPresentationGrant(t, args...)
	}
	if records, err := presentation.List(); err != nil || len(records) != 0 {
		t.Fatalf("failed grants registered a presentation: %+v, %v", records, err)
	}
	if _, err := os.Stat("notes.md.doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed grant initialized review: %v", err)
	}
}

func TestResumeGrantsLeaveArchivedPresentationInactive(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		temporary  bool
	}{
		{"temporary stdin", "", true},
		{"persistent stdin", "", false},
		{"in-place file with missing image", "notes.md", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolatePresentation(t)
			if tc.path != "" {
				if err := os.WriteFile(tc.path, []byte("# Notes"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			l, err := presentation.Create(tc.path, strings.NewReader("# Notes"), "", "", tc.temporary)
			if err != nil {
				t.Fatal(err)
			}
			if err := l.Close(); err != nil {
				t.Fatal(err)
			}
			before, err := presentation.Archive(l.ReviewID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.path == "" {
				// A real, otherwise usable file beside a managed copy is
				// not an invitation to share part of private storage.
				svg := `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`
				if err := os.WriteFile(filepath.Join(filepath.Dir(l.Path), "private.svg"), []byte(svg), 0600); err != nil {
					t.Fatal(err)
				}
			}
			rejectPresentationGrant(t, "resume", "--asset=private.svg", before.ReviewID, "--json")
			if records, err := presentation.List(); err != nil || len(records) != 1 || records[0] != before {
				t.Fatalf("failed grant changed the registration: %+v, %v", records, err)
			}
			resumed, err := presentation.Resume(before.ReviewID)
			if err != nil {
				t.Fatalf("failed grant prevented ordinary resume: %v", err)
			}
			if err := resumed.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPresentationActivityReadiness(t *testing.T) {
	isolatePresentation(t)
	const name = "private-worker-state"
	if err := os.Mkdir(name, 0700); err != nil {
		t.Fatal(err)
	}
	// Stop after the complete ready line. Even a failed handoff must
	// release the serving lease and allow an independent resume.
	launch := func(args ...string) presentationReady {
		t.Helper()
		r, w := io.Pipe()
		r.Close()
		defer w.Close()
		var out bytes.Buffer
		err := present(append(args, "--json"), strings.NewReader("Review"), io.MultiWriter(&out, w))
		if !errors.Is(err, io.ErrClosedPipe) || strings.Contains(out.String(), name) {
			t.Fatalf("handoff: %v, %s", err, out.Bytes())
		}
		var ready presentationReady
		if err := json.Unmarshal(out.Bytes(), &ready); err != nil {
			t.Fatal(err)
		}
		if ready.Instance == "" && bytes.Contains(out.Bytes(), []byte(`"instance"`)) {
			t.Fatal("manual ready format included instance")
		}
		return ready
	}
	first := launch("present", "--host-activity", name)
	second := launch("resume", first.ReviewID, "--host-activity="+name)
	manual := launch("resume", first.ReviewID)
	if first.Instance == "" || second.Instance == "" || first.Instance == second.Instance ||
		manual.Instance != "" || first.Record != second.Record || first.Record != manual.Record {
		t.Fatalf("activity binding crossed launches: %+v, %+v, %+v", first, second, manual)
	}
}

func TestPresentationRejectsUnsafeActivityBeforeInput(t *testing.T) {
	isolatePresentation(t)
	const name = "private-worker-state"
	if err := os.Mkdir(name, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, 0755); err != nil {
		t.Fatal(err)
	}
	in := strings.NewReader("Private input")
	var out bytes.Buffer
	err := present([]string{"present", "--host-activity", name}, io.MultiReader(in, iotest.ErrReader(io.ErrUnexpectedEOF)), &out)
	if err == nil || !strings.Contains(err.Error(), "--host-activity") || strings.Contains(err.Error(), name) ||
		in.Len() != int(in.Size()) || out.Len() != 0 {
		t.Fatalf("expected private rejection before launch: %v, %s", err, out.Bytes())
	}
}

func TestPresentationFailedPipeDoesNotPresentPrefix(t *testing.T) {
	isolatePresentation(t)
	input := io.MultiReader(strings.NewReader("# Valid prefix\r\n"), iotest.ErrReader(io.ErrUnexpectedEOF))
	var out bytes.Buffer
	if err := present([]string{"present", "--json"}, input, &out); err == nil || out.Len() != 0 {
		t.Fatalf("read failure announced a review: %v, %q", err, out.String())
	}
	if sessions, err := presentation.List(); err != nil || len(sessions) != 0 {
		t.Fatalf("sessions after read failure: %v, %v", sessions, err)
	}
}

func TestPresentationInputsAndFailedHandoff(t *testing.T) {
	const source = "# A\r\n\r\nCafé: worker and worker."
	const file = "design notes.md"
	for _, tc := range []struct {
		name             string
		args             []string
		stdin, temporary bool
	}{
		{"stdin", nil, true, true},
		{"explicit-stdin", []string{"-", "--persistent"}, true, false},
		{"file", []string{file}, false, false},
		{"copy", []string{file, "--temporary"}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolatePresentation(t)
			input := iotest.ErrReader(io.ErrUnexpectedEOF)
			if tc.stdin {
				input = strings.NewReader(source)
			} else if err := os.WriteFile(file, []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
			// Capture the handoff, but fail the write so --wait must stop
			// without asking for feedback or printing another destination.
			reader, writer := io.Pipe()
			reader.Close()
			defer writer.Close()
			var out bytes.Buffer
			args := append([]string{"present", "--json", "--wait", "--title=--Study", "--author", "Ada"}, tc.args...)
			err := present(args, input, io.MultiWriter(&out, writer))
			if !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("want handoff failure, got %v", err)
			}
			var ready presentationReady
			if err := json.Unmarshal(out.Bytes(), &ready); err != nil {
				t.Fatal(err)
			}
			if ready.Event != "review.ready" || ready.Title != "--Study" || ready.Author != "Ada" || ready.Temporary != tc.temporary || !filepath.IsAbs(ready.Path) {
				t.Fatalf("wrong handoff: %+v", ready)
			}
			doc, err := document.Read(ready.Path)
			if err != nil || string(doc.Markdown) != source || ready.Revision != doc.Revision() {
				t.Fatalf("handoff changed the input: %v, %q, %s", err, doc.Markdown, ready.Revision)
			}
			if !tc.stdin {
				original, err := filepath.Abs(file)
				if err != nil || (ready.Path == original) == tc.temporary {
					t.Fatalf("wrong binding: %s, original %s (%v)", ready.Path, original, err)
				}
			}
		})
	}
}

func TestPresentationFlushAndCancelStalledOutput(t *testing.T) {
	isolatePresentation(t)
	lease, err := presentation.Prepare("", strings.NewReader("Text"), "Title", "Ada", true)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	reader, writer := io.Pipe()
	defer reader.Close()
	output := presentationOutput{out: bufio.NewWriterSize(writer, 64<<10), wait: true, asJSON: true}
	done := make(chan error, 1)
	go func() {
		err := output.serve(ctx, lease, "")
		writer.CloseWithError(err)
		done <- err
	}()
	// A single byte proves readiness was flushed. Don't drain the rest:
	// the blocked writer cannot make progress until the reader closes.
	var first [1]byte
	_, readErr := io.ReadFull(reader, first[:])
	cancel()
	select {
	case err := <-done:
		if readErr != nil || first[0] != '{' || !errors.Is(err, context.Canceled) {
			t.Fatalf("expected flushed JSON and cancellation; got %q, %v, %v", first, readErr, err)
		}
	case <-time.After(3 * time.Second):
		reader.Close()
		<-done
		t.Fatal("a stalled pipe prevented shutdown")
	}
}

func TestPresentationHumanLabelsCannotForgeDestinations(t *testing.T) {
	ready := presentationReady{
		Record: presentation.Record{
			Title: "Study\nTerminal: doct tui bad", Author: "Ada\x1b[2J", Path: "/tmp/\rBrowser: bad.md",
		},
		URL: "http://127.0.0.1:7331", TUI: "doct tui http://127.0.0.1:7331",
	}
	var out bytes.Buffer
	if err := ready.print(&out, false); err != nil {
		t.Fatal(err)
	}
	text := out.String()
	if strings.Count(text, "\nTerminal: ") != 1 || strings.Count(text, "\nBrowser: ") != 1 || !strings.Contains(text, "\nTerminal: "+ready.TUI+"\n") {
		t.Fatalf("unsafe or missing destination: %q", text)
	}
	for _, label := range []string{ready.Title, ready.Author, ready.Path} {
		if !strings.Contains(text, strconv.Quote(label)) || strings.Contains(text, label) {
			t.Fatalf("unescaped or missing label %q in %q", label, text)
		}
	}
}
