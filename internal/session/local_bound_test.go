//go:build darwin || linux

package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/astrojerms/doct/internal/project"
	"github.com/astrojerms/doct/internal/review"
)

func boundReview(t *testing.T, storage string) (*review.Store, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "design"), 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "design", "notes.md")
	if err := os.WriteFile(path, []byte("one worker"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := LocalApply(path, Action{Op: "init"})
	if err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`{"version":1,"storage":%q,"documents":[{"path":"design/notes.md","document_id":%q}]}`, storage, r.DocumentID)
	if err := os.WriteFile(filepath.Join(root, project.Filename), []byte(config), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := project.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	if storage == project.Shared {
		if err := p.Migrate(r.DocumentID, storage); err != nil {
			t.Fatal(err)
		}
	}
	store, err := p.Store(r.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	return store, path
}

func TestBoundProjectionAndIdentity(t *testing.T) {
	for _, storage := range []string{project.Adjacent, project.Shared} {
		t.Run(storage, func(t *testing.T) {
			store, _ := boundReview(t, storage)
			id := store.DocumentID()
			editor := review.Access{Role: "editor", Name: "jo", DocumentID: id}
			comment := Action{Op: "comment", Author: "forged", Quote: "worker", Body: "private draft"}
			for _, denied := range []review.Access{
				{Role: "editor", Name: "jo", DocumentID: "other"},
				{Role: "commenter", Name: "bot", Agent: true},
				{Role: "commenter", Name: "bot", Agent: true, DocumentID: "other"},
			} {
				if v, err := BoundViewAs(store, denied); !errors.Is(err, ErrAccess) || v.Markdown != "" || v.Path != "" {
					t.Fatalf("read outside grant: %+v, %v", v, err)
				}
				if _, err := BoundApplyAs(store, comment, denied); !errors.Is(err, ErrAccess) {
					t.Fatalf("wrote outside grant: %v", err)
				}
			}
			// The authenticated name supersedes an untrusted display label;
			// direct authors must be addressable without truncation.
			comment.Author = strings.Repeat("é", MaxActorBytes/2+1)
			if _, err := BoundApplyAs(store, comment, review.Access{}); !errors.Is(err, ErrInvalid) {
				t.Fatalf("accepted oversized local author: %v", err)
			}
			r, err := BoundApplyAs(store, comment, editor)
			if err != nil || r.Thread == nil || r.DocumentID != id || r.Path != "design/notes.md" || r.Thread.Author != "jo" {
				t.Fatalf("misattributed comment: %+v, %v", r, err)
			}
			thread := r.Thread.ID
			source, err := BoundThreadsAs(store, ThreadFilter{SourceOnly: true}, editor)
			if err != nil || source.Markdown != "one worker" || source.DocumentID != id || len(source.Threads) != 0 {
				t.Fatalf("unexpected source projection: %+v, %v", source, err)
			}
			for _, op := range []string{"assign", "request"} {
				a := collaborationAction(r, op, thread)
				a.Assignee = strings.Repeat("a", MaxActorBytes+1)
				if op == "request" {
					a.Body = "Why?"
				}
				if _, err := BoundApplyAs(store, a, editor); !errors.Is(err, ErrInvalid) {
					t.Fatalf("accepted oversized %s recipient: %v", op, err)
				}
			}
			other := "other"
			status := Action{Op: "resolve", ID: thread, Revision: r.Revision, ExpectedDocumentID: &other}
			if _, err := BoundApplyAs(store, status, editor); !errors.Is(err, ErrStale) {
				t.Fatalf("ignored inspected identity: %v", err)
			}
			q := collaborationAction(r, "request", thread)
			q.Body, q.Assignee = "Why?", "sam"
			r, err = BoundApplyAs(store, q, editor)
			if err != nil {
				t.Fatal(err)
			}
			v, err := BoundCatalogViewAs(store, "inbox", editor)
			if err != nil || v.Actor == nil || v.Actor.Name != "jo" || v.DocumentID != id || v.Path != r.Path ||
				len(v.Threads) != 1 || v.Threads[0].Location.State != "attached" || len(Summary(v)[0].Outstanding) != 1 {
				t.Fatalf("lost authorized request: %+v, %v", v, err)
			}
			local := review.Access{}
			c := r.Thread.Controls[1]
			r, err = BoundApplyAs(store, Action{Op: "edit", ID: c.ID, Guard: c.Guard, Body: "current"}, local)
			if err != nil || r.Thread.Controls[1].Purge {
				t.Fatalf("workspace edit advertised purge: %+v, %v", r, err)
			}
			v, err = BoundCatalogViewAs(store, "search", editor)
			if err != nil || v.Markdown != "one worker" || v.Threads[0].Messages[0].Body != "current" {
				t.Fatalf("search projected retained text: %+v, %v", v, err)
			}
			if _, err := BoundApplyAs(store, Action{Op: "delete-thread", ID: thread, Guard: r.Thread.Controls[0].Guard}, editor); err != nil {
				t.Fatal(err)
			}
			v, err = BoundViewAs(store, local)
			if err != nil || len(v.Threads) != 0 || len(v.Trash) != 1 || v.Trash[0].Purge || v.Trash[0].Undo == "" {
				t.Fatalf("incorrect workspace trash: %+v, %v", v, err)
			}
			for _, a := range []Action{{Op: "init"}, {Op: "purge", ID: thread, Guard: v.Trash[0].Guard}} {
				if _, err := BoundApplyAs(store, a, local); !errors.Is(err, ErrDenied) {
					t.Fatalf("workspace administrative action %s: %v", a.Op, err)
				}
			}
			v, err = BoundCatalogViewAs(store, "list", editor)
			if err != nil || len(v.Threads) != 0 || len(v.Trash) != 0 {
				t.Fatalf("hidden history in catalog: %+v, %v", v, err)
			}
		})
	}
}

func TestBoundAcceptanceRevokedAfterSourcePublication(t *testing.T) {
	store, path := boundReview(t, project.Shared)
	local := review.Access{}
	r, err := BoundApplyAs(store, Action{Op: "highlight", Author: "jo", Quote: "one"}, local)
	if err != nil {
		t.Fatal(err)
	}
	agent := review.Access{Role: "proposer", Name: "sam", Agent: true, DocumentID: r.DocumentID}
	a := collaborationAction(r, "suggest", r.Thread.ID)
	replacement := "each"
	a.Replacement = &replacement
	r, err = BoundApplyAs(store, a, agent)
	if err != nil || !r.Thread.Suggestions[0].Agent {
		t.Fatalf("missing agent attribution: %+v, %v", r, err)
	}
	a = collaborationAction(r, "accept", r.Thread.Suggestions[0].ID)
	if _, err := BoundApplyAs(store, a, agent); !errors.Is(err, ErrDenied) {
		t.Fatalf("agent accepted: %v", err)
	}
	editor := review.Access{Role: "editor", Name: "jo", DocumentID: r.DocumentID, SourceWrite: true}
	editor.Active = func() bool {
		data, err := os.ReadFile(path)
		return err == nil && string(data) == "one worker"
	}
	if result, err := BoundApplyAs(store, a, editor); !errors.Is(err, ErrAccess) || result != (Result{}) {
		t.Fatalf("expired editor received a result: %+v, %v", result, err)
	}
	v, err := BoundViewAs(store, local)
	if err != nil || v.Markdown != "each worker" || v.Threads[0].Suggestions[0].Status != "accepted" {
		t.Fatalf("lost committed acceptance: %+v, %v", v, err)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("project write created an adjacent review: %v", err)
	}
}

func TestWatchBoundViewsDiscussionAndIdleRevocation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, _ := boundReview(t, project.Shared)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		active := true
		reader := review.Access{Name: "sam", Role: "reader", DocumentID: store.DocumentID(), Active: func() bool { return active }}
		var views int
		err := WatchBoundViews(ctx, store, reader, func(v View, err error) {
			if err != nil || v.Actor == nil || v.Actor.Name != "sam" || v.DocumentID != reader.DocumentID {
				t.Fatalf("wrong subscriber: %+v, %v", v, err)
			}
			views++
			if views == 1 {
				_, err := BoundApplyAs(store, Action{Op: "comment", Author: "jo", Quote: "one", Body: "How many?"}, review.Access{})
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if len(v.Threads) != 1 || v.Threads[0].Controls[0].Manage || v.Threads[0].Messages[0].Body != "How many?" {
				t.Fatalf("stale or elevated projection: %+v", v)
			}
			active = false
		})
		if !errors.Is(err, ErrAccess) || views != 2 {
			t.Fatalf("idle subscription survived revocation: %d, %v", views, err)
		}
	})
}

func TestWatchBoundViewsAcrossPublications(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, path := boundReview(t, project.Adjacent)
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		var checks, gaps, views int
		reader := review.Access{Role: "reader", Name: "sam", DocumentID: store.DocumentID()}
		reader.Active = func() bool {
			// Each attempt checks access before opening and after loading.
			// Publish at both loaded-snapshot checks, then let the next poll win.
			checks++
			if checks == 2 || checks == 4 {
				if views == 0 {
					a := Action{Op: "comment", Author: "jo", Quote: "one", Body: fmt.Sprint(checks)}
					if _, err := BoundApplyAs(store, a, review.Access{}); err != nil {
						t.Fatal(err)
					}
				} else {
					// Subsequent contention can end at identical contents.
					// A paused client still needs a freshly checked view.
					if err := os.WriteFile(path+".new", []byte("one worker"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(path+".new", path); err != nil {
						t.Fatal(err)
					}
				}
			}
			return true
		}
		err := WatchBoundViews(ctx, store, reader, func(v View, err error) {
			if err != nil {
				if !errors.Is(err, ErrSnapshotInterrupted) || v.DocumentID != "" || v.Markdown != "" || v.Threads != nil || gaps != views {
					t.Fatalf("unexpected interruption: %+v, %v", v, err)
				}
				gaps++
				return
			}
			if gaps != views+1 || v.DocumentID != reader.DocumentID || v.Markdown != "one worker" ||
				len(v.Threads) != 2 || v.Threads[1].Messages[0].Body != "4" {
				t.Fatalf("unreconciled view after %d interruptions: %+v", gaps, v)
			}
			views++
			checks = 0
			if views == 2 {
				cancel()
			}
		})
		if !errors.Is(err, context.Canceled) || views != 2 {
			t.Fatalf("watch stopped after %d views and %d interruptions: %v", views, gaps, err)
		}
	})
}

func TestWatchBoundBusyStopsWithoutNotification(t *testing.T) {
	for _, stop := range []string{"cancel", "revoke"} {
		t.Run(stop, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				store, _ := boundReview(t, project.Shared)
				limit, want := time.Second, ErrAccess
				if stop == "cancel" {
					limit, want = time.Millisecond, context.DeadlineExceeded
				}
				ctx, cancel := context.WithTimeout(t.Context(), limit)
				defer cancel()
				start := time.Now()
				reader := review.Access{Role: "reader", Name: "sam", DocumentID: store.DocumentID()}
				checks := 0
				reader.Active = func() bool {
					if time.Since(start) > 0 {
						return false
					}
					checks++
					if checks == 2 || checks == 4 {
						a := Action{Op: "comment", Author: "jo", Quote: "one", Body: "published"}
						if _, err := BoundApplyAs(store, a, review.Access{}); err != nil {
							t.Fatal(err)
						}
					}
					return true
				}
				err := WatchBound(ctx, store, reader, func() { t.Fatal("unverified invalidation") })
				if !errors.Is(err, want) {
					t.Fatalf("busy watch returned %v, want %v", err, want)
				}
			})
		})
	}
}

func TestWatchBoundViewsReconcilesIndependentRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, path := boundReview(t, project.Adjacent)
		ctx, cancel := context.WithTimeout(t.Context(), 31*time.Second)
		defer cancel()
		var displayed string
		err := WatchBoundViews(ctx, store, review.Access{}, func(v View, err error) {
			if err != nil || v.DocumentID != store.DocumentID() || v.Markdown != "one worker" {
				t.Fatalf("unexpected watch snapshot: %+v, %v", v, err)
			}
			if displayed == "truncated" {
				displayed = v.Markdown
				cancel()
				return
			}
			// A focus refresh sees a partial editor save. The source returns
			// to the watcher's baseline before the next poll, then stays idle.
			if err := os.WriteFile(path, []byte("truncated"), 0600); err != nil {
				t.Fatal(err)
			}
			refresh, err := BoundViewAs(store, review.Access{})
			if err != nil {
				t.Fatal(err)
			}
			displayed = refresh.Markdown
			if err := os.WriteFile(path, []byte(v.Markdown), 0600); err != nil {
				t.Fatal(err)
			}
		})
		if !errors.Is(err, context.Canceled) || displayed != "one worker" {
			t.Fatalf("left intermediate source on screen: %q, %v", displayed, err)
		}
	})
}

func TestWatchBoundStopsOnSubstitution(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		store, path := boundReview(t, project.Adjacent)
		other := localDocument(t, "replacement")
		if _, err := LocalApply(other, Action{Op: "init"}); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
		defer cancel()
		notices := 0
		err := WatchBound(ctx, store, review.Access{}, func() {
			notices++
			if err := os.Rename(other+".doct.json", path+".doct.json"); err != nil {
				t.Fatal(err)
			}
		})
		if err == nil || errors.Is(err, context.DeadlineExceeded) || notices != 1 {
			t.Fatalf("replacement reached subscriber: %d, %v", notices, err)
		}
		v, err := LocalView(path)
		if err != nil {
			t.Fatal(err)
		}
		if v, err := BoundThreadsAs(store, ThreadFilter{SourceOnly: true}, review.Access{}); err == nil || v.Markdown != "" {
			t.Fatalf("source-only read bypassed substituted sidecar: %+v, %v", v, err)
		}
		a := Action{Op: "highlight", Author: "jo", Quote: "one", Revision: "old"}
		if _, err := BoundApplyAs(store, a, review.Access{}); err == nil || strings.Contains(err.Error(), v.Revision) {
			t.Fatalf("substituted revision disclosed: %v", err)
		}
		a.Revision = v.Revision
		if _, err := BoundApplyAs(store, a, review.Access{}); err == nil {
			t.Fatal("highlight retargeted to another initialized review")
		}
	})
}
