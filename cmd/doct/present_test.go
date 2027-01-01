package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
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
	"github.com/astrojerms/doct/internal/server"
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
		{"present", "--public-host", "review.example.org"}, {"resume", "id", "--cert=cert.pem", "--key=key.pem"},
		{"present", "--access=a", "--cert=c", "--key=k", "--public-host=review.example.org"},
		{"present", "--access=a", "--cert=c", "--key=k", "--public-host=review.example.org", "--addr=0.0.0.0:8443"},
		{"present", "--access=a", "--cert=c", "--key=k", "--public-host=127.0.0.1", "--addr=127.0.0.1:8443"},
		{"present", "--access=a", "--cert=c", "--key=k", "--public-host=review.example.org", "--addr=review.example.org:8443"},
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
	if err := os.Mkdir("html", 0700); err != nil {
		t.Fatal(err)
	}
	const html = "html/notes.HTmL"
	if err := os.WriteFile(html, []byte("<p>Café <em>review</em></p>\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	writePresentationSVG(t, "html/private.svg")
	for _, args := range [][]string{
		{"present", "--asset", "private.svg"},
		{"present", "--persistent", "--asset=private.svg", "-"},
		{"present", "-", "--asset", "private.svg", "--temporary"},
		{"present", "notes.md", "--temporary", "--asset=private.svg"},
		{"present", "--asset", "private.svg", "notes.md", "--persistent", "--json"},
		{"present", html, "--asset=private-missing.svg", "--json"},
		{"present", html, "--temporary", "--asset=private.svg", "--json"},
	} {
		rejectPresentationGrant(t, args...)
	}
	if _, err := os.Stat(os.Getenv("XDG_CONFIG_HOME")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed grants wrote presentation storage: %v", err)
	}
	for _, name := range []string{"notes.md", html} {
		if _, err := os.Stat(name + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("failed grant initialized review for %s: %v", name, err)
		}
	}
}

func writePresentationSVG(t *testing.T, name string) {
	t.Helper()
	const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="20" height="20"><rect width="10" height="10"/></svg>`
	if err := os.WriteFile(name, []byte(svg), 0600); err != nil {
		t.Fatal(err)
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
		{"in-place HTML with missing image", "notes.HTM", false},
		{"temporary HTML", "notes.HTM", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolatePresentation(t)
			if tc.path != "" {
				source := "# Notes"
				if tc.path == "notes.HTM" {
					source = "<h1>Notes</h1>"
				}
				if err := os.WriteFile(tc.path, []byte(source), 0600); err != nil {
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
			if tc.path == "" || tc.temporary {
				// Even an otherwise usable file next to a managed copy is not a grant.
				writePresentationSVG(t, filepath.Join(filepath.Dir(l.Path), "private.svg"))
			}
			rejectPresentationGrant(t, "resume", "--asset=private.svg", before.ReviewID, "--json")
			var out bytes.Buffer
			err = feedback([]string{"feedback", before.ReviewID, "--asset=private.svg", "--json"}, &out)
			if err == nil || !strings.Contains(err.Error(), "asset") || strings.Contains(err.Error(), "private.svg") || out.Len() != 0 {
				t.Fatalf("feedback accepted an invalid grant: %v, %q", err, out.String())
			}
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
	const md = "# A\r\n\r\nCafé: worker and worker."
	const html = "\ufeff<h1>A</h1>\r\n\r\n<p>Café: <em>worker</em> and worker.</p>"
	const mdFile, htmlFile = "design notes.md", "design notes.HTM"
	for _, tc := range []struct {
		name, file, source, basename string
		args                         []string
		temporary                    bool
	}{
		{"stdin", "", md, "review.md", nil, true},
		{"explicit-stdin", "", md, "review.md", []string{"-", "--persistent"}, false},
		{"file", mdFile, md, mdFile, []string{mdFile}, false},
		{"copy", mdFile, md, "review.md", []string{mdFile, "--temporary"}, true},
		{"HTML in place", htmlFile, html, htmlFile, []string{htmlFile}, false},
		{"HTML copy", htmlFile, html, "review.html", []string{htmlFile, "--temporary"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolatePresentation(t)
			input := iotest.ErrReader(io.ErrUnexpectedEOF)
			if tc.file == "" {
				input = strings.NewReader(tc.source)
			} else if err := os.WriteFile(tc.file, []byte(tc.source), 0600); err != nil {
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
			if ready.Event != "review.ready" || ready.Title != "--Study" || ready.Author != "Ada" || ready.Temporary != tc.temporary ||
				!filepath.IsAbs(ready.Path) || filepath.Base(ready.Path) != tc.basename {
				t.Fatalf("wrong handoff: %+v", ready)
			}
			doc, err := document.Read(ready.Path)
			if err != nil || string(doc.Markdown) != tc.source || ready.Revision != doc.Revision() {
				t.Fatalf("handoff changed the input: %v, %q, %s", err, doc.Markdown, ready.Revision)
			}
			if tc.file != "" {
				original, err := filepath.Abs(tc.file)
				if err != nil || (ready.Path == original) == tc.temporary {
					t.Fatalf("wrong binding: %s, original %s (%v)", ready.Path, original, err)
				}
			}
		})
	}
}

func TestProtectedPresentAndResumeReadiness(t *testing.T) {
	isolatePresentation(t)
	if err := os.Mkdir("notes", 0700); err != nil {
		t.Fatal(err)
	}
	const path = "notes/review.HTM"
	if err := os.WriteFile(path, []byte(`<h1>Notes</h1><img src="wire.svg" alt="Wireframe">`), 0600); err != nil {
		t.Fatal(err)
	}
	writePresentationSVG(t, "notes/wire.svg")
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	cert := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		DNSNames: []string{"localhost"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	token := rand.Text() + rand.Text()
	for name, data := range map[string][]byte{
		"cert.pem":    pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		"key.pem":     pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
		"access.json": []byte(fmt.Sprintf(`{"users":[{"name":"Reader","role":"reader","token":%q}]}`, token)),
	} {
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	launch := func(input io.Reader, args ...string) presentationReady {
		t.Helper()
		args = append(args, "--json", "--addr=127.0.0.1:0", "--public-host=localhost", "--access=access.json", "--cert=cert.pem", "--key=key.pem")
		r, w := io.Pipe()
		r.Close()
		defer w.Close()
		var out bytes.Buffer
		if err := present(args, input, io.MultiWriter(&out, w)); !errors.Is(err, io.ErrClosedPipe) {
			t.Fatalf("expected failure writing ready event, got %v", err)
		}
		var ready presentationReady
		if err := json.Unmarshal(out.Bytes(), &ready); err != nil {
			t.Fatal(err)
		}
		if ready.Event != "review.ready" || !strings.HasPrefix(ready.URL, "https://localhost:") {
			t.Fatalf("invalid protected readiness: %q", out.String())
		}
		for _, forbidden := range []string{`"tui"`, token, "access.json", "cert.pem", "key.pem", "wire.svg", "data:image/"} {
			if strings.Contains(out.String(), forbidden) {
				t.Fatalf("protected readiness contains %q", forbidden)
			}
		}
		var human bytes.Buffer
		if err := ready.print(&human, false); err != nil || strings.Contains(human.String(), "Terminal:") {
			t.Fatalf("human protected readiness advertised the terminal: %s (%v)", &human, err)
		}
		return ready
	}
	in := iotest.ErrReader(io.ErrUnexpectedEOF)
	first := launch(in, "present", path, "--asset", "wire.svg")
	resumed := launch(in, "resume", first.ReviewID, "--asset=wire.svg")
	if resumed.ReviewID != first.ReviewID || resumed.DocumentID != first.DocumentID || resumed.Revision != first.Revision {
		t.Fatalf("resumed wrong review: %v", resumed)
	}
	if err := os.Remove("notes/wire.svg"); err != nil {
		t.Fatal(err)
	}
	// A grant isn't durable and is not required to resume.
	resumed = launch(in, "resume", first.ReviewID)
	if resumed.Record != first.Record || resumed.Revision != first.Revision {
		t.Fatalf("grant-free resume changed the binding: %+v", resumed)
	}
	writePresentationSVG(t, "notes/wire.svg")
	var out bytes.Buffer
	if err := feedback([]string{"feedback", first.ReviewID, "--asset=wire.svg", "--json"}, &out); err != nil {
		t.Fatal(err)
	}
	var page presentation.Page
	if err := json.Unmarshal(out.Bytes(), &page); err != nil || page.ReviewID != first.ReviewID ||
		strings.Contains(out.String(), "wire.svg") || strings.Contains(out.String(), "data:image/") {
		t.Fatalf("wrong feedback or disclosed grant: %v, %s", err, &out)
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
		err := output.serve(ctx, lease, server.PresentationConfig{})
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
