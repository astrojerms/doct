package workspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/astrojerms/doct/internal/catalog"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/insight"
	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/question"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/workspace"
)

func bind(t *testing.T, c *workspace.Client, id string) *workspace.Document {
	t.Helper()
	d, err := c.Bind(id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestLocalScopeAndConflictingInspections(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires descriptor-relative workspace operations")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{"one/notes.md", "two/notes.md"}
	var ids []string
	for _, label := range paths {
		name := filepath.Join(root, label)
		if err := os.Mkdir(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte("same"), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := session.LocalApply(name, session.Action{Op: "init"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.DocumentID)
	}
	if err := project.Init(root, paths); err != nil {
		t.Fatal(err)
	}
	allow := []string{ids[0]}
	c, err := workspace.OpenMCP(root, "sam", "commenter", allow)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	allow[0] = ids[1] // caller mutation cannot change a running launch
	ctx := t.Context()
	if _, err := c.Bind(ids[1]); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("out-of-scope binding: %v", err)
	}
	page, err := c.Query(ctx, catalog.Query{Op: "search", Query: "same"})
	if err != nil || len(page.Matches) != 1 || page.Matches[0].DocumentID != ids[0] || page.Matches[0].Path != paths[0] {
		t.Fatalf("scope expanded or retargeted: %+v %v", page, err)
	}
	owner, err := workspace.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	a, b := bind(t, owner, ids[0]), bind(t, owner, ids[1])
	v, err := a.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range []*workspace.Document{a, bind(t, c, ids[0])} {
		if _, err := doc.Presence(ctx, v, "join", "sam", ""); !errors.Is(err, session.ErrDenied) {
			t.Errorf("local or MCP presence: %v", err)
		}
	}
	post := session.Action{Op: "comment", Quote: "same", Author: "forged", Body: "question"}
	for _, partial := range []session.View{{QuestionScan: question.Complete}, {Questions: []question.Question{}}} {
		if _, err := a.Apply(ctx, partial, post); !errors.Is(err, session.ErrStale) {
			t.Fatalf("incomplete question snapshot treated as an unguarded write: %v", err)
		}
	}
	if _, err := b.Apply(ctx, v, post); !errors.Is(err, session.ErrStale) {
		t.Fatalf("second document accepted first view: %v", err)
	}
	other := post
	other.ExpectedDocumentID = &ids[1]
	if _, err := a.Apply(ctx, v, other); !errors.Is(err, session.ErrStale) {
		t.Fatalf("overwrote inspected ID: %v", err)
	}
	if _, err := bind(t, c, ids[0]).Apply(ctx, session.View{}, post); err != nil {
		t.Fatal(err)
	}
	updated, err := a.Read(ctx)
	if err != nil || len(updated.Threads) != 1 || updated.Threads[0].Messages[0].Author != "sam" {
		t.Fatalf("wrong discussion or trusted actor: %+v %v", updated, err)
	}
	if other, err := b.Read(ctx); err != nil || len(other.Threads) != 0 {
		t.Fatalf("write escaped to equal source: %+v %v", other, err)
	}
	if err := os.WriteFile(filepath.Join(root, paths[0]), []byte("still same"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Apply(ctx, v, post); !errors.Is(err, session.ErrStale) {
		t.Fatalf("did not guard the displayed revision: %v", err)
	}
}

func TestWorkspaceAnswerVisibilityAndLinks(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("requires descriptor-relative workspace operations")
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const quote = "~~~doct-question\nversion: 1\nid: next\nkind: clarify\nprompt: What next?\n~~~"
	doc := document.Snapshot{Path: filepath.Join(root, "plan.md"), Markdown: []byte(quote)}
	if err := os.WriteFile(doc.Path, doc.Markdown, 0600); err != nil {
		t.Fatal(err)
	}
	q, err := question.Parse(quote)
	if err != nil {
		t.Fatal(err)
	}
	a := question.Answer{QuestionID: q.ID, Digest: q.Digest, Kind: q.Kind, Value: question.Value{Data: "Pause rollout @sam"}}
	var id string
	if err := review.Update(doc, func(f *review.File) error {
		id = f.DocumentID
		_, _, err := f.Submit(doc, review.Submission{
			ReviewID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", SubmissionID: "workspace-answer-01", Author: "Jo", Instance: "listener",
			DocumentID: f.DocumentID, Revision: doc.Revision(), Comments: []review.DraftComment{{Quote: quote, Answer: &a}},
		}, func(int) (string, int) { return "preamble", 0 })
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := project.Init(root, []string{"plan.md"}); err != nil {
		t.Fatal(err)
	}
	c, err := workspace.OpenMCP(root, "sam", "reader", []string{id})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx := t.Context()
	search := catalog.Query{Op: "search", Query: "Pause rollout"}
	result, err := c.Query(ctx, search)
	if err != nil || len(result.Matches) != 1 {
		t.Fatalf("search for current answer message: %+v, %v", result, err)
	}
	m := result.Matches[0]
	d := bind(t, c, m.DocumentID)
	v, err := d.Read(ctx)
	if err != nil || len(v.Questions) != 1 || len(v.Threads) != 1 || v.Threads[0].AnswerSelection == nil ||
		v.Threads[0].AnswerSelection.Stale || v.Threads[0].Messages[0].Answer.Value.Data != a.Value.Data {
		t.Fatalf("reader lost the current answer: %v", err)
	}
	if target, err := catalog.Follow(v, m.Fragment); err != nil || target.MessageID != v.Threads[0].Messages[0].ID {
		t.Fatalf("search did not resolve to the original answer: %+v, %v", target, err)
	}
	if inbox, err := c.Query(ctx, catalog.Query{Op: "inbox", As: "sam"}); err != nil || len(inbox.Matches) != 0 {
		t.Fatalf("untrusted choice produced a mention: %+v, %v", inbox, err)
	}
	if err := review.Update(doc, func(f *review.File) error {
		c := f.Controls(&f.Threads[0], review.Access{})[1]
		_, err := f.Manage("delete", c.ID, c.Guard, "", "", review.Access{})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if result, err := c.Query(ctx, search); err != nil || len(result.Matches) != 0 {
		t.Fatalf("withdrawn answer still searchable: %+v, %v", result, err)
	}
	v, err = d.Read(ctx)
	if err != nil || v.Threads[0].AnswerSelection != nil || v.Threads[0].Messages[0].Answer != nil {
		t.Fatalf("reader retained a withdrawn answer: %v", err)
	}
	if _, err := catalog.Follow(v, m.Fragment); !errors.Is(err, catalog.ErrUnavailable) {
		t.Fatalf("withdrawn answer link resolves: %v", err)
	}
}

func live(t *testing.T, handler http.HandlerFunc) *workspace.Client {
	t.Helper()
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	s := httptest.NewServer(handler)
	t.Cleanup(s.Close)
	c, err := workspace.Open(s.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

const snapshot = `{"path":"dir/notes.md","document_id":"A","instance":"live","revision":"r","markdown":"same","threads":[]}`

func TestWorkspaceRejectsSubstitutedReceiptWithoutRetry(t *testing.T) {
	for _, response := range []string{
		`{"document_id":"B","instance":"live","revision":"r","path":"dir/notes.md"}`,
		`{"document_id":"A","instance":"restarted","revision":"r","path":"dir/notes.md"}`,
		`{"document_id":"A","instance":"live","revision":"other","path":"dir/notes.md"}`,
		`{"document_id":"A","instance":"live","revision":"r","path":"else/notes.md"}`,
	} {
		var writes atomic.Int32
		c := live(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/d/A/api/document":
				fmt.Fprint(w, snapshot)
			case "/d/A/api/threads":
				writes.Add(1)
				var body struct {
					session.Action
					DocumentID string `json:"document_id"`
				}
				if json.NewDecoder(r.Body).Decode(&body) != nil || body.DocumentID != "A" || body.Instance != "live" ||
					body.Revision != "r" || body.ExpectedDocumentID != nil || body.Guard != "guard" {
					t.Errorf("missing independent workspace guards: %+v", body)
				}
				fmt.Fprint(w, response)
			default:
				t.Errorf("unexpected endpoint %s", r.URL)
			}
		})
		d := bind(t, c, "A")
		result, err := d.Apply(t.Context(), session.View{}, session.Action{Op: "delete-thread", ID: "t", Guard: "guard"})
		if !errors.Is(err, session.ErrAccess) || result.DocumentID != "" || writes.Load() != 1 {
			t.Fatalf("accepted or replayed %s: %+v, %v", response, result, err)
		}
	}
}

func TestUnavailableReviewDoesNotRetargetOtherBindings(t *testing.T) {
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.RequestURI {
		case "/api/workspace":
			fmt.Fprint(w, `{"instance":"live","documents":[{"path":"dir/notes.md","document_id":"A","revision":"r"}],"matches":[]}`)
		case "/d/A/api/document":
			fmt.Fprint(w, snapshot)
		case "/d/B/api/document":
			http.Error(w, "private diagnostic", http.StatusNotFound)
		case "/d/A/api/threads":
			var body struct {
				session.Action
				DocumentID string `json:"document_id"`
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.DocumentID != "A" || body.ExpectedDocumentID == nil ||
				*body.ExpectedDocumentID != "A" || body.Instance != "live" || body.Revision != "r" {
				t.Errorf("post lost its original view: %+v", body)
			}
			fmt.Fprint(w, `{"path":"dir/notes.md","document_id":"A","instance":"live","revision":"r","thread":{"id":"new"}}`)
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
		}
	})
	ctx := t.Context()
	tree, err := c.Query(ctx, catalog.Query{Op: "list"})
	if err != nil || len(tree.Documents) != 1 {
		t.Fatalf("catalog: %+v, %v", tree, err)
	}
	a := bind(t, c, tree.Documents[0].DocumentID)
	v, err := a.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bind(t, c, "B").Read(ctx); !errors.Is(err, catalog.ErrUnavailable) || strings.Contains(err.Error(), "private") {
		t.Fatalf("unavailable review disclosed diagnostics or revoked login: %v", err)
	}
	post := session.Action{Op: "comment", Quote: "same", Body: "question", Author: "jo"}
	result, err := a.Apply(ctx, v, post)
	if err != nil || result.DocumentID != "A" || result.Thread == nil || result.Thread.ID != "new" {
		t.Fatalf("lost original binding after another review became unavailable: %+v, %v", result, err)
	}
}

func TestWorkspaceBusyReadsDoNotReplayWrites(t *testing.T) {
	var writes atomic.Int32
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/d/A/api/document":
			fmt.Fprint(w, snapshot)
			return
		case "/d/A/api/threads":
			writes.Add(1)
		case "/api/workspace":
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		fmt.Fprint(w, `{"error":"private diagnostic"}`)
	})
	ctx := t.Context()
	for _, q := range []catalog.Query{{Op: "list"}, {Op: "search", Query: "same"}} {
		if _, err := c.Query(ctx, q); !errors.Is(err, session.ErrSnapshotInterrupted) {
			t.Errorf("%s busy query misreported: %v", q.Op, err)
		}
	}
	doc := bind(t, c, "A")
	v, err := doc.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	_, err = doc.Apply(ctx, v, session.Action{Op: "reply", ID: "t", Body: "answer", Author: "jo"})
	if err == nil || errors.Is(err, session.ErrSnapshotInterrupted) || writes.Load() != 1 {
		t.Fatalf("busy write treated as a retryable read: %v, attempts %d", err, writes.Load())
	}
}

func TestWorkspaceWatchRevalidatesAfterBusySnapshot(t *testing.T) {
	var reads atomic.Int32
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/d/A/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"document_id\":\"A\",\"instance\":\"live\"}\n\n")
		case "/d/A/api/document":
			if reads.Add(1) == 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			fmt.Fprint(w, snapshot)
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	doc := bind(t, c, "A")
	if _, err := doc.Read(ctx); err != nil {
		t.Fatal(err)
	}
	var observed []string
	err := doc.Watch(ctx, func(v session.View, err error) {
		if errors.Is(err, workspace.ErrDisconnected) && v.DocumentID == "" {
			observed = append(observed, "gap")
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		observed = append(observed, v.DocumentID)
		cancel()
	})
	if !errors.Is(err, context.Canceled) || !slices.Equal(observed, []string{"gap", "A"}) || reads.Load() != 3 {
		t.Fatalf("watch failed to recover its binding: %v, %v, reads %d", err, observed, reads.Load())
	}
}

func TestWorkspaceWatchPinsFirstEventBeforeBusyRead(t *testing.T) {
	before, err := insight.Changes(session.View{DocumentID: "A", Markdown: "before"}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, since, nextEvent, nextView string
		wantReads                        int32
	}{
		{"fresh replacement", "", "other", "other", 1},
		{"resume replacement", before.Cursor, "other", "other", 1},
		{"resume substituted snapshot", before.Cursor, "live", "other", 2},
		{"resume same instance", before.Cursor, "live", "live", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var events, reads atomic.Int32
			c := live(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/d/A/api/events":
					instance := "live"
					if events.Add(1) > 1 {
						instance = tc.nextEvent
					}
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprintf(w, "data: {\"document_id\":\"A\",\"instance\":%q}\n\n", instance)
				case "/d/A/api/document":
					if reads.Add(1) == 1 {
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					fmt.Fprint(w, strings.Replace(snapshot, "live", tc.nextView, 1))
				default:
					t.Errorf("unexpected endpoint %s", r.URL)
				}
			})
			ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
			defer cancel()
			stop := errors.New("received delta")
			var got insight.Delta
			err := insight.WatchBound(ctx, bind(t, c, "A"), tc.since, func(d insight.Delta) error {
				got = d
				return stop
			})
			if tc.nextView == "live" {
				if !errors.Is(err, stop) || got.DocumentID != "A" || len(got.Sections) != 1 || got.Sections[0].Markdown != "same" {
					t.Fatalf("did not catch up: %+v, %v", got, err)
				}
			} else if !errors.Is(err, session.ErrAccess) || got.Cursor != "" {
				t.Fatalf("watch crossed instances: %+v, %v", got, err)
			}
			if reads.Load() != tc.wantReads {
				t.Fatalf("got %d reads, want %d", reads.Load(), tc.wantReads)
			}
		})
	}
}

func TestWorkspaceFirstEventGuardsConcurrentQuery(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/d/A/api/events":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"document_id\":\"A\",\"instance\":\"live\"}\n\n")
		case "/d/A/api/document":
			close(started)
			select {
			case <-release:
				fmt.Fprint(w, snapshot)
			case <-r.Context().Done():
			}
		case "/api/workspace":
			fmt.Fprint(w, `{"instance":"other","documents":[],"matches":[]}`)
		default:
			t.Errorf("unexpected endpoint %s", r.URL)
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	doc := bind(t, c, "A")
	done := make(chan error, 1)
	go func() {
		done <- doc.Watch(ctx, func(v session.View, err error) {
			t.Errorf("unexpected delivery: %+v, %v", v, err)
			cancel()
		})
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// An event authenticates no actor, even for an anonymous open session.
	v := session.View{Path: "dir/notes.md", DocumentID: "A", Instance: "live", Revision: "r", Markdown: "same"}
	post := session.Action{Op: "comment", Quote: "same", Body: "question", Author: "jo"}
	if _, err := doc.Apply(ctx, v, post); !errors.Is(err, session.ErrStale) {
		t.Errorf("event alone authorized a supplied view: %v", err)
	}
	result, err := c.Query(ctx, catalog.Query{Op: "list"})
	close(release)
	if !errors.Is(err, session.ErrAccess) || result.Instance != "" {
		t.Errorf("concurrent query switched instances: %+v, %v", result, err)
	}
	if err := <-done; !errors.Is(err, session.ErrAccess) {
		t.Fatalf("watch survived revocation: %v", err)
	}
}

func TestWorkspaceWatchDistinguishesInterruptedAndInvalidEvents(t *testing.T) {
	for _, complete := range []bool{false, true} {
		c := live(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, `data: {"document_id":`)
			if complete {
				fmt.Fprint(w, "\n\n")
			}
		})
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		err := bind(t, c, "A").Watch(ctx, func(v session.View, err error) {
			if complete || !errors.Is(err, workspace.ErrDisconnected) || v.DocumentID != "" {
				t.Errorf("unexpected event (complete=%t): %+v, %v", complete, v, err)
			}
			cancel()
		})
		cancel()
		if complete && !errors.Is(err, session.ErrAccess) || !complete && !errors.Is(err, context.Canceled) {
			t.Errorf("wrong watch termination (complete=%t): %v", complete, err)
		}
	}
}

func TestWorkspaceInvalidationChecksBothIdentities(t *testing.T) {
	for _, stale := range []string{`{"document_id":"B","instance":"live"}`, `{"document_id":"A","instance":"other"}`} {
		var reads atomic.Int32
		c := live(t, func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/d/A/api/events":
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprintf(w, "data: {\"document_id\":\"A\",\"instance\":\"live\"}\n\ndata: %s\n\n", stale)
			case "/d/A/api/document":
				reads.Add(1)
				fmt.Fprint(w, snapshot)
			default:
				t.Errorf("unexpected endpoint %s", r.URL)
			}
		})
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		var ids []string
		err := bind(t, c, "A").Watch(ctx, func(v session.View, err error) { ids = append(ids, v.DocumentID) })
		cancel()
		if !errors.Is(err, session.ErrAccess) || !slices.Equal(ids, []string{"A"}) || reads.Load() != 1 {
			t.Fatalf("stale invalidation %s triggered another view: %v %v", stale, ids, err)
		}
	}
}

func TestWorkspaceLateSuccessCannotRestoreAccess(t *testing.T) {
	ready, release := make(chan struct{}), make(chan struct{})
	c := live(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/workspace" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		close(ready)
		select {
		case <-release:
			fmt.Fprint(w, snapshot)
		case <-r.Context().Done():
		}
	})
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	d := bind(t, c, "A")
	done := make(chan error, 1)
	go func() {
		v, err := d.Read(ctx)
		if v.Markdown != "" {
			err = errors.New("late disclosure")
		}
		done <- err
	}()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	_, err := c.Query(ctx, catalog.Query{Op: "list"})
	close(release)
	if readErr := <-done; !errors.Is(err, session.ErrAccess) || !errors.Is(readErr, session.ErrAccess) {
		t.Fatalf("revocation lost: %v, late read: %v", err, readErr)
	}
}

func TestWorkspaceQueryRejectsOutOfScopeRowsAndLinks(t *testing.T) {
	for _, id := range []string{"B", "A"} {
		c := live(t, func(w http.ResponseWriter, r *http.Request) {
			var q catalog.Query
			if r.Method != http.MethodPost || r.RequestURI != "/api/workspace" || json.NewDecoder(r.Body).Decode(&q) != nil ||
				q.Query != "private query" || !slices.Equal(q.Allow, []string{"A"}) {
				t.Error("query scope missing from POST body or leaked to URL")
			}
			fmt.Fprintf(w, `{"instance":"live","documents":[],"matches":[{"document_id":%q,"revision":"r","path":"notes.md","kind":"thread","thread_id":"t","fragment":"#thread?document=B&thread=t","snippet":"restricted"}]}`, id)
		})
		page, err := c.Query(t.Context(), catalog.Query{Op: "search", Query: "private query", Allow: []string{"A"}})
		if !errors.Is(err, session.ErrAccess) || strings.Contains(err.Error(), "restricted") || len(page.Matches) != 0 {
			t.Fatalf("untrusted scope in result: %+v %v", page, err)
		}
	}
}
