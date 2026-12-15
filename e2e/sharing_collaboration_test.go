package e2e

import (
	"archive/zip"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func askForEvidence(t *testing.T, d draft, id, question string) message {
	t.Helper()
	d.ok(t, "request", path, id, "--to", "sam", "--body", question)
	msgs := d.detail(t, path, id).Messages
	m := msgs[len(msgs)-1]
	if m.Request == nil || m.Request.To != "sam" || m.Body != question || m.ID == "" {
		t.Fatal("missing review request")
	}
	return m
}

func respondToReview(t *testing.T, d draft, question message, outcome, evidence string) {
	t.Helper()
	d.ok(t, outcome, path, question.ID, "--revision", question.Request.Revision, "--author", "sam", "--body", evidence)
}

func TestSharingGitReviewEvidence(t *testing.T) {
	for _, scenario := range []string{"legacy peer", "competing answers"} {
		t.Run(scenario, func(t *testing.T) {
			d := newDraft(t, "One worker per queue.\r\n")
			git, runGit := newReviewRepository(t, d)
			sidecar := filepath.Base(path) + ".doct.json"
			start := d.json(t, "comment", path, "--quote", "worker", "--body", "Discuss", "--json")
			id := start.Thread.ID
			var ask message
			if scenario == "competing answers" {
				ask = askForEvidence(t, d, id, "Which worker?")
			}
			base := d.contents(t, sidecar)
			git("add", "--", path, sidecar, ".gitattributes")
			git("commit", "-m", "Shared discussion")
			git("checkout", "-b", "peer")
			if scenario == "legacy peer" {
				d.ok(t, "reply", path, id, "--body", "Independent reply")
			} else {
				respondToReview(t, d, ask, "complete", "OtherEvidence")
			}
			peer := d.contents(t, sidecar)
			git("commit", "-am", "Peer response")
			git("checkout", "main")
			if scenario == "legacy peer" {
				ask = askForEvidence(t, d, id, "Which worker?")
			}
			respondToReview(t, d, ask, "complete", "LocalEvidence")
			answer := d.detail(t, path, id).Messages[2]
			local := d.contents(t, sidecar)
			git("commit", "-am", "Local response")

			var merged string
			for _, from := range []string{"main", "peer"} {
				to, ours, theirs := "peer", local, peer
				if from == "peer" {
					to, ours, theirs = "main", peer, local
				}
				git("checkout", "--detach", from)
				out, err := runGit("merge", "--no-edit", to)
				if d.contents(t, path) != d.source {
					t.Fatal("merge changed the source")
				}
				if scenario == "competing answers" {
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 1 {
						t.Fatalf("expected merge conflict, got %v: %s", err, out)
					}
					contains(t, out, "merge conflict")
					exclude(t, out, "LocalEvidence", "OtherEvidence")
					if d.contents(t, sidecar) != ours || git("show", ":1:"+sidecar) != base ||
						git("show", ":2:"+sidecar) != ours || git("show", ":3:"+sidecar) != theirs {
						t.Fatal("conflict replaced a review input")
					}
					git("merge", "--abort")
					continue
				}
				if err != nil {
					t.Fatalf("merge: %v: %s", err, out)
				}
				stored := d.contents(t, sidecar)
				if merged != "" && merged != stored || decode[struct{ Version int }](t, stored).Version != 3 {
					t.Fatal("inconsistent merge order or version")
				}
				merged = stored
				r := d.json(t, "thread", path, id, "--json")
				msgs := r.Thread.Messages
				if r.DocumentID != start.DocumentID || len(msgs) != 4 || msgs[0].ID != start.Thread.Messages[0].ID {
					t.Fatal("merge lost document or message identity")
				}
				var pair []message
				for _, m := range msgs[1:] {
					if m.Body != "Independent reply" {
						pair = append(pair, m)
					}
				}
				if !reflect.DeepEqual(pair, []message{ask, answer}) || answer.Response == nil || answer.Response.RequestID != ask.ID || answer.Response.Outcome != "complete" {
					t.Fatal("lost or duplicated a question, answer or independent reply")
				}
			}
		})
	}
}

func TestSharingReviewEvidence(t *testing.T) {
	requireUnpack(t)
	d := newDraft(t, "Use one worker.\r\n")
	const sidecar = path + ".doct.json"
	initial := d.json(t, "comment", path, "--quote", "one", "--body", "PrivateOriginal", "--json")
	id, opener := initial.Thread.ID, initial.Thread.Messages[0].ID
	ask := askForEvidence(t, d, id, "VisibleQuestion")
	respondToReview(t, d, ask, "approve", "VisibleEvidence")
	d.ok(t, "edit", path, opener, "--guard", d.detail(t, path, id).control(t, opener).Guard, "--body", "VisibleCorrection")
	th := d.json(t, "reply", path, id, "--body", "PrivateWithdrawal", "--json").Thread
	last := th.Messages[len(th.Messages)-1].ID
	d.ok(t, "delete", path, last, "--guard", th.control(t, last).Guard)
	hidden := d.json(t, "highlight", path, "--quote", "worker", "--json").Thread.ID
	private := askForEvidence(t, d, hidden, "PrivateQuestion")
	respondToReview(t, d, private, "complete", "PrivateEvidence")
	d.ok(t, "delete-thread", path, hidden, "--guard", d.detail(t, path, hidden).control(t, hidden).Guard)
	before := d.contents(t, sidecar)
	visible := d.detail(t, path, id).Messages
	contains(t, before, "PrivateQuestion", "PrivateEvidence", "PrivateWithdrawal", "PrivateOriginal")
	d.ok(t, "pack", path, "--with-discussions", "-o", "share.doct")
	archive, err := zip.OpenReader(filepath.Join(d.dir, "share.doct"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, entry := range archive.File {
		data, err := fs.ReadFile(archive, entry.Name)
		if err != nil {
			t.Fatal(err)
		}
		exclude(t, string(data), "Private", `"prior"`, `"saved"`)
	}
	d.ok(t, "unpack", "share.doct", "-o", "copy")
	copy := draft{dir: filepath.Join(d.dir, "copy")}
	stored := copy.contents(t, sidecar)
	exclude(t, stored, "Private", `"prior"`, `"saved"`)
	got := copy.json(t, "thread", path, id, "--json")
	if got.DocumentID != initial.DocumentID || !reflect.DeepEqual(got.Thread.Messages, visible) || len(copy.json(t, "trash", path, "--json").Trash) != 0 {
		t.Fatal("archive lost evidence or restored a deleted thread")
	}
	respondToReview(t, copy, ask, "approve", "VisibleEvidence")
	copy.reject(t, "complete", path, ask.ID, "--revision", initial.Revision, "--author", "sam", "--body", "OtherEvidence")
	if copy.contents(t, sidecar) != stored || d.contents(t, sidecar) != before {
		t.Fatal("retry duplicated an answer or sharing changed the sender's review")
	}

	// A ZIP built outside doct must be validated and stripped on import too.
	incoming := func(raw, destination, problem string) {
		t.Helper()
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		for name, body := range map[string]string{
			"manifest.json":                   `{"version":1,"document":"` + filepath.Base(path) + `","assets":[],"discussions":true}`,
			"files/" + filepath.Base(path):    d.source,
			"files/" + filepath.Base(sidecar): raw,
		} {
			part, err := w.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := part.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		d.writeFixture(t, "incoming.doct", b.String())
		if problem == "" {
			d.ok(t, "unpack", "incoming.doct", "-o", destination)
			if d.contents(t, filepath.Join(destination, sidecar)) != stored {
				t.Fatal("unpack did not apply the same redaction as pack")
			}
		} else {
			err := d.reject(t, "unpack", "incoming.doct", "-o", destination)
			exclude(t, err, "Private")
			contains(t, err, problem)
			if _, err := os.Lstat(filepath.Join(d.dir, destination)); !os.IsNotExist(err) {
				t.Fatal("published invalid incoming review")
			}
		}
	}
	incoming(before, "incoming", "")
	for problem, bad := range map[string]string{
		"invalid review":    strings.Replace(before, `"request_id": "`+ask.ID+`"`, `"request_id": "`+opener+`"`, 1),
		"record limit":      strings.Replace(before, `"messages": [`, `"messages": [`+strings.Repeat("null,", 32_768), 1),
		"nested too deeply": strings.Replace(before, `"request": {`, `"request": {"extra":[[[]]],`, 1),
	} {
		incoming(bad, "invalid", problem)
		d.writeFixture(t, sidecar, bad)
		contains(t, d.reject(t, "pack", path, "--with-discussions", "-o", "invalid.doct"), problem)
		if d.contents(t, sidecar) != bad {
			t.Fatal("pack repaired an invalid review")
		}
	}
	d.writeFixture(t, sidecar, before)

	// Independent replies remain mergeable without recovering the raw copy.
	d.writeFixture(t, "base", before)
	d.ok(t, "reply", path, id, "--body", "From sender")
	copy.ok(t, "reply", path, id, "--body", "From recipient")
	d.ok(t, "merge", "base", filepath.Join("copy", sidecar), sidecar)
	merged := copy.contents(t, sidecar)
	exclude(t, merged, "Private", `"prior"`, `"saved"`)
	contains(t, merged, "From sender", "From recipient")
	msgs := copy.detail(t, path, id).Messages
	if len(msgs) != len(visible)+2 || !reflect.DeepEqual(msgs[:len(visible)], visible) || copy.contents(t, path) != d.source {
		t.Fatal("merging the archive lost review evidence or changed Markdown")
	}
}
