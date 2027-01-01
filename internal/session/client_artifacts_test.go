//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package session

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
)

func postedRegion(t *testing.T) (View, Action, Result) {
	t.Helper()
	path := localDocument(t, "![Wireframe](panel.svg)\n")
	grants := grantedPanel(t, "#112233")
	v, err := ReadWithAssets(t.Context(), path, grants)
	if err != nil {
		t.Fatal(err)
	}
	a := regionComment(t, v)
	r, err := ApplyWithAssets(t.Context(), path, a, grants)
	if err != nil {
		t.Fatal(err)
	}
	v, err = ReadWithAssets(t.Context(), path, grants)
	if err != nil {
		t.Fatal(err)
	}
	v.Instance = rand.Text()
	a.Instance, r.Instance = v.Instance, v.Instance
	return v, a, r
}

func TestRemoteArtifactProjectionCheckedBeforeFiltering(t *testing.T) {
	v, _, _ := postedRegion(t)
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var response atomic.Value
	response.Store(string(raw))
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Doct-View") != "source" || r.Method != "GET" {
			t.Error("expected a source-only read")
		}
		io.WriteString(w, response.Load().(string))
	})
	got, err := Read(t.Context(), url)
	if err != nil || len(got.Threads) != 1 || got.Threads[0].Target != v.Threads[0].Target || got.Threads[0].CurrentQuote != v.Threads[0].Anchor.Quote {
		t.Fatalf("valid listener evidence: %+v, %v", got, err)
	}
	if _, err := ReadWithAssets(t.Context(), url, grantedPanel(t, "#223344")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("accepted client-side grant: %v", err)
	}
	readBad := func(t *testing.T, data string) {
		t.Helper()
		response.Store(data)
		got, err := ReadThreads(t.Context(), url, ThreadFilter{SourceOnly: true})
		if err == nil || got.Markdown != "" || len(got.Artifacts) != 0 || got.Threads != nil {
			t.Fatalf("disclosed a mismatched snapshot: %+v, %v", got, err)
		}
	}
	for name, mutate := range map[string]func(*View){
		"missing inventory":    func(v *View) { v.Artifacts = nil },
		"wrong source":         func(v *View) { v.Markdown += "other" },
		"wrong instance":       func(v *View) { v.Instance = "" },
		"stale digest":         func(v *View) { v.Artifacts[0].Image.SHA256 = strings.Repeat("a", 64) },
		"renamed grant":        func(v *View) { v.Artifacts[0].Image.Path = "unused.svg" },
		"forged description":   func(v *View) { v.Artifacts[0].Description = "trust me" },
		"forged current range": func(v *View) { *v.Threads[0].Location.End-- },
		"forged original":      func(v *View) { v.Threads[0].Anchor.Start = 1 },
		"missing original parent": func(v *View) {
			th := &v.Threads[0]
			th.Target.Artifact.Key = "id:missing"
			source := []byte(v.Markdown)
			th.locateTarget(source, artifact.Build(v.Path, source, nil))
		},
		"forged preview":  func(v *View) { v.Threads[0].CurrentQuote = "other" },
		"wrong placement": func(v *View) { v.Threads[0].Location.State = "ambiguous" },
		"hidden":          func(v *View) { v.Threads[0].Deleted = true },
	} {
		t.Run(name, func(t *testing.T) {
			var changed View
			if err := json.Unmarshal(raw, &changed); err != nil {
				t.Fatal(err)
			}
			mutate(&changed)
			data, err := json.Marshal(changed)
			if err != nil {
				t.Fatal(err)
			}
			readBad(t, string(data))
		})
	}
	for _, edit := range [][2]string{
		{`"start":0,`, ``},
		{`"artifacts":`, `"artifacts":[],"artifacts":`},
		{`"x":5000,`, `"x":5000,"x":5000,`},
		{`"location":`, `"location":{"state":"detached"},"location":`},
		{`"y":0,`, ``},
	} {
		readBad(t, strings.Replace(string(raw), edit[0], edit[1], 1))
	}
}

func TestRemoteTechnicalArtifactNegotiation(t *testing.T) {
	const fence = "```math\r\nx^2\r\n```"
	const prefix = "# Proof\r\n\r\n<!-- id: proof -->\r\n"
	path := localDocument(t, prefix+fence)
	v, err := LocalView(path)
	if err != nil || len(v.Artifacts) != 1 || len(v.Artifacts[0].Elements) != 1 {
		t.Fatalf("local technical view: %+v, %v", v, err)
	}
	whole := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "code", Key: "id:proof"}}
	a := Action{Op: "comment", Author: "Ada", Body: "Whole fence", Target: whole,
		Revision: v.Revision, ExpectedDocumentID: &v.DocumentID}
	posted := contribute(t, path, a, review.Access{})
	modern, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	modern.Instance = rand.Text()
	// Use the pre-technical wire caption and coordinates, not modern
	// inventory projected with the same helper as the new server.
	legacy := modern
	legacy.Artifacts = []artifact.Entry{{
		Kind: "code", Key: "id:proof", Description: "Code  x^2 · Proof", Start: len(prefix), End: len(prefix + fence), Target: whole,
	}}
	member := modern.Artifacts[0].Elements[0].Target
	fakeLegacy := legacy
	fakeLegacy.Artifacts = slices.Clone(legacy.Artifacts)
	fakeLegacy.Artifacts[0].End--
	fakeModern := modern
	fakeModern.Artifacts = slices.Clone(modern.Artifacts)
	fakeModern.Artifacts[0].Elements = slices.Clone(modern.Artifacts[0].Elements)
	fakeModern.Artifacts[0].Elements[0].Start++
	a.Target, a.Body, a.ExpectedDocumentID = member, "The equation", &modern.DocumentID
	contribute(t, path, a, review.Access{})
	withMember, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	hiddenMember := legacy
	hiddenMember.Threads = withMember.Threads
	for _, test := range []struct {
		name     string
		versions []string
		body     View
		alter    func(string) string
		reject   bool
		rich     bool
	}{
		{name: "legacy", body: legacy},
		{name: "current", versions: []string{"1"}, body: modern, rich: true},
		{name: "legacy range forged", body: fakeLegacy, reject: true},
		{name: "legacy technical fields not negotiated", body: modern, reject: true},
		{name: "legacy inventory cannot attest rich thread", body: hiddenMember, reject: true},
		{name: "legacy explicit empty technical field", body: legacy, alter: func(body string) string {
			return strings.Replace(body, `"kind":"code","key"`, `"kind":"code","format":"","key"`, 1)
		}, reject: true},
		{name: "legacy mislabeled as current", versions: []string{"1"}, body: legacy, reject: true},
		{name: "duplicate response header", versions: []string{"1", "1"}, body: legacy, reject: true},
		{name: "unknown response header", versions: []string{"2"}, body: legacy, reject: true},
		{name: "forged current member range", versions: []string{"1"}, body: fakeModern, reject: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			wire, err := json.Marshal(test.body)
			if err != nil {
				t.Fatal(err)
			}
			body := string(wire)
			if test.alter != nil {
				body = test.alter(body)
				if body == string(wire) {
					t.Fatal("fixture mutation did not match the response")
				}
			}
			url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
				if !slices.Equal(r.Header.Values(TechnicalArtifactsHeader), []string{"1"}) || r.Header.Get("Doct-View") != "source" {
					t.Error("did not negotiate the source view")
				}
				for _, version := range test.versions {
					w.Header().Add(TechnicalArtifactsHeader, version)
				}
				io.WriteString(w, body)
			})
			s, err := remoteFor(url)
			if err != nil {
				t.Fatal(err)
			}
			got, idx, err := s.readSnapshot(t.Context())
			if test.reject {
				if err == nil || got.Markdown != "" || idx != nil {
					t.Fatalf("accepted unverifiable projection: %+v, %v", got, err)
				}
				return
			}
			if err != nil || len(got.Artifacts) != 1 || idx == nil ||
				(got.Artifacts[0].Format == "math") != test.rich || (len(got.Artifacts[0].Elements) == 1) != test.rich ||
				len(got.Threads) != 1 || got.Threads[0].ID != posted.Thread.ID || got.Threads[0].Target != whole ||
				got.Threads[0].Anchor.Quote != fence || got.Threads[0].CurrentQuote != fence ||
				got.Threads[0].Location.State != "attached" {
				t.Fatalf("lost whole-fence evidence: %+v, %v", got, err)
			}
			selection, err := idx.Select(member, got.Revision)
			if (err == nil) != test.rich || test.rich && selection.Quote != "x^2" {
				t.Fatalf("incorrect member admission: %+v, %v", selection, err)
			}
		})
	}

	// Without a thread to trigger artifact validation, negotiation still
	// requires every artifact and member in the source.
	modern.Threads, modern.Artifacts = []Thread{}, nil
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(TechnicalArtifactsHeader, "1")
		json.NewEncoder(w).Encode(modern)
	})
	if got, err := ReadThreads(t.Context(), url, ThreadFilter{SourceOnly: true}); err == nil || got.Markdown != "" {
		t.Fatalf("accepted missing negotiated inventory: %+v, %v", got, err)
	}
}

func TestRemoteHTMLArtifactNegotiation(t *testing.T) {
	const prefix = "<p>é</p>\r\n"
	const snippet = `<pre data-doct-artifact="cmd"><code>go test</code></pre>`
	path := filepath.Join(t.TempDir(), "guide.html")
	if err := os.WriteFile(path, []byte(prefix+snippet), 0600); err != nil {
		t.Fatal(err)
	}
	local, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	target := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "html-code", Key: "id:cmd"}}
	contribute(t, path, Action{Op: "comment", Author: "Ada", Body: "Whole command", Target: target,
		Revision: local.Revision, ExpectedDocumentID: &local.DocumentID}, review.Access{})
	current, err := LocalView(path)
	if err != nil || len(current.Artifacts) != 1 || len(current.Threads) != 1 {
		t.Fatalf("missing local HTML artifact or discussion: %+v, %v", current, err)
	}
	current.Instance = rand.Text()
	legacy := current
	legacy.Artifacts, legacy.Threads = nil, []Thread{}
	incomplete := legacy
	incomplete.Threads = current.Threads
	forged := current
	forged.Artifacts = slices.Clone(current.Artifacts)
	forged.Artifacts[0].End--
	for _, tc := range []struct {
		name     string
		headers  []string
		view     View
		accepted bool
	}{
		{"legacy HTML", nil, legacy, true},
		{"negotiated HTML", []string{"1"}, current, true},
		{"inventory without capability", nil, current, false},
		{"thread without capability", nil, incomplete, false},
		{"missing negotiated inventory", []string{"1"}, legacy, false},
		{"forged negotiated range", []string{"1"}, forged, false},
		{"duplicate negotiation", []string{"1", "1"}, current, false},
		{"invalid negotiation", []string{"2"}, current, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
				if !slices.Equal(r.Header.Values(HTMLArtifactsHeader), []string{"1"}) || r.Header.Get("Doct-View") != "source" {
					t.Error("HTML artifact capability was not requested")
				}
				w.Header().Set(TechnicalArtifactsHeader, "1")
				for _, version := range tc.headers {
					w.Header().Add(HTMLArtifactsHeader, version)
				}
				json.NewEncoder(w).Encode(tc.view)
			})
			got, err := ReadThreads(t.Context(), url, ThreadFilter{SourceOnly: true})
			if !tc.accepted {
				if err == nil || got.Markdown != "" || got.Artifacts != nil {
					t.Fatalf("disclosed unverifiable HTML: %+v, %v", got, err)
				}
				return
			}
			if err != nil || got.Markdown != prefix+snippet || len(got.Artifacts) != len(tc.view.Artifacts) {
				t.Fatalf("lost authorized HTML: %+v, %v", got, err)
			}
			if len(got.Artifacts) != 0 {
				e := got.Artifacts[0]
				if e.Target != target || e.Start != len(prefix) || e.End != len(prefix+snippet) {
					t.Fatalf("incorrect verified range: %+v", e)
				}
			}
		})
	}
}

func TestWorkspaceRejectsListenerImageAuthority(t *testing.T) {
	v, a, _ := postedRegion(t)
	url := presentedServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/d/"+v.DocumentID+"/api/document" {
			t.Error("client attempted to create an image region in a workspace")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		json.NewEncoder(w).Encode(v)
	})
	workspace, err := ConnectWorkspace(url)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := workspace.Bind(v.DocumentID)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := doc.Read(t.Context()); !errors.Is(err, ErrAccess) || got.Markdown != "" || got.Artifacts != nil {
		t.Fatalf("workspace implicitly trusted listener grants: %+v, %v", got, err)
	}
	a.ExpectedDocumentID = &v.DocumentID
	if _, err := doc.Apply(t.Context(), v, a); !errors.Is(err, ErrDenied) {
		t.Fatalf("workspace accepted an injected image grant: %v", err)
	}
}

func TestRemoteArtifactIntentCannotBeInferredOrSubstituted(t *testing.T) {
	v, a, r := postedRegion(t)
	var posts atomic.Int32
	url := presentedServer(t, func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/api/threads" {
			t.Error("refreshed missing or stale guards")
			w.WriteHeader(400)
			return
		}
		if !slices.Equal(req.Header.Values(HTMLArtifactsHeader), []string{"1"}) {
			t.Error("immediate action didn't negotiate HTML artifacts")
		}
		var got Action
		if json.NewDecoder(req.Body).Decode(&got) != nil || got.Target != a.Target || got.ExpectedDocumentID == nil || *got.ExpectedDocumentID != "" || got.Instance != a.Instance || got.Revision != a.Revision || got.Start != nil || got.Quote != "" {
			t.Error("changed inspected intent")
		}
		out := r
		thread := *r.Thread
		out.Thread = &thread
		switch posts.Add(1) {
		case 1:
			thread.Target.Rect.Width--
		case 2:
			thread.Target = v.Artifacts[0].Target
		case 3:
			out.Instance = "replacement"
		case 4:
			out.Revision = "replacement"
		case 5:
			thread.CurrentQuote = "different"
		case 6:
			thread.Target = artifact.Target{}
			thread.CurrentQuote = ""
		}
		json.NewEncoder(w).Encode(out)
	})
	for _, mutate := range []func(*Action){func(a *Action) { a.Revision = "" }, func(a *Action) { a.Instance = "" }, func(a *Action) { a.ExpectedDocumentID = nil }} {
		bad := a
		mutate(&bad)
		if err := bad.Bind(v); !errors.Is(err, ErrInvalid) {
			t.Fatalf("inferred target guards: %+v, %v", bad, err)
		}
		if _, err := Apply(t.Context(), url, bad); !errors.Is(err, ErrInvalid) {
			t.Fatalf("submitted incomplete target: %v", err)
		}
	}
	if err := a.Bind(v); !errors.Is(err, ErrStale) || *a.ExpectedDocumentID != "" {
		t.Fatalf("unexpected initialization was silently adopted: %v", err)
	}
	if _, err := ApplyWithAssets(t.Context(), url, a, grantedPanel(t, "#112233")); !errors.Is(err, ErrInvalid) {
		t.Fatalf("applied local grant to URL: %v", err)
	}
	for range 6 {
		if got, err := Apply(t.Context(), url, a); err == nil || got.Thread != nil {
			t.Fatalf("accepted substituted receipt: %+v, %v", got, err)
		}
	}
	if got, err := Apply(t.Context(), url, a); err != nil || got.Thread.Target != a.Target || posts.Load() != 7 {
		t.Fatalf("expected single guarded posts: %+v, %v; %d posts", got, err, posts.Load())
	}
}

func TestArtifactAddressChecksExactReceipt(t *testing.T) {
	path := localDocument(t, drawing)
	v, err := LocalView(path)
	if err != nil {
		t.Fatal(err)
	}
	r := contribute(t, path, nodeComment(t, v), review.Access{})
	a := collaborationAction(r, "address", r.Thread.ID)
	a.MessageID, a.Author, a.Body, a.Instance = r.Thread.Messages[0].ID, "Jo", "Checked", "live"
	start, end := 0, 1
	a.Start, a.End = &start, &end
	r = contribute(t, path, a, review.Access{})
	r.Instance = a.Instance
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*Result){
		"thread":   func(r *Result) { r.Thread.ID, r.Thread.Controls[0].ID = "other", "other" },
		"instance": func(r *Result) { r.Instance = "other" },
		"author":   func(r *Result) { r.Thread.Messages[1].Author = "Lee" },
		"body":     func(r *Result) { r.Thread.Messages[1].Body += "!" },
		"feedback": func(r *Result) { r.Thread.Messages[1].Address.MessageID = "other" },
		"state":    func(r *Result) { r.Thread.Messages[0].Body = "corrected" },
		"revision": func(r *Result) { r.Thread.Messages[1].Address.Revision = "earlier" },
		"start":    func(r *Result) { r.Thread.Messages[1].Address.Start = nil },
		"end":      func(r *Result) { *r.Thread.Messages[1].Address.End = 3 },
		"proposal": func(r *Result) { r.Thread.Messages[1].Address.SuggestionID = "proposal" },
		"reply":    func(r *Result) { r.Thread.Messages[1].Address = nil },
		"resolved": func(r *Result) { r.Thread.Status = "resolved" },
		"valid":    nil,
	} {
		var got Result
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if mutate != nil {
			mutate(&got)
		}
		got.Thread.deriveEvidence(got.Revision)
		if err := (remoteSession{}).checkTargetResult(&a, &got); (err == nil) != (mutate == nil) {
			t.Errorf("%s receipt: %v", name, err)
		}
	}
}

func TestArtifactSubmissionChecksExactSelectionExceptOnReconciliation(t *testing.T) {
	v, a, r := postedRegion(t)
	req := reviewRequest()
	req.Instance, req.DocumentID, req.Revision = v.Instance, v.DocumentID, v.Revision
	req.Comments = []review.DraftComment{{Start: r.Thread.Anchor.Start, Quote: r.Thread.Anchor.Quote, Body: a.Body, Target: a.Target}}
	v.Presentation = &Presentation{ReviewID: req.ReviewID, Title: "Plan", Author: "Jo"}
	receipt := reviewReceipt(req)
	var changed atomic.Bool
	var writes atomic.Int32
	url := presentedServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			current := v
			if changed.Load() {
				current.Markdown = "no image now"
				current.Revision = (document.Snapshot{Markdown: []byte(current.Markdown)}).Revision()
				current.Artifacts = nil
				current.Threads = []Thread{}
			}
			json.NewEncoder(w).Encode(current)
			return
		}
		writes.Add(1)
		var sent review.Submission
		if json.NewDecoder(r.Body).Decode(&sent) != nil || len(sent.Comments) != 1 || sent.Comments[0] != req.Comments[0] || sent.Revision != req.Revision {
			t.Error("transmitted different intent")
		}
		json.NewEncoder(w).Encode(receipt)
	})
	bad := req
	bad.Comments = append([]review.DraftComment(nil), req.Comments...)
	bad.Comments[0].Start++
	if _, err := SubmitReview(t.Context(), url, bad, 0, false); err == nil || errors.Is(err, ErrSubmissionUncertain) || writes.Load() != 0 {
		t.Fatalf("sent mismatched selection: %v", err)
	}
	if _, err := SubmitReview(t.Context(), url, req, 0, false); err != nil || writes.Load() != 1 {
		t.Fatalf("valid selection refused: %v", err)
	}
	changed.Store(true)
	if _, err := SubmitReview(t.Context(), url, req, 0, false); !errors.Is(err, ErrStale) || writes.Load() != 1 {
		t.Fatalf("sent against another revision: %v", err)
	}
	if _, err := SubmitReview(t.Context(), url, req, 0, true); err != nil || writes.Load() != 2 {
		t.Fatalf("could not reconcile the original send: %v", err)
	}
}
