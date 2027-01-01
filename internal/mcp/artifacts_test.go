//go:build darwin || linux

package mcp

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/astrojerms/doct/internal/agentops"
	"github.com/astrojerms/doct/internal/artifact"
	docfile "github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/presentation"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/technical"
)

const drawing = "```mermaid\nflowchart LR\nA[Run] --> B[Run]\n```\n"

func inventory(t *testing.T, r reply) agentops.ArtifactsResult {
	t.Helper()
	data := r.content(t, false)
	var result agentops.ArtifactsResult
	if err := json.Unmarshal(data, &result); err != nil || result.Revision == "" || result.Path == "" ||
		!bytes.Contains(data, []byte(`"document_id":`)) || result.Artifacts == nil || bytes.Contains(data, []byte("data:image")) {
		t.Fatalf("invalid artifacts result: %s, %v", data, err)
	}
	return result
}

func inspectCommentSchema(t *testing.T, r reply, workspace bool) {
	t.Helper()
	var catalog struct{ Tools []tool }
	if err := json.Unmarshal(r.Result, &catalog); err != nil {
		t.Fatal(err)
	}
	for _, item := range catalog.Tools {
		if item.Name != "comment" {
			continue
		}
		s := item.Input
		p := s.Properties
		if p["target"]["type"] != "object" || p["quote"] == nil || p["revision"] == nil ||
			(p["expected_document_id"] != nil) == workspace || slices.Contains(s.Required, "document_id") != workspace ||
			slices.Contains(s.Required, "quote") || !slices.Contains(s.Required, "body") || len(s.OneOf) != 2 {
			t.Fatalf("incomplete selector schema: %+v", s)
		}
		selection, err := json.Marshal(p["target"])
		if err != nil || bytes.Contains(selection, []byte(`"region"`)) == workspace || !bytes.Contains(selection, []byte(`"element"`)) {
			t.Fatalf("incorrect target forms: %s, %v", selection, err)
		}
		var advertised struct {
			OneOf []struct {
				Properties struct {
					Kind     struct{ Enum []string }
					Artifact struct {
						Properties struct{ Kind struct{ Enum []string } }
					}
				}
			} `json:"oneOf"`
		}
		if err := json.Unmarshal(selection, &advertised); err != nil {
			t.Fatal(err)
		}
		for _, form := range advertised.OneOf {
			if slices.Equal(form.Properties.Artifact.Properties.Kind.Enum, []string{"code"}) &&
				slices.Equal(form.Properties.Kind.Enum, []string{technical.D2Node, technical.D2Edge, technical.Equation,
					technical.ChartValue, technical.Operation, technical.Request, technical.Response}) {
				return
			}
		}
		t.Fatalf("technical member form missing or incompatible: %s", selection)
	}
	t.Fatal("commenter did not discover comment")
}

func TestGuardedArtifactCommentAndReply(t *testing.T) {
	path := document(t)
	read := invoke(1, "artifacts", `{}`)
	if got := inventory(t, conversation(t, path, "", initialize, ready, read)[1]); len(got.Artifacts) != 0 {
		t.Fatalf("unexpected targets in plain prose: %+v", got)
	}
	if err := os.WriteFile(path, []byte(drawing), 0600); err != nil {
		t.Fatal(err)
	}
	v := inventory(t, conversation(t, path, "reader", initialize, ready, read)[1])
	if v.DocumentID != "" || len(v.Artifacts) != 1 || v.Artifacts[0].Target.Kind != "artifact" {
		t.Fatalf("unexpected discovery: %+v", v)
	}
	var edge artifact.Target
	for _, e := range v.Artifacts[0].Elements {
		if e.Target.Kind == "edge" {
			edge = e.Target
		}
	}
	if edge.Element == "" {
		t.Fatalf("missing connection: %+v", v)
	}
	target, err := json.Marshal(edge)
	if err != nil {
		t.Fatal(err)
	}
	revision := fmt.Sprintf(`"revision":%q`, v.Revision)
	args := fmt.Sprintf(`{"target":%s,"body":"why?",%s,"expected_document_id":""}`, target, revision)
	comment := invoke(2, "comment", args)
	conversation(t, path, "reader", initialize, ready, comment)[1].wantError(t, -32602)
	lines := []string{initialize, ready, list, invoke(3, "artifacts", `{"asset":"plan.svg"}`)}
	for _, bad := range []string{
		strings.Replace(args, `,"expected_document_id":""`, "", 1),
		strings.Replace(args, `"expected_document_id":""`, `"expected_document_id":null`, 1),
		strings.Replace(args, `"expected_document_id":""`, `"expected_document_id":"other"`, 1),
		strings.Replace(args, revision+",", "", 1), strings.Replace(args, v.Revision, "stale", 1),
		strings.Replace(args, string(target), "null", 1),
		strings.Replace(args, `"artifact":{`, `"artifact":{"path":"other.md",`, 1),
		strings.Replace(args, `"element":`, `"element":"x","elem\u0065nt":`, 1),
		strings.Replace(args, `"element":`, `"Element":`, 1),
		strings.Replace(args, `"element":`, `"extra":false,"element":`, 1),
		strings.Replace(args, `"target":`, `"quote":"flowchart LR","target":`, 1),
		strings.Replace(args, `"target":`, `"start":0,"target":`, 1),
		strings.Replace(args, `"target":`, `"instance":"other","target":`, 1),
		strings.Replace(args, `"target":`, `"asset":"other.svg","target":`, 1),
	} {
		lines = append(lines, invoke(len(lines), "comment", bad))
	}
	r := conversation(t, path, "commenter", lines...)
	inspectCommentSchema(t, r[1], false)
	for _, bad := range r[2:] {
		bad.content(t, true)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid request or discovery initialized a sidecar: %v", err)
	}
	r = conversation(t, path, "commenter", initialize, ready, comment, comment)
	thread := toolThread(t, r[1])
	r[2].content(t, true) // the empty document ID is now stale
	if thread.Target != edge || thread.Location.State != "attached" || thread.Anchor.Revision != v.Revision ||
		!strings.Contains(thread.Anchor.Quote, "A[Run] --> B[Run]") || thread.Author != "bot" {
		t.Fatalf("wrong typed discussion: %+v", thread)
	}
	id := fmt.Sprintf(`"id":%q`, thread.ID)
	for _, denied := range conversation(t, path, "editor", initialize, ready,
		invoke(4, "suggest", `{`+id+`,"replacement":""}`),
		invoke(5, "request", `{`+id+`,"assignee":"sam","body":"check"}`),
		invoke(6, "reply", fmt.Sprintf(`{%s,"body":"change target","target":%s}`, id, target)))[1:] {
		denied.content(t, true)
	}
	// The quoted statement still exists, but is no longer a diagram edge.
	if err := os.WriteFile(path, []byte(thread.Anchor.Quote), 0600); err != nil {
		t.Fatal(err)
	}
	r = conversation(t, path, "commenter", initialize, ready, invoke(7, "thread", `{`+id+`}`),
		invoke(8, "reply", `{`+id+`,"body":"answer"}`), invoke(9, "threads", `{}`))
	for i, response := range r[1:] {
		got := toolThread(t, response)
		if got.ID != thread.ID || got.Anchor != thread.Anchor || got.Target != edge || got.Location.State != "detached" ||
			got.Location.Reason == "" || got.Location.Start != nil || got.Location.End != nil ||
			i != 0 && (len(got.Messages) != 2 || got.Messages[1].Body != "answer") {
			t.Fatalf("wrong unplaced discussion: %+v", got)
		}
	}
}

func TestMCPTechnicalMemberUsesOriginalEvidence(t *testing.T) {
	path := document(t)
	const header = "<!-- id: formula -->\r\n"
	const source = header + "```math\r\nx^2\r\n```\r\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	read := invoke(1, "artifacts", `{}`)
	v := inventory(t, conversation(t, path, "reader", initialize, ready, read)[1])
	e := v.Artifacts[0]
	if e.Format != technical.Math || len(e.Elements) != 1 || e.Elements[0].Target.Kind != technical.Equation {
		t.Fatalf("incorrect rich discovery: %+v", e)
	}
	m := e.Elements[0]
	raw, err := json.Marshal(m.Target)
	if err != nil {
		t.Fatal(err)
	}
	comment := invoke(2, "comment", fmt.Sprintf(`{"target":%s,"revision":%q,"expected_document_id":%q,"body":"Why squared?"}`, raw, v.Revision, v.DocumentID))
	got := toolThread(t, conversation(t, path, "commenter", initialize, ready, comment)[1])
	if got.Target != m.Target || got.Anchor.Quote != "x^2" || got.Anchor.Start != strings.Index(source, "x^2") ||
		got.Anchor.Revision != v.Revision || got.Location.State != "attached" {
		t.Fatalf("wrong original selection: %+v", got)
	}
	if err := os.WriteFile(path, []byte(header+"```math\r\n\\unknown{x}\r\n```\r\n"), 0600); err != nil {
		t.Fatal(err)
	}
	inspect := invoke(3, "thread", fmt.Sprintf(`{"id":%q}`, got.ID))
	r := conversation(t, path, "reader", initialize, ready, read, inspect)
	fallback := inventory(t, r[1]).Artifacts[0]
	detached := toolThread(t, r[2])
	if fallback.PreviewReason == "" || fallback.Target != e.Target || len(fallback.Elements) != 0 ||
		detached.Anchor != got.Anchor || detached.Target != got.Target || detached.Location.State != "detached" ||
		detached.Location.Reason != fallback.PreviewReason {
		t.Fatalf("unsupported model lost source access or evidence: %+v, %+v", fallback, detached)
	}
}

const (
	wireframe  = `<svg xmlns="http://www.w3.org/2000/svg" width="80" height="30"><rect width="20" height="10"/></svg>`
	imageQuote = "![Panel](panel.svg)"
)

func imageDocument(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{"plan.md": imageQuote, "panel.svg": wireframe, "unused.svg": wireframe} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(dir, "plan.md")
}

func imageRegion(t *testing.T, v agentops.ArtifactsResult) artifact.Target {
	t.Helper()
	if len(v.Artifacts) != 1 || v.Artifacts[0].Image.Path != "panel.svg" ||
		v.Artifacts[0].Image.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(wireframe))) {
		t.Fatalf("wrong verified reference: %+v", v)
	}
	entry := v.Artifacts[0]
	return artifact.Target{Kind: "region", Artifact: entry.Target.Artifact, Image: entry.Image,
		Rect: artifact.Rect{X: 5000, Y: 0, Width: 5000, Height: 5000}}
}

func TestMCPImageAuthorityAndSnapshot(t *testing.T) {
	path := imageDocument(t)
	run := func(role string, in io.Reader) []reply {
		t.Helper()
		var out bytes.Buffer
		if err := Run(t.Context(), path, "bot", role, in, &out, "panel.svg", "unused.svg"); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "data:image") || strings.Contains(out.String(), "unused.svg") {
			t.Fatal("disclosed image data or unreferenced grant")
		}
		return decodeReplies(t, &out)
	}
	read := invoke(1, "artifacts", `{}`)
	v := inventory(t, run("reader", workspaceInput(initialize, ready, read))[1])
	region := imageRegion(t, v)
	target, err := json.Marshal(region)
	if err != nil {
		t.Fatal(err)
	}
	args := fmt.Sprintf(`{"target":%s,"revision":%q,"expected_document_id":"","body":"what here?"}`, target, v.Revision)
	comment := invoke(2, "comment", args)
	noGrant := conversation(t, path, "commenter", initialize, ready, read, comment)
	if entry := inventory(t, noGrant[1]).Artifacts[0]; entry.Image != (artifact.Image{}) || entry.Target.Kind != "artifact" {
		t.Fatalf("without grant: %+v", entry)
	}
	noGrant[2].content(t, true)
	lines := []string{initialize, ready}
	for _, bad := range []string{
		strings.Replace(args, `"y":0,`, "", 1), strings.Replace(args, `"y":0`, `"y":0.5`, 1),
		strings.Replace(args, `"width":5000`, `"width":5001`, 1),
		strings.Replace(args, `"sha256":`, `"sha256":"x","sha256":`, 1),
		strings.Replace(args, "panel.svg", "../secret.svg", 1),
		strings.Replace(args, region.Image.SHA256, strings.Repeat("1", 64), 1),
	} {
		lines = append(lines, invoke(len(lines), "comment", bad))
	}
	for _, bad := range run("commenter", workspaceInput(lines...))[1:] {
		bad.content(t, true)
	}
	if _, err := os.Stat(path + ".doct.json"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("invalid region initialized a review: %v", err)
	}
	replace := func() {
		changed := strings.Replace(wireframe, `width="20"`, `width="15"`, 1)
		if err := os.WriteFile(filepath.Join(filepath.Dir(path), "panel.svg"), []byte(changed), 0600); err != nil {
			t.Fatal(err)
		}
	}
	threads := invoke(3, "threads", `{}`)
	r := run("commenter", io.MultiReader(workspaceInput(initialize, ready, read), betweenCalls(replace), workspaceInput(comment, threads)))
	for _, response := range r[2:] {
		if got := toolThread(t, response); got.Target != region || got.Location.State != "attached" || got.Anchor.Quote != imageQuote {
			t.Fatalf("lost admitted snapshot: %+v", got)
		}
	}
	missing := toolThread(t, conversation(t, path, "reader", initialize, ready, threads)[1])
	changed := toolThread(t, run("reader", workspaceInput(initialize, ready, threads))[1])
	if missing.Target != region || changed.Target != region || missing.Location.State != "detached" || changed.Location.State != "detached" ||
		missing.Location.Reason == "" || changed.Location.Reason == "" || missing.Location.Reason == changed.Location.Reason {
		t.Fatalf("no grant and replacement should be distinguishable: %+v; %+v", missing.Location, changed.Location)
	}
}

func TestWorkspaceArtifactScope(t *testing.T) {
	root, a, b := twoReviews(t)
	for _, name := range []string{"a.md", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(drawing), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call := func(role string, lines ...string) []reply {
		t.Helper()
		return workspaceConversation(t, root, role, a.DocumentID, workspaceInput(append([]string{initialize, ready}, lines...)...))[1:]
	}
	aID := fmt.Sprintf(`"document_id":%q`, a.DocumentID)
	bID := fmt.Sprintf(`"document_id":%q`, b.DocumentID)
	r := call("reader", invoke(1, "artifacts", `{`+aID+`}`), invoke(2, "artifacts", `{`+bID+`}`))
	v := inventory(t, r[0])
	if v.DocumentID != a.DocumentID || v.Path != "a.md" || len(v.Artifacts) != 1 {
		t.Fatalf("wrong workspace inventory: %+v", v)
	}
	r[1].content(t, true)
	target, err := json.Marshal(v.Artifacts[0].Target)
	if err != nil {
		t.Fatal(err)
	}
	args := fmt.Sprintf(`{%s,"target":%s,"revision":%q,"body":"which drawing?"}`, aID, target, v.Revision)
	comment := invoke(3, "comment", args)
	call("reader", comment)[0].wantError(t, -32602)
	r = call("commenter", list, invoke(4, "comment", strings.Replace(args, aID, bID, 1)),
		invoke(5, "comment", strings.Replace(args, aID, aID+`,"expected_document_id":""`, 1)), comment)
	inspectCommentSchema(t, r[0], true)
	r[1].content(t, true)
	r[2].content(t, true)
	th := toolThread(t, r[3])
	if th.Target.Kind != "artifact" || th.Target != v.Artifacts[0].Target || th.Location.State != "attached" {
		t.Fatalf("wrong workspace discussion: %+v", th)
	}
	answer := fmt.Sprintf(`{%s,"id":%q,"body":"first"}`, aID, th.ID)
	r = call("commenter", invoke(6, "reply", strings.Replace(answer, aID, bID, 1)), invoke(7, "reply", answer))
	r[0].content(t, true)
	if got := toolThread(t, r[1]); got.ID != th.ID || got.Target != th.Target || len(got.Messages) != 2 || got.Messages[1].Body != "first" {
		t.Fatalf("reply escaped its discussion: %+v", got)
	}
	other, err := review.Load(filepath.Join(root, "b.md"))
	if err != nil || len(other.Threads) != 1 || len(other.Threads[0].Messages) != 1 {
		t.Fatalf("modified out-of-scope review: %+v, %v", other, err)
	}
}

func TestPresentationMCPRegionFeedback(t *testing.T) {
	path := imageDocument(t)
	dir := filepath.Dir(path)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	l, err := presentation.Create(path, nil, "Plan", "Host", false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.BindImages("panel.svg"); err != nil {
		t.Fatal(err)
	}
	run := func(role string, assets []string, lines ...string) []reply {
		t.Helper()
		in := workspaceInput(append([]string{initialize, ready}, lines...)...)
		var out bytes.Buffer
		if err := RunPresentation(t.Context(), path, "bot", role, l.ReviewID, in, &out, assets...); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "data:image") || strings.Contains(out.String(), "target_digest") || strings.Contains(out.String(), "unused.svg") {
			t.Fatal("disclosed image data, delivery digest or unused grant")
		}
		return decodeReplies(t, &out)[1:]
	}
	grants := []string{"panel.svg", "unused.svg"}
	v := inventory(t, run("reader", grants, invoke(1, "artifacts", `{}`))[0])
	region := imageRegion(t, v)
	var receipt review.Receipt
	err = l.Store.UpdateChecked(nil, func(doc docfile.Snapshot, file *review.File) (bool, error) {
		req := review.Submission{
			ReviewID: l.ReviewID, DocumentID: l.DocumentID, Instance: "live", Revision: v.Revision,
			SubmissionID: "question-ABCDEFG", Author: "Jo",
			Comments: []review.DraftComment{{Quote: imageQuote, Target: region, Body: "private region"}},
		}
		var write bool
		receipt, write, err = file.SubmitWithAssets(doc, req, func(int) (string, int) { return "preamble", 0 }, l.Images)
		return write, err
	})
	if err != nil {
		t.Fatal(err)
	}
	id := receipt.ThreadIDs[0]
	inspect := invoke(2, "thread", fmt.Sprintf(`{"id":%q}`, id))
	poll := invoke(3, "feedback", `{}`)
	var guard string
	for _, assets := range [][]string{nil, grants} {
		r := run("reader", assets, inspect, poll, invoke(4, "feedback", `{"asset":"panel.svg"}`))
		th := toolThread(t, r[0])
		guard = th.Controls[0].Guard
		var page presentation.Page
		if err := json.Unmarshal(r[1].content(t, false), &page); err != nil || page.Cursor != 1 || len(page.Events) != 1 || len(page.Events[0].Comments) != 1 {
			t.Fatalf("unexpected delivery: %+v, %v", page, err)
		}
		c := page.Events[0].Comments[0]
		if c.Target != region || c.ThreadID != id || c.CurrentRevision != v.Revision || c.Stale != (assets == nil) ||
			c.Location.State != th.Location.State || c.Location.Reason != th.Location.Reason || (c.Location.State == "attached") != (assets != nil) {
			t.Fatalf("inconsistent feedback and thread: %+v, %+v", c, th)
		}
		r[2].content(t, true)
	}
	answer := invoke(5, "reply", fmt.Sprintf(`{"id":%q,"body":"answer","guard":%q,"revision":%q}`, id, guard, v.Revision))
	r := run("commenter", grants, answer, invoke(6, "feedback", `{"after":1}`))
	got := toolThread(t, r[0])
	if got.Target != region || got.Location.State != "attached" || len(got.Messages) != 2 || got.Messages[1].Body != "answer" ||
		!bytes.Contains(r[1].content(t, false), []byte(`"events":[]`)) {
		t.Fatalf("reply changed target or delivery: %+v", got)
	}
	if _, err := session.LocalApply(path, session.Action{Op: "delete-thread", ID: id, Guard: got.Controls[0].Guard}); err != nil {
		t.Fatal(err)
	}
	r = run("editor", grants, poll, invoke(7, "threads", `{}`), invoke(8, "trash", `{}`))
	for _, response := range r {
		data := response.content(t, false)
		if bytes.Contains(data, []byte(region.Image.SHA256)) || bytes.Contains(data, []byte("private region")) || bytes.Contains(data, []byte(imageQuote)) {
			t.Fatalf("disclosed hidden selection: %s", data)
		}
	}

	// In a bound presentation a tool comment is still immediate, never
	// a second submission. It needs the inspected document ID as well.
	target, err := json.Marshal(region)
	if err != nil {
		t.Fatal(err)
	}
	args := fmt.Sprintf(`{"target":%s,"body":"another question","revision":%q,"expected_document_id":%q}`, target, v.Revision, v.DocumentID)
	r = run("commenter", grants, invoke(9, "comment", strings.Replace(args, v.DocumentID, "other", 1)),
		invoke(10, "comment", args), invoke(11, "feedback", `{"after":1}`))
	r[0].content(t, true)
	if posted := toolThread(t, r[1]); posted.Target != region || posted.ID == id || posted.Location.State != "attached" ||
		!bytes.Contains(r[2].content(t, false), []byte(`"events":[]`)) {
		t.Fatalf("wrong immediate discussion or unexpected submission: %+v", posted)
	}
}

func TestBoundMCPHTMLArtifactEvidence(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
	path := filepath.Join(dir, "design.html")
	const prefix = "<p>Équipe</p>\r\n"
	const block = `<pre data-doct-artifact="steps"><code>Compile</code></pre>`
	const moved = `<pre data-doct-artifact="steps"><code>Verify</code></pre>`
	const movedPrefix = "<h1>Reworked</h1>\r\n" + prefix
	if err := os.WriteFile(path, []byte(prefix+block), 0600); err != nil {
		t.Fatal(err)
	}
	l, err := presentation.Create(path, nil, "Plan", "Host", false)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	run := func(role string, lines ...string) []reply {
		t.Helper()
		var out bytes.Buffer
		in := workspaceInput(append([]string{initialize, ready}, lines...)...)
		if err := RunPresentation(t.Context(), path, "bot", role, l.ReviewID, in, &out); err != nil {
			t.Fatal(err)
		}
		return decodeReplies(t, &out)[1:]
	}
	artifacts := invoke(1, "artifacts", `{}`)
	first := inventory(t, run("reader", artifacts)[0])
	target := artifact.Target{Kind: "artifact", Artifact: artifact.Ref{Kind: "html-code", Key: "id:steps"}}
	if first.DocumentID != l.DocumentID || len(first.Artifacts) != 1 || first.Artifacts[0].Target != target ||
		first.Artifacts[0].Start != len(prefix) || first.Artifacts[0].End != len(prefix+block) {
		t.Fatalf("wrong first inventory: %+v", first)
	}
	var ids []string
	if err := l.Store.UpdateChecked(nil, func(doc docfile.Snapshot, f *review.File) (bool, error) {
		req := review.Submission{
			ReviewID: l.ReviewID, DocumentID: l.DocumentID, Instance: "live", Revision: first.Revision,
			SubmissionID: "artifact-review-ABCD", Author: "Jo",
			Comments: []review.DraftComment{{Start: len(prefix), Quote: block, Body: "Check the entire block", Target: target}},
		}
		r, write, err := f.Submit(doc, req, func(int) (string, int) { return "preamble", 0 })
		ids = r.ThreadIDs
		return write, err
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(movedPrefix+moved), 0600); err != nil {
		t.Fatal(err)
	}
	thread := invoke(2, "thread", fmt.Sprintf(`{"id":%q}`, ids[0]))
	feedback := invoke(3, "feedback", `{}`)
	r := run("reader", artifacts, thread, feedback)
	current := inventory(t, r[0])
	if current.Revision == first.Revision || len(current.Artifacts) != 1 || current.Artifacts[0].Target != target ||
		current.Artifacts[0].Start != len(movedPrefix) || current.Artifacts[0].End != len(movedPrefix+moved) {
		t.Fatalf("wrong moved inventory: %+v", current)
	}
	var detail struct {
		agentops.ReviewResult
		session.ThreadEvidence
	}
	var page presentation.Page
	if err := json.Unmarshal(r[1].content(t, false), &detail); err != nil || detail.Thread == nil ||
		detail.Reattached || len(detail.SubmittedMessageIDs) != 1 {
		t.Fatalf("missing bound thread evidence: %+v, %v", detail, err)
	}
	if err := json.Unmarshal(r[2].content(t, false), &page); err != nil || len(page.Events) != 1 || len(page.Events[0].Comments) != 1 {
		t.Fatalf("missing bound send evidence: %+v, %v", page, err)
	}
	comment := page.Events[0].Comments[0]
	th := detail.Thread
	if detail.DocumentID != l.DocumentID || detail.Revision != current.Revision || th.ID != ids[0] ||
		th.Target != target || th.Anchor.Revision != first.Revision || th.Anchor.Start != len(prefix) ||
		th.Anchor.Quote != block || th.OriginalQuote != block || th.CurrentQuote != moved ||
		th.Location.State != "attached" || th.Location.Start == nil || *th.Location.Start != len(movedPrefix) ||
		th.Location.End == nil || *th.Location.End != len(movedPrefix+moved) ||
		comment.ThreadID != th.ID || comment.MessageID != detail.SubmittedMessageIDs[0] || comment.MessageID != th.Messages[0].ID ||
		comment.Target != target || comment.Start != len(prefix) || comment.End != len(prefix+block) ||
		comment.Quote != block || comment.CurrentRevision != current.Revision || comment.CurrentQuote != moved ||
		!comment.Stale || !reflect.DeepEqual(comment.Location, th.Location) {
		t.Fatalf("bound inventory, thread and feedback disagree: %+v / %+v", th, comment)
	}

	answer := invoke(4, "reply", fmt.Sprintf(`{"id":%q,"body":"Verified the moved block","guard":%q,"revision":%q}`,
		th.ID, th.Controls[0].Guard, current.Revision))
	run("reader", answer)[0].wantError(t, -32602)
	got := toolThread(t, run("commenter", answer)[0])
	if got.ID != th.ID || got.Target != target || got.Anchor != th.Anchor || got.CurrentQuote != moved ||
		!reflect.DeepEqual(got.Location, th.Location) || len(got.Messages) != 2 || got.Messages[1].Body != "Verified the moved block" {
		t.Fatalf("bound reply changed the selected artifact: %+v", got)
	}
}

func TestMCPAssetLaunchRejectsAliasesAndPartialGrants(t *testing.T) {
	path := imageDocument(t)
	alias := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(filepath.Dir(path), alias); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path   string
		assets []string
	}{
		{path, []string{"panel.svg", "missing.svg"}},
		{path, []string{"../panel.svg"}},
		{filepath.Join(alias, "plan.md"), []string{"panel.svg"}},
	} {
		var out bytes.Buffer
		if err := Run(t.Context(), tc.path, "bot", "reader", workspaceInput(initialize), &out, tc.assets...); err == nil || out.Len() != 0 {
			t.Fatalf("unsafe grants accepted: %+v, %v", tc, err)
		}
	}
}
