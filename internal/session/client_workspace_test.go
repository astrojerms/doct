package session

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestWorkspaceTLSHandshakeTimeout(t *testing.T) {
	// The loopback TCP handshake completes, but no peer answers ClientHello.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	previous := sharedTransport
	sharedTransport = &http.Transport{TLSHandshakeTimeout: 25 * time.Millisecond}
	defer func() { sharedTransport = previous }()

	origin := "https://" + listener.Addr().String()
	t.Setenv("DOCT_ORIGIN", origin)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	client, err := ConnectWorkspace(origin)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := client.Bind("A")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if v, err := doc.Read(ctx); !errors.Is(err, ErrSnapshotInterrupted) || ctx.Err() != nil || v.DocumentID != "" {
		t.Errorf("handshake timeout ended a snapshot binding: %+v, %v", v, err)
	}
	err = doc.Watch(ctx, func(string) error {
		t.Fatal("event without a completed handshake")
		return nil
	}, cancel)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("watch failed instead of reporting an interruption: %v", err)
	}
}

func TestWorkspaceCredentialsNeverBecomeRoutingOrDiscussionData(t *testing.T) {
	token := rand.Text() + rand.Text()
	var calls atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.RequestURI != "/d/A_1.2-3/api/document" || r.Header.Get("Doct-View") != "source" ||
			r.Header.Get("Doct-Work") != "1" || r.Header.Get("Doct-Questions") != "1" ||
			r.Header.Get(TechnicalArtifactsHeader) != "1" || r.Header.Get("Authorization") != "Bearer "+token {
			t.Error("unexpected routing or credential")
		}
		markdown, threads := "passage", "[]"
		escaped := fmt.Sprintf(`\u%04x%s`, token[0], token[1:])
		switch calls.Add(1) {
		case 2:
			markdown = escaped
		case 3:
			threads = `[{"address_state":{"` + escaped + `":"current"}}]`
		case 4:
			threads = `[{"addressed_by":{"A":["` + escaped + `"]}}]`
		}
		fmt.Fprintf(w, `{"path":"doc.md","document_id":"A_1.2-3","instance":"live","revision":"r","actor":{"name":"bot","agent":true,"role":"commenter"},"threads":%s,"markdown":"%s"}`, threads, markdown)
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", token)
	if _, err := ConnectWorkspace(s.URL + "/d/A_1.2-3"); err == nil {
		t.Fatal("accepted a document route as an origin")
	}
	c, err := ConnectWorkspace(s.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", ".", "..", "a/b", "%41", "a?b", "a#b", strings.Repeat("A", 129), token} {
		if _, err := c.Bind(id); err == nil || strings.Contains(err.Error(), token) {
			t.Fatal("unsafe route selector accepted or echoed")
		}
	}
	d, err := c.Bind("A_1.2-3")
	if err != nil {
		t.Fatal(err)
	}
	v, err := d.Read(t.Context())
	if err != nil || v.Markdown != "passage" {
		t.Fatalf("valid snapshot: %v", err)
	}
	_, postErr := d.Apply(t.Context(), v, Action{Op: "comment", Body: token, Quote: "passage"})
	query := struct{ Allow []string }{[]string{token}}
	queryErr := c.Query(t.Context(), query, &struct{}{})
	for range 3 {
		leak, err := d.Read(t.Context())
		if !errors.Is(err, ErrAccess) || leak.Markdown != "" || leak.Threads != nil || strings.Contains(err.Error(), token) {
			t.Fatal("reflected a credential in a snapshot")
		}
	}
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	_, changeErr := d.Read(t.Context())
	if calls.Load() != 4 {
		t.Fatal("credential sent outside the configured header or changed mid-session")
	}
	for _, err := range []error{postErr, queryErr, changeErr} {
		if err == nil || strings.Contains(err.Error(), token) {
			t.Fatal("unsafe request or credential diagnostic")
		}
	}
}

func TestWorkspaceTransportRejectsOversizeAndSubstitution(t *testing.T) {
	var calls atomic.Int32
	s := trustedServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Content-Length", "16777217")
			fmt.Fprint(w, `{}`)
		case 2:
			fmt.Fprint(w, `{"document_id":"B","instance":"live","path":"private.md","revision":"r","threads":[],"actor":{"name":"sam","role":"reader"}}`)
		case 3:
			w.Header().Set("Location", "/d/B/api/document")
			w.WriteHeader(http.StatusTemporaryRedirect)
		case 4:
			fmt.Fprint(w, `{"document_id":"B","document_id":"A","instance":"live","path":"private.md","revision":"r","threads":[],"actor":{"name":"sam","role":"reader"}}`)
		case 5:
			fmt.Fprint(w, `{"documents":[`+strings.Repeat(`{},`, 1024)+`{}]}`)
		case 6:
			w.Header().Set("Content-Length", fmt.Sprint(workspaceDocumentLimit+1))
			fmt.Fprint(w, `{}`)
		default:
			t.Error("redirect followed")
		}
	}))
	t.Setenv("DOCT_ORIGIN", s.URL)
	t.Setenv("DOCT_TOKEN", rand.Text()+rand.Text())
	c, err := ConnectWorkspace(s.URL)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Query(t.Context(), nil, &struct{}{}); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("catalog response not bounded: %v", err)
	}
	d, err := c.Bind("A")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if v, err := d.Read(t.Context()); !errors.Is(err, ErrAccess) || v.Path != "" {
			t.Fatalf("substitution or redirect: %+v, %v", v, err)
		}
	}
	if v, err := d.Read(t.Context()); err == nil || v.Path != "" {
		t.Fatalf("accepted duplicate identity fields: %+v, %v", v, err)
	}
	var page struct {
		Documents []struct{} `json:"documents"`
	}
	if err := c.Query(t.Context(), nil, &page); err == nil || len(page.Documents) != 0 {
		t.Fatal("amplified an oversized record array into a typed result")
	}
	if _, err := d.Read(t.Context()); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("oversized document treated as a transport interruption: %v", err)
	}
}
