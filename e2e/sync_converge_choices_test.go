//go:build linux || darwin

package e2e

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type convergeConflict struct {
	ID, Kind, Work, Hub, Before, After, Base, Quote string
	ThreadID                                        string `json:"thread_id"`
	StartLine                                       int    `json:"start_line"`
	LineCount                                       int    `json:"line_count"`
}

type convergeChange struct {
	Direction, Kind, Value, ID, Author string
	ThreadID                           string `json:"thread_id"`
}

func (r convergeResult) checkReply(t *testing.T, direction, id string, m message) {
	t.Helper()
	if !slices.Contains(r.Changes, convergeChange{direction, "reply", m.Body, m.ID, m.Author, id}) {
		t.Fatalf("preview missing %s reply %s under %s: %+v", direction, m.ID, id, r.Changes)
	}
}

// Each side offers the same wording twice and disputes two assignments on
// identical quotes. Neither display text nor position in the list identifies a choice.
func TestSyncConvergeChoices(t *testing.T) {
	isolatePresentation(t)
	const primary, backup = "Primary owner\r\n", "Backup owner\r\n"
	const local, team = "Private route\x1b[2J  \r\n", "Team route\r\n"
	const footer = "Operations\r\n"
	const oldChecks, checks = "No checks\r\n", "Check capacity\r\n"
	const oldEnd, end = "End of plan", "End of revision"
	hub := newDraft(t, primary+"Old main\r\n"+backup+"Old backup\r\n"+footer+oldChecks+oldEnd)
	var ids []string
	for _, offset := range []int{strings.Index(hub.source, "owner"), strings.LastIndex(hub.source, "owner")} {
		id := hub.json(t, "highlight", path, "--quote", "owner", "--start", strconv.Itoa(offset), "--json").Thread.ID
		hub.ok(t, "assign", path, id, "--to", "Lee")
		ids = append(ids, id)
	}
	c := checkoutConverge(t, hub, "Ada's edits")
	work := c.local()
	work.edit(t, primary+local+backup+local+footer+checks+oldEnd)
	hub.edit(t, primary+team+backup+team+footer+oldChecks+end)
	for _, id := range ids {
		work.ok(t, "unassign", path, id)
		hub.ok(t, "assign", path, id, "--to", "Bo")
	}
	// This second occurrence is about the line we will discard, not the
	// identical wording that will remain in the primary section.
	lost := decode[artifactResult](t, work.ok(t, "comment", path, "--quote", "Private route", "--start", strconv.Itoa(strings.LastIndex(work.source, "Private")), "--body", "Backup only", "--json")).Thread
	ada := work.json(t, "reply", path, ids[0], "--author", "Ada", "--body", "I checked latency", "--json").Thread.Messages[0]
	bo := hub.json(t, "reply", path, ids[0], "--author", "Bo", "--body", "I checked cost", "--json").Thread.Messages[0]

	unchanged := preservePairs(t, work, hub)
	p := c.next(t, "preview", "conflicts")
	p.checkReply(t, "work-to-hub", ids[0], ada)
	p.checkReply(t, "hub-to-work", ids[0], bo)
	if p.Deferral != "none" || !reflect.DeepEqual(p, c.next(t, "preview", "conflicts")) {
		t.Fatal("repeated preview changed the decisions")
	}
	choices := func(plan convergeResult) []string {
		t.Helper()
		seen := map[string]bool{}
		byTarget := map[string]string{}
		for _, f := range plan.Conflicts {
			if f.ID == "" || seen[f.ID] {
				t.Fatalf("missing or duplicate conflict ID: %+v", f)
			}
			seen[f.ID] = true
			switch f.Kind {
			case "source":
				if f.Work != local || f.Hub != team || f.LineCount != 1 || !strings.Contains(f.Before, "owner") {
					t.Fatalf("lost exact replacement or context: %+v", f)
				}
				byTarget[strconv.Itoa(f.StartLine)] = f.ID
			case "assignment":
				if f.Work != "" || f.Hub != "Bo" || f.Quote != "owner" {
					t.Fatalf("wrong assignment alternatives: %+v", f)
				}
				byTarget[f.ThreadID] = f.ID
			}
		}
		if len(plan.Conflicts) != 4 || byTarget["2"] == "" || byTarget["4"] == "" || byTarget[ids[0]] == "" || byTarget[ids[1]] == "" {
			t.Fatalf("expected two passage and two assignment choices: %+v", plan.Conflicts)
		}
		return []string{"--resolve", byTarget[ids[1]] + "=work", "--resolve", byTarget["4"] + "=hub",
			"--resolve", byTarget["2"] + "=work", "--resolve", byTarget[ids[0]] + "=hub"}
	}
	flags := choices(p)
	human := work.ok(t, "sync", "preview", p.Work, p.Hub)
	contains(t, human, p.Plan, ids[0], ids[1], "Primary owner", "Backup owner", "Private route", "Team route", "unassigned", "Bo", "doct sync defer", "doct sync apply")
	exclude(t, human, "\x1b", "\r")
	for _, f := range p.Conflicts {
		contains(t, human, "--resolve "+f.ID+"=work", "--resolve "+f.ID+"=hub")
	}
	p.next(t, "defer", "deferred", "--plan", p.Plan)
	deferred := c.next(t, "preview", "conflicts")
	if deferred.Deferral != "current" || deferred.Plan != p.Plan || !reflect.DeepEqual(deferred.Conflicts, p.Conflicts) {
		t.Fatal("deferral changed plan or alternatives")
	}
	reject := func(plan convergeResult, args ...string) {
		t.Helper()
		work.reject(t, append([]string{"sync", "apply", plan.Work, plan.Hub, "--json", "--plan", plan.Plan}, args...)...)
	}
	reject(p, flags[:len(flags)-2]...)
	reject(p, append(flags, flags[:2]...)...)
	reject(p, append(flags, "--resolve", p.Plan+"=hub")...)
	unchanged()

	// A new reply invalidates the whole plan despite identical Markdown.
	late := hub.json(t, "reply", path, ids[1], "--body", "New constraint", "--json").Thread.Messages[0]
	unchanged = preservePairs(t, work, hub)
	reject(p, flags...)
	work.reject(t, "sync", "defer", p.Work, p.Hub, "--plan", p.Plan, "--json")
	updated := c.next(t, "preview", "conflicts")
	updated.checkReply(t, "hub-to-work", ids[1], late)
	if updated.Deferral != "stale" || updated.Plan == p.Plan {
		t.Fatal("did not retire deferred plan after reply")
	}
	reject(updated, flags...)
	unchanged()

	// An editor can also replace a file without changing its bytes.
	hub.writeFixture(t, "replacement", hub.source)
	if err := os.Rename(filepath.Join(hub.dir, "replacement"), c.Hub); err != nil {
		t.Fatal(err)
	}
	unchanged = preservePairs(t, work, hub)
	reject(updated, choices(updated)...)
	current := c.next(t, "preview", "conflicts")
	if current.Plan == updated.Plan {
		t.Fatal("same-byte replacement retained stale authorization")
	}
	unchanged()
	current.publish(t, choices(current)...)
	if c.next(t, "preview", "unchanged").Deferral != "none" {
		t.Fatal("resolution left a deferral")
	}
	const merged = primary + local + backup + team + footer + checks + end
	for _, d := range []draft{work, hub} {
		got := decode[struct{ Threads []agentThread }](t, d.contents(t, path+".doct.json")).Threads
		if d.contents(t, path) != merged || len(got) != 3 || got[0].ID != ids[0] || got[1].ID != ids[1] || got[0].Assignee != "Bo" || got[1].Assignee != "" {
			t.Fatalf("mixed choices were not honored in %s: %+v", d.dir, got)
		}
		checkConvergedMessages(t, got[0].Messages, []message{ada}, []message{bo})
		checkConvergedMessages(t, got[1].Messages, []message{late})
		th := decode[artifactResult](t, d.ok(t, "thread", path, lost.ID, "--json")).Thread
		if th.Anchor != lost.Anchor || th.OriginalQuote != lost.OriginalQuote || !reflect.DeepEqual(th.Messages, lost.Messages) {
			t.Fatalf("lost original discussion of discarded passage: %+v", th)
		}
		if th.Location.State != "detached" || th.Location.Start != nil || th.Location.End != nil {
			t.Fatalf("selection jumped to the other route: %+v", th.Location)
		}
		h := d.revisions(t)
		if len(h.Entries) != 2 || h.Entries[1].Kind != "sync" {
			t.Fatalf("wrong exchange history: %+v", h)
		}
		d.checkVersion(t, h.Entries[0].ID, h.Entries[0].Revision, d.source)
		d.checkVersion(t, h.Entries[1].ID, h.Revision, merged)
	}

	hub.edit(t, strings.Replace(merged, local, "Next route\r\n", 1))
	newID := work.json(t, "highlight", path, "--quote", "End", "--json").Thread.ID
	c.reconnect(t)
	if work.contents(t, path) != hub.source || hub.json(t, "thread", path, newID, "--json").Thread.ID != newID {
		t.Fatal("next round did not build on the resolution")
	}
}
