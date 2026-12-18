package session

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRemoteDecisionRequiresExplicitIntent(t *testing.T) {
	var reads, writes atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/document":
			reads.Add(1)
			fmt.Fprint(w, `{"instance":"current","document_id":"d","revision":"fresh","actor":{"name":"Pat","role":"editor","source_write":true},"threads":[{"id":"t","controls":[{"id":"t","guard":"fresh"}],"suggestions":[{"id":"p"}]}]}`)
		case "/api/threads":
			writes.Add(1)
			var a Action
			if err := json.NewDecoder(r.Body).Decode(&a); err != nil || a.ExpectedDocumentID == nil || *a.ExpectedDocumentID != "d" || a.Instance != "current" || a.Guard != "inspected" || a.Revision != "selected" {
				t.Error("client silently replaced the selected diff or omitted session guards")
			}
			w.WriteHeader(http.StatusConflict)
		default:
			t.Error("unexpected session request")
		}
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	for _, a := range []Action{
		{Op: "accept", ID: "p", Revision: "selected"},
		{Op: "accept", ID: "p", Guard: "inspected"},
		{Op: "complete", ID: "q", Body: "evidence"},
		{Op: "approve", ID: "q", Body: "evidence"},
	} {
		if _, err := Apply(t.Context(), s.URL, a); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s inferred missing intent: %v", a.Op, err)
		}
	}
	_, err := Apply(t.Context(), s.URL, Action{Op: "accept", ID: "p", Guard: "inspected", Revision: "selected"})
	if !errors.Is(err, ErrStale) || reads.Load() != 1 || writes.Load() != 1 {
		t.Fatalf("expected one guarded conflict without replay: %v (%d reads, %d writes)", err, reads.Load(), writes.Load())
	}
}

func TestRemoteDecisionEvidence(t *testing.T) {
	req := reviewRequest()
	var proposal atomic.Value
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		thread := `{"id":"t","suggestions":[{"id":"s",` + proposal.Load().(string) + `}]}`
		fmt.Fprintf(w, `{"revision":%q,"instance":"i","document_id":"A","path":"x.md",`, req.Revision)
		if r.Method == "GET" {
			// Older text-only listeners can include browser fields and
			// opaque message IDs even in a source response.
			fmt.Fprintf(w, `"markdown":"é\r\né","comment_html":{"A/β":"ok"},"threads":[%s]}`, thread)
		} else {
			fmt.Fprintf(w, `"thread":%s}`, thread)
		}
	})
	a := Action{Op: "reply", ID: "t", Body: "hello", Revision: req.Revision, Instance: "i"}
	applied := `,"applied_revision":"` + req.Revision + `"`
	for _, tc := range []struct {
		fields string
		valid  bool
	}{
		{`"status":"pending"`, true},
		{`"status":"rejected"`, true},
		{`"status":"accepted"`, true},
		{`"status":"accepted"` + applied, true},
		{`"status":"pending"` + applied, false},
		{`"status":"rejected"` + applied, false},
		{`"status":"approved"`, false},
		{`"status":"accepted","applied_revision":"sha256:bad"`, false},
		{`"status":"accepted","applied_revision":"sha256:` + strings.Repeat("A", 64) + `"`, false},
		{`"status":"accepted","applied_revision":""`, false},
		{`"status":"accepted","applied_revision":null`, false},
		{`"status":"rejected","status":"accepted"` + applied, false},
	} {
		proposal.Store(tc.fields)
		v, err := Read(t.Context(), url)
		if (err == nil) != tc.valid || (v.Threads != nil) != tc.valid {
			t.Errorf("snapshot %s: %v", tc.fields, err)
		}
		r, err := Apply(t.Context(), url, a)
		if (err == nil) != tc.valid || (r.Thread != nil) != tc.valid {
			t.Errorf("receipt %s: %v", tc.fields, err)
		}
	}
}

func TestSessionDoesNotReflectCredentialInSuccessOrParseError(t *testing.T) {
	token := rand.Text() + rand.Text()
	escaped := fmt.Sprintf(`\u%04x%s`, token[0], token[1:])
	var calls atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			fmt.Fprintf(w, `{"instance":"i","actor":{"name":"Bot","role":"commenter","agent":true},"document_id":"d","revision":"r","threads":[{"messages":[{"body":"Bearer %s"}]}]}`, escaped)
		case 2:
			fmt.Fprintf(w, `{"document_id":"d","revision":"r","thread":{"suggestions":[{"replacement":"%s"}]}}`, escaped)
		case 3:
			fmt.Fprintf(w, `{"document_id":"d","revision":"r","thread":{"created_at":"%s"}}`, token)
		default:
			t.Error("sent a credential in the action body")
		}
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", token)
	a := Action{Op: "reply", ID: "t", Revision: "r", Instance: "i", Body: "ok"}
	v, readErr := Read(t.Context(), s.URL)
	result, writeErr := Apply(t.Context(), s.URL, a)
	_, parseErr := Apply(t.Context(), s.URL, a)
	a.Body = "Bearer " + token
	_, submitErr := Apply(t.Context(), s.URL, a)
	if v.Threads != nil || result.Thread != nil || calls.Load() != 3 {
		t.Fatal("authenticated operation returned or forwarded a credential")
	}
	for _, err := range []error{readErr, writeErr, parseErr, submitErr} {
		if err == nil || strings.Contains(err.Error(), token) {
			t.Fatal("credential disclosed by a session result or diagnostic")
		}
	}
}

func TestWatchViewsEndsWhenRefreshDenied(t *testing.T) {
	var connections atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/document" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		connections.Add(1)
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: changed\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	err := WatchViews(ctx, s.URL, func(View, error) { t.Error("delivered a denied refresh") })
	if !errors.Is(err, ErrAccess) || connections.Load() != 1 {
		t.Fatalf("watch did not end on revocation: %v (%d connections)", err, connections.Load())
	}
}
