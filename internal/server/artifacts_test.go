//go:build darwin || linux

package server

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/asset"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
)

const panel = "![Panel](wire.svg)"

func grantPanel(t *testing.T, s *site, svg string) {
	t.Helper()
	image, err := asset.Decode([]byte(svg))
	if err != nil {
		t.Fatal(err)
	}
	s.images = asset.Set{"wire.svg": image}
}

func panelRegion(t *testing.T, v session.View) artifact.Target {
	t.Helper()
	if len(v.Artifacts) != 1 || v.Artifacts[0].Image.Path != "wire.svg" || v.Artifacts[0].Image.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(wireframe))) {
		t.Fatalf("expected one admitted panel: %+v", v.Artifacts)
	}
	e := v.Artifacts[0]
	return artifact.Target{Kind: "region", Artifact: e.Target.Artifact, Image: e.Image, Rect: artifact.Rect{X: 5000, Y: 0, Width: 5000, Height: 5000}}
}

func TestArtifactHTTPGuards(t *testing.T) {
	s := newSite(t)
	workspacePrivateFile(t, s.path, source+"\n\n"+panel)
	grantPanel(t, s, wireframe)
	v := getView(t, s)
	selection := panelRegion(t, v)
	data, err := json.Marshal(session.Action{Op: "comment", Target: selection, Author: "Lee", Body: "Top right?", Revision: v.Revision, Instance: v.Instance, ExpectedDocumentID: &v.DocumentID})
	if err != nil {
		t.Fatal(err)
	}
	body := string(data)
	for _, prefix := range []string{`"start":0,`, `"quote":"",`, `"id":"",`, `"guard":"",`, `"target":null,`} {
		request(t, s, post(s, "{"+prefix+body[1:]), 400)
	}
	for _, pair := range [][2]string{
		{`"comment"`, `"reply"`}, {`"comment"`, `"highlight"`},
		{`"instance":"` + v.Instance + `"`, `"instance":""`}, {`"Top right?"`, `" "`},
		{`"y":0,`, ``}, {`"x":5000`, `"x":1.5`}, {`"x":5000`, `"x":5001`},
		{`"sha256":`, `"SHA256":`}, {`"sha256":`, `"sha256":"` + selection.Image.SHA256 + `","sha256":`},
	} {
		request(t, s, post(s, strings.Replace(body, pair[0], pair[1], 1)), 400)
	}
	missing := session.Action{Op: "comment", Target: selection, Body: "Why?", Author: "Lee"}
	applyAs(t, s, "", v, missing, 400)
	request(t, s, post(s, strings.Replace(body, v.Revision, "stale", 1)), 409)
	request(t, s, post(s, strings.Replace(body, selection.Image.SHA256, strings.Repeat("a", 64), 1)), 409)
	other := newHandler(s.path, s.host)
	grantPanel(t, other, strings.Replace(wireframe, "eeddcc", "ffddcc", 1))
	request(t, other, post(other, body), 409)
	request(t, other, post(other, strings.Replace(body, v.Instance, other.instance, 1)), 409)
	if _, err := os.Stat(s.path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid selection initialized the review: %v", err)
	}
	w := request(t, s, post(s, body), 200)
	var result session.Result
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Instance != v.Instance || result.Thread == nil || result.Thread.Target != selection || result.Thread.Anchor.Quote != panel || result.Thread.Anchor.Start != strings.Index(v.Markdown, panel) || result.Thread.Location.State != "attached" {
		t.Fatalf("wrong committed selection: %s", w.Body)
	}
	before := sidecar(t, s)
	request(t, s, post(s, body), 409)
	otherView := getView(t, other)
	if len(otherView.Threads) != 1 || otherView.Threads[0].Target != selection || otherView.Threads[0].Location.State != "detached" || otherView.Threads[0].Location.Start != nil || otherView.Threads[0].Location.Reason == "" || sidecar(t, s) != before {
		t.Fatal("replacement grant changed or silently recovered the old region")
	}
}

func TestHTMLArtifactImmediateCompatibility(t *testing.T) {
	const prefix = "<p>Plan</p>"
	const figure = `<figure data-doct-artifact="flow"><figcaption>Flow</figcaption></figure>`
	for _, bound := range []bool{false, true} {
		name := "standalone"
		if bound {
			name = "presentation"
		}
		t.Run(name, func(t *testing.T) {
			var s *site
			if bound {
				s = presentationSiteSource(t, nil, "plan.html", prefix+figure)
			} else {
				path := filepath.Join(t.TempDir(), "plan.html")
				workspacePrivateFile(t, path, prefix+figure)
				s = newHandler(path, "127.0.0.1:7331")
			}
			view := func(source bool, versions ...string) session.View {
				t.Helper()
				r := httptest.NewRequest(http.MethodGet, s.origin+"/api/document", nil)
				if source {
					r.Header.Set("Doct-View", "source")
				}
				for _, version := range versions {
					r.Header.Add(session.HTMLArtifactsHeader, version)
				}
				var v session.View
				if err := json.Unmarshal(request(t, s, r, http.StatusOK).Body.Bytes(), &v); err != nil {
					t.Fatal(err)
				}
				return v
			}
			current := view(false, "1")
			send := func(a session.Action, status int, versions ...string) *session.Thread {
				t.Helper()
				a.Revision, a.Instance = current.Revision, current.Instance
				body, err := json.Marshal(a)
				if err != nil {
					t.Fatal(err)
				}
				r := post(s, string(body))
				for _, version := range versions {
					r.Header.Add(session.HTMLArtifactsHeader, version)
				}
				w := request(t, s, r, status)
				if status != http.StatusOK {
					if !strings.Contains(w.Body.String(), session.HTMLArtifactsHeader+": 1 is required") {
						t.Fatalf("expected a capability error, got %s", w.Body)
					}
					return nil
				}
				var result session.Result
				if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				return result.Thread
			}
			if len(current.Artifacts) != 1 {
				t.Fatalf("expected one selectable object: %+v", current.Artifacts)
			}
			target := current.Artifacts[0].Target
			objectComment := session.Action{Op: "comment", Target: target, Author: "Jo", Body: "Object note", ExpectedDocumentID: &current.DocumentID}
			legacy := [][]string{nil, {"2"}, {"1", "1"}}
			for _, versions := range legacy {
				send(objectComment, http.StatusBadRequest, versions...)
			}
			if v := view(false); len(v.Threads) != 0 || v.DocumentID != current.DocumentID {
				t.Fatal("unsupported object comment changed the review")
			}
			obj := send(objectComment, http.StatusOK, "1")
			current.DocumentID = view(false, "1").DocumentID
			text := send(session.Action{Op: "comment", Quote: "Plan", Author: "Jo", Body: "Text note"}, http.StatusOK)
			if obj == nil || obj.Target != target || text == nil || !text.Target.IsZero() {
				t.Fatalf("comments lost their target distinction: %+v / %+v", obj, text)
			}
			message := obj.Controls[1]
			guard := obj.Controls[0].Guard
			reply := session.Action{Op: "reply", ID: obj.ID, Author: "Jo", Body: "Follow-up"}
			assign := session.Action{Op: "assign", ID: obj.ID, Assignee: "Jo", Guard: guard, ExpectedDocumentID: &current.DocumentID}
			edit := session.Action{Op: "edit", ID: message.ID, Guard: message.Guard, Body: "Corrected"}
			remove := session.Action{Op: "delete-thread", ID: obj.ID, Guard: guard}
			before := sidecar(t, s)
			for _, a := range []session.Action{reply, {Op: "resolve", ID: obj.ID}, assign, edit, remove} {
				for _, versions := range legacy {
					send(a, http.StatusBadRequest, versions...)
				}
			}
			if sidecar(t, s) != before {
				t.Fatal("an unsupported immediate operation changed the review")
			}
			obj = send(reply, http.StatusOK, "1")
			if len(obj.Messages) != 2 || obj.Target != target {
				t.Fatalf("supported reply lost the object discussion: %+v", obj)
			}
			send(session.Action{Op: "delete-thread", ID: obj.ID, Guard: obj.Controls[0].Guard}, http.StatusOK, "1")
			send(session.Action{Op: "delete-thread", ID: text.ID, Guard: text.Controls[0].Guard}, http.StatusOK)
			hidden := view(false, "1")
			objectTrash := control(t, hidden, obj.ID)
			textTrash := control(t, hidden, text.ID)
			for _, source := range []bool{false, true} {
				for _, versions := range legacy {
					v := view(source, versions...)
					if len(v.Trash) != 1 || v.Trash[0] != textTrash {
						t.Fatalf("legacy view did not preserve just text recovery: %+v", v.Trash)
					}
				}
			}
			undo := func(c review.Control) session.Action {
				return session.Action{Op: "undo", ID: c.ID, Guard: c.Guard, Undo: c.Undo}
			}
			before = sidecar(t, s)
			for _, versions := range legacy {
				send(undo(objectTrash), http.StatusBadRequest, versions...)
			}
			if sidecar(t, s) != before {
				t.Fatal("a legacy undo modified hidden object recovery")
			}
			if restored := send(undo(textTrash), http.StatusOK); restored == nil || restored.ID != text.ID || !restored.Target.IsZero() {
				t.Fatalf("a legacy undo did not restore the text discussion: %+v", restored)
			}
			if restored := send(undo(objectTrash), http.StatusOK, "1"); restored == nil || restored.ID != obj.ID || restored.Target != target {
				t.Fatalf("a negotiated undo did not restore the object discussion: %+v", restored)
			}
		})
	}
}

func TestTechnicalArtifactSourceCompatibility(t *testing.T) {
	s := newSite(t)
	const fence = "```math\r\nx^2\r\n```"
	const prefix = "# Proof\r\n\r\n<!-- id: proof -->\r\n"
	workspacePrivateFile(t, s.path, prefix+fence+"\r\n\r\n```math\r\n\\unknown{x}\r\n```\r\n")
	read := func(status int, versions ...string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest("GET", s.origin+"/api/document", nil)
		r.Header.Set("Doct-View", "source")
		r.Header.Set("Doct-Work", "1")
		r.Header.Set("Doct-Questions", "1")
		for _, version := range versions {
			r.Header.Add(session.TechnicalArtifactsHeader, version)
		}
		return request(t, s, r, status)
	}
	modern := func() session.View {
		t.Helper()
		w := read(200, "1")
		var v session.View
		if w.Header().Get(session.TechnicalArtifactsHeader) != "1" ||
			json.Unmarshal(w.Body.Bytes(), &v) != nil || len(v.Artifacts) != 2 ||
			v.Artifacts[0].Format != "math" || len(v.Artifacts[0].Elements) != 1 ||
			v.Artifacts[1].Format != "math" || v.Artifacts[1].PreviewReason == "" || len(v.Artifacts[1].Elements) != 0 {
			t.Fatalf("incomplete technical source view: %s", w.Body)
		}
		return v
	}
	v := modern()
	whole := v.Artifacts[0].Target
	posted := applyAs(t, s, "", v, session.Action{Op: "comment", Author: "Lee", Body: "Whole fence", Target: whole, ExpectedDocumentID: &v.DocumentID}, 200)
	beforeMember := sidecar(t, s)
	for _, versions := range [][]string{nil, {"2"}, {"1", "1"}, {"1, 1"}} {
		w := read(200, versions...)
		var legacy session.View
		if err := json.Unmarshal(w.Body.Bytes(), &legacy); err != nil {
			t.Fatal(err)
		}
		// A legacy reader uses strict decoding for the entry records.
		if w.Header().Get(session.TechnicalArtifactsHeader) != "" ||
			strings.Contains(w.Body.String(), `"format"`) || strings.Contains(w.Body.String(), `"preview_reason"`) ||
			strings.Contains(w.Body.String(), `"elements"`) || len(legacy.Artifacts) != 2 ||
			len(legacy.Threads) != 1 || legacy.Threads[0].ID != posted.ID ||
			legacy.Threads[0].Target != whole || legacy.Threads[0].Anchor.Quote != fence ||
			legacy.Threads[0].CurrentQuote != fence || !reflect.DeepEqual(legacy.Threads[0].Location, posted.Location) {
			t.Fatalf("legacy source changed with version %v: %s", versions, w.Body)
		}
		want := []string{"Code  x^2 · Proof", "Code  \\unknown{x} · Proof"}
		for i, got := range legacy.Artifacts {
			original := v.Artifacts[i]
			if got.Description != want[i] || got.Target != original.Target || got.Key != original.Key ||
				got.Start != original.Start || got.End != original.End || got.Reason != original.Reason {
				t.Fatalf("legacy fence evidence changed: %+v", got)
			}
		}
	}
	if f, err := review.Load(s.path); err != nil || f.Version >= 9 || beforeMember != sidecar(t, s) {
		t.Fatalf("preview or whole fence upgraded review: %+v, %v", f, err)
	}

	v = modern()
	member := v.Artifacts[0].Elements[0].Target
	rich := applyAs(t, s, "", v, session.Action{Op: "comment", Author: "Lee", Body: "This equation", Target: member, ExpectedDocumentID: &v.DocumentID}, 200)
	before := sidecar(t, s)
	for _, versions := range [][]string{nil, {"2"}, {"1", "1"}} {
		w := read(400, versions...)
		if !strings.Contains(w.Body.String(), "upgrade your client") || w.Header().Get(session.TechnicalArtifactsHeader) != "" ||
			strings.Contains(w.Body.String(), rich.ID) {
			t.Fatalf("legacy view did not explicitly refuse richer discussion: %s", w.Body)
		}
	}
	current := modern()
	if len(current.Threads) != 2 {
		t.Fatalf("negotiation hid visible discussions: %+v", current.Threads)
	}
	byID := make(map[string]session.Thread, 2)
	for _, thread := range current.Threads {
		byID[thread.ID] = thread
	}
	if byID[rich.ID].Target != member || byID[rich.ID].CurrentQuote != "x^2" ||
		byID[posted.ID].Target != whole || byID[posted.ID].CurrentQuote != fence || sidecar(t, s) != before {
		t.Fatalf("negotiation changed committed evidence: %+v", current.Threads)
	}
}

func TestArtifactWorkspaceAuthority(t *testing.T) {
	s := serveReviews(t, true)
	for _, dir := range []string{"a", "b"} {
		workspacePrivateFile(t, filepath.Join(s.root, dir, "notes.md"), source+"\n\n```mermaid\nflowchart LR\nA[Run] --> B[Run]\n```\n")
	}
	var a, b session.View
	s.call(t, "/d/A/api/document", s.agent, "", 200, &a)
	s.call(t, "/d/B/api/document", s.agent, "", 200, &b)
	s.call(t, "/d/B/api/document", s.human, "", 404, nil)
	if len(a.Artifacts) != 1 || !reflect.DeepEqual(a.Artifacts, b.Artifacts) {
		t.Fatal("reader and proposer disagreed on the same drawing")
	}
	var edge artifact.Target
	for _, element := range a.Artifacts[0].Elements {
		if element.Kind == "edge" {
			edge = element.Target
		}
	}
	if edge.IsZero() {
		t.Fatal("missing edge choice")
	}
	target, err := json.Marshal(edge)
	if err != nil {
		t.Fatal(err)
	}
	comment := func(routeID, expected string) string {
		return fmt.Sprintf(`{"op":"comment","body":"Which step?","target":%s,"revision":%q,"document_id":%q,"expected_document_id":%q,"instance":%q}`, target, b.Revision, routeID, expected, b.Instance)
	}
	s.call(t, "/d/A/api/threads", s.agent, comment("A", "A"), 403, nil)
	s.call(t, "/d/B/api/threads", s.agent, comment("A", "A"), 409, nil)
	s.call(t, "/d/B/api/threads", s.agent, comment("B", "A"), 409, nil)
	var result session.Result
	s.call(t, "/d/B/api/threads", s.agent, comment("B", "B"), 200, &result)
	if result.DocumentID != "B" || result.Thread == nil || result.Thread.Target != edge || !result.Thread.Messages[0].Agent || result.Thread.Author != "sam" {
		t.Fatal("lost target or agent identity")
	}
	workspacePrivateFile(t, s.access.policy.path, "{}")
	s.call(t, "/d/B/api/document", s.agent, "", 401, nil)
	s.call(t, "/d/B/api/threads", s.agent, comment("B", "B"), 401, nil)
	for path, want := range map[string]int{a.Path: len(a.Threads), b.Path: len(b.Threads) + 1} {
		current, err := session.LocalView(filepath.Join(s.root, path))
		if err != nil || len(current.Threads) != want {
			t.Fatalf("document %s changed outside its grant: %v", path, err)
		}
	}
}

func TestArtifactPresentationUnconfirmedReplay(t *testing.T) {
	s := presentationSite(t, nil)
	workspacePrivateFile(t, s.path, presentedSource+"\n\n"+panel)
	grantPanel(t, s, wireframe)
	v := getView(t, s)
	req := batchFor(v)
	right := review.DraftComment{Target: panelRegion(t, v), Start: strings.Index(v.Markdown, panel), Quote: panel, Body: "This corner?"}
	left := right
	left.Target.Rect.X = 0
	req.Comments = append(req.Comments, right, left)
	receipt := submitBatch(t, s, req, 200)
	committed := sidecar(t, s)
	f, err := review.DecodeShared([]byte(committed))
	if err != nil {
		t.Fatal(err)
	}
	// Both regions fit the same image and the delivery agrees with the
	// rewritten thread, but the original request still names the right one.
	f.Threads[2].Target = left.Target
	items := f.Deliveries[0].Items
	items[2].TargetDigest = items[3].TargetDigest
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := review.DecodeShared(data); err != nil {
		t.Fatal(err)
	}
	workspacePrivateFile(t, s.path+".doct.json", string(data))
	w := request(t, s, browserPost(s, "/api/review", batchBody(t, req), nil), 500)
	if strings.Contains(w.Body.String(), session.SubmissionRejectedCode) || strings.Contains(w.Body.String(), receipt.ThreadIDs[2]) ||
		strings.Contains(w.Body.String(), "wire.svg") || sidecar(t, s) != string(data) {
		t.Fatalf("repudiated, disclosed or changed a committed delivery: %s", w.Body)
	}
	workspacePrivateFile(t, s.path+".doct.json", committed)
	if got := submitBatch(t, s, req, 200); !reflect.DeepEqual(got, receipt) || sidecar(t, s) != committed {
		t.Fatal("retry after restoring the evidence did not recover the original receipt without a write")
	}
}

func TestArtifactPresentationEnvelope(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := presentationSite(t, nil)
		workspacePrivateFile(t, s.path, presentedSource+"\n\n"+panel)
		grantPanel(t, s, wireframe)
		v := getView(t, s)
		key := browserSubmissionKey(t, s)
		send := func(req review.Submission, status int) {
			t.Helper()
			wire := sealReview(t, key, batchBody(t, req))
			request(t, s, sealedPost(s, wire), status)
		}
		req := batchFor(v)
		typed := review.DraftComment{Target: panelRegion(t, v), Start: strings.Index(v.Markdown, panel), Quote: panel, Body: "This corner?"}
		before := sidecar(t, s)
		req.Comments[1].Target = typed.Target // valid text range, wrong for this region
		send(req, 400)
		req.Comments[1] = typed
		req.Comments[1].Target.Image.SHA256 = strings.Repeat("0", 64)
		send(req, 400)
		if sidecar(t, s) != before {
			t.Fatal("failed selection partially published the batch")
		}
		frames := observePresentation(t, s)
		req.Comments[1] = typed
		send(req, 200)
		expectPresentationChange(t, frames)
		committed := sidecar(t, s)
		current := getView(t, s)
		if len(current.Threads) != 2 || !current.Threads[0].Target.IsZero() || current.Threads[1].Target != typed.Target || current.Threads[1].Location.State != "attached" {
			t.Fatal("mixed submission lost its order, identity or placement")
		}
		req.Comments[1].Target.Rect.X = 0
		send(req, 409)
		workspacePrivateFile(t, s.path, presentedSource)
		req.Comments[1] = typed
		receipt := submitBatch(t, s, req, 200)
		if receipt.Cursor != 1 || receipt.ThreadIDs[1] != current.Threads[1].ID || sidecar(t, s) != committed {
			t.Fatal("retry did not return the original sealed submission")
		}
	})
}
