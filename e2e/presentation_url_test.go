//go:build linux || darwin

package e2e

import "testing"

func TestPresentationURLExplicitRevision(t *testing.T) {
	isolatePresentation(t)
	d := draft{dir: localProjectDir(t)}
	d.edit(t, presentedMarkdown)
	p := startPresentation(t, d, "", "present", path)
	th := decode[response](t, d.ok(t, "comment", p.URL, "--quote", "Café", "--revision", p.Revision, "--body", "Question", "--json")).Thread
	d.ok(t, "reply", p.URL, th.ID, "--revision", p.Revision, "--body", "Answer")
	d.ok(t, "resolve", p.URL, th.ID, "--revision", p.Revision)
	d.ok(t, "highlight", p.URL, "--quote", "Café", "--revision", p.Revision)
	got := decode[response](t, d.ok(t, "thread", p.URL, th.ID, "--json")).Thread
	if got.Status != "resolved" || len(got.Messages) != 2 || got.Messages[1].Body != "Answer" {
		t.Fatalf("guarded URL actions did not reach the discussion: %+v", got)
	}
	before := d.contents(t, path+".doct.json")
	d.edit(t, presentedMarkdown+"\nChanged\n")
	contains(t, d.reject(t, "reply", p.URL, th.ID, "--revision", p.Revision, "--body", "Outdated"), "stale revision")
	if d.contents(t, path+".doct.json") != before {
		t.Fatal("stale reply changed the review")
	}
}
