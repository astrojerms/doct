package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/presentation"
)

func TestDemoArgumentsBeforeRegistration(t *testing.T) {
	isolatePresentation(t)
	for _, flag := range []string{"-h", "--help"} {
		var out strings.Builder
		if err := demo([]string{flag}, &out); err != nil || !strings.Contains(out.String(), "doct demo [--json]") ||
			!strings.Contains(out.String(), "doct demo --html [--json]") {
			t.Fatalf("demo %s: %v, %q", flag, err, out.String())
		}
	}
	// Fail an unexpected handoff instead of leaving a listener running.
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	for _, args := range [][]string{
		{""}, {"-"}, {"private.md"}, {"\xff"}, {"--json=false"}, {"--json", "--json"},
		{"--help", "--json"}, {"--json", "-h"}, {"--wait"}, {"--temporary"},
		{"--asset=private.svg"}, {"--addr", "127.0.0.1:0"}, {"--title", "private"},
		{"--html", "--html"}, {"--html=false"}, {"--html", "--json", "private.html"},
		{"--html", "--addr", "127.0.0.1:0"}, {"--html", "--public-host", "private"},
	} {
		var out strings.Builder
		err := demo(args, io.MultiWriter(&out, writer))
		if err == nil || strings.Contains(err.Error(), "private") || out.Len() != 0 {
			t.Errorf("demo %q: expected rejection without disclosing inputs, got %v, %q", args, err, out.String())
		}
	}
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("help or invalid arguments touched the configuration directory: %v", err)
	}
}

func TestDemoFailedHandoffReleasesReviewWithoutChangingResume(t *testing.T) {
	isolatePresentation(t)
	// Capture everything before failing the readiness flush, including the
	// cleanup commands. The published sample must remain available by ID.
	reader, writer := io.Pipe()
	reader.Close()
	defer writer.Close()
	var out strings.Builder
	failedOutput := func() io.Writer { return bufio.NewWriterSize(io.MultiWriter(&out, writer), 64<<10) }
	if err := demo(nil, failedOutput()); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("expected a failed demo flush, got %v", err)
	}
	records, err := presentation.List()
	if err != nil || len(records) != 1 {
		t.Fatalf("expected one retained sample, got %+v, %v", records, err)
	}
	r := records[0]
	source, err := os.ReadFile(r.Path)
	if err != nil || !strings.HasPrefix(string(source), "# Try doct\n\nRetry failed jobs after 30 seconds.\n") || strings.Count(string(source), "30 seconds") != 1 {
		t.Fatalf("expected one unambiguous practice selection, got %q, %v", source, err)
	}
	if !strings.Contains(out.String(), "doct archive "+r.ReviewID+"\ndoct cleanup "+r.ReviewID+"\n") {
		t.Fatalf("missing sample-specific cleanup instructions: %q", out.String())
	}
	out.Reset()
	if err := present([]string{"resume", r.ReviewID}, nil, failedOutput()); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("failed demo handoff blocked resume: %v", err)
	}
	if !strings.Contains(out.String(), "Review: "+r.ReviewID+"\n") || strings.Contains(out.String(), "30 seconds") || strings.Contains(out.String(), "doct cleanup") {
		t.Fatalf("expected an ordinary resume, got %q", out.String())
	}
}

func TestHTMLDemoReadiness(t *testing.T) {
	for _, args := range [][]string{{"--html"}, {"--html", "--json"}, {"--json", "--html"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			isolatePresentation(t)
			config, err := os.UserConfigDir()
			if err != nil {
				t.Fatal(err)
			}
			// Fail the flush after capturing readiness, so the real listener
			// stops and the activated temporary sample remains available.
			reader, writer := io.Pipe()
			reader.Close()
			defer writer.Close()
			var out strings.Builder
			if err := demo(args, bufio.NewWriterSize(io.MultiWriter(&out, writer), 64<<10)); !errors.Is(err, io.ErrClosedPipe) {
				t.Fatalf("expected a failed readiness flush, got %v", err)
			}
			records, err := presentation.List()
			if err != nil || len(records) != 1 {
				t.Fatalf("expected one retained sample, got %+v, %v", records, err)
			}
			r := records[0]
			if !r.Temporary || filepath.Ext(r.Path) != ".html" || !strings.HasPrefix(r.Path, config+string(os.PathSeparator)) {
				t.Fatalf("expected a managed temporary HTML sample, got %+v", r)
			}
			source, err := os.ReadFile(r.Path)
			if err != nil || strings.Count(string(source), "30 seconds") != 1 {
				t.Fatalf("expected one exact practice selection in the HTML sample: %v", err)
			}
			if len(args) == 2 {
				var ready presentationReady
				if err := json.Unmarshal([]byte(out.String()), &ready); err != nil ||
					strings.Count(out.String(), "\n") != 1 || !strings.HasSuffix(out.String(), "\n") ||
					ready.Event != "review.ready" || ready.ReviewID != r.ReviewID || ready.Path != r.Path ||
					!ready.Temporary || !strings.HasPrefix(ready.URL, "http://127.0.0.1:") ||
					ready.TUI != "doct tui "+ready.URL {
					t.Fatalf("expected one HTML review.ready line, got %q (%v)", out.String(), err)
				}
			} else {
				for _, step := range []string{"Browser: http://127.0.0.1:", "How to leave feedback", "Review & send",
					"doct archive " + r.ReviewID + "\ndoct cleanup " + r.ReviewID + "\n"} {
					if !strings.Contains(out.String(), step) {
						t.Errorf("missing %q in HTML instructions: %q", step, out.String())
					}
				}
			}
		})
	}
}
