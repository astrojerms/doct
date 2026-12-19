package tui

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/astrojerms/doct/internal/artifact"
	"github.com/astrojerms/doct/internal/document"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/session"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/rivo/uniseg"
)

func presentationModel(t *testing.T) *model {
	t.Helper()
	return presentView(t, session.View{DocumentID: "doc", Revision: "first", Markdown: "é go *go*"})
}

func presentView(t *testing.T, v session.View) *model {
	t.Helper()
	m := newModel(t.Context(), "http://127.0.0.1:7331", "Jo")
	m.streaming = true
	v.Instance = "instance"
	v.Presentation = &session.Presentation{ReviewID: rand.Text(), Title: "A plan", Author: "Ada"}
	deliver(t, m, snapshotMsg{view: v})
	return m
}

func TestPresentationBannerAttribution(t *testing.T) {
	m := presentationModel(t)
	p := m.view.Presentation
	p.Title, m.author = "Worker storage", "Joann"
	check := func(width int, cues ...string) {
		t.Helper()
		deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 24})
		banner, _, _ := strings.Cut(plainView(m.View()), "\n")
		if uniseg.StringWidth(banner) != width {
			t.Fatalf("banner overran %d columns: %q", width, banner)
		}
		for _, cue := range cues {
			if !strings.Contains(banner, cue) {
				t.Errorf("missing %q at %d columns: %q", cue, width, banner)
			}
		}
	}
	check(40, "connected", "0 unsent", "Reviewer Joann")
	check(80, "connected · rendered", "0 unsent", "Reviewer Joann", "Presenter Ada", "Worker storage")
	p.Title = strings.Repeat("設計", 100)
	check(80, "Reviewer Joann", "Presenter Ada", "設計", "…")
	p.Author = strings.Repeat("山田", 100)
	m.author = "Jose\u0301 李"
	check(80, "connected · rendered", "Reviewer "+m.author, "Presenter 山田", "…")

	m.memoryOnly = true
	check(26, "Memory only", "0 unsent", "live")
	m.streaming = false
	check(26, "Memory only", "0 unsent", "lost")
	m.batch.comments = []privateComment{{Stale: true}}
	check(26, "Memory only", "1 unsent", "STALE")
	m.memoryOnly = false
	m.batch.comments = nil
	m.batch.note, m.batch.noteStale = "Check again", true
	check(80, "reconnecting · rendered", "0 unsent + note", "STALE", "Reviewer "+m.author)
	m.batch.pending = &delivery{}
	p.Finished = true
	check(128, "reconnecting · rendered", "Unconfirmed", "STALE", "Review finished", "Reviewer "+m.author)
}

func TestPresentationLongReviewer(t *testing.T) {
	m := presentationModel(t)
	const cluster = "界e\u0301"
	m.author = strings.Repeat(cluster, 100)
	check := func(row int) {
		t.Helper()
		text := strings.Split(plainView(m.View()), "\n")[row]
		_, name, ok := strings.Cut(text, "Reviewer ")
		prefix, _, clipped := strings.Cut(name, "…")
		if !ok || !clipped || prefix == "" || !strings.HasPrefix(m.author, prefix) ||
			!strings.HasSuffix(prefix, "界") && !strings.HasSuffix(prefix, "e\u0301") {
			t.Errorf("expected visibly shortened reviewer at a grapheme boundary: %q", text)
		}
	}
	for width := 78; width <= 81; width++ {
		deliver(t, m, tea.WindowSizeMsg{Width: width, Height: 24})
		check(0)
	}
	deliver(t, m, runes("V"))
	check(1)
	flushProposal(t, m)
	deliver(t, m, runes("f"))
	check(4)
}

func TestPresentationReviewerKeepsApprovalTarget(t *testing.T) {
	for _, selection := range []string{"Sn", "/Which"} {
		t.Run(selection, func(t *testing.T) {
			host := twoRequests(t)
			thread, second := host.current().ID, host.current().Messages[1].ID
			if selection == "/Which" {
				// Clearing the search also reveals an earlier discussion.
				enterField(t, host, "gv$cNeighbor")
				threads := host.view.Threads
				threads[0], threads[1] = threads[1], threads[0]
			}
			m := presentView(t, host.view)
			enterField(t, m, selection)
			enterField(t, m, "AAda")
			if m.findSummary() != "" {
				t.Fatalf("reviewer inherited filters: %s", m.findSummary())
			}
			deliver(t, m, runes("maChecks passed"))
			if d := m.draft; d == nil || d.Op != "approve" || d.Author != "Ada" || d.thread != thread || d.ID != second {
				t.Fatalf("expected Ada to approve %s in thread %s:\n%s", second, thread, m.View())
			}
		})
	}
}

func TestPresentationPrivateComposition(t *testing.T) {
	privateHome(t)
	m := presentationModel(t)
	m.persist = true
	m.bindProfile()
	enter, esc := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, runes("$vhcsecret"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("\nVs fyq\x1b[2J"), Paste: true})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyTab})
	deliver(t, m, esc)
	if screen := flushProposal(t, m); !strings.Contains(screen, "Discard unsent") {
		t.Fatal(screen)
	}
	deliver(t, m, esc)
	deliver(t, m, enter)
	deliver(t, m, runes("AMira"))
	if m.author != "Jo" || !strings.Contains(m.View(), "Unsent work") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("VNprivate note"))
	deliver(t, m, enter)
	if screen := flushProposal(t, m); !strings.Contains(screen, `bytes [7,9) · "go"`) || !strings.Contains(screen, `secret\nVs fyq\x1b[2J`) || !strings.Contains(screen, "private note") || !strings.Contains(screen, "permanent shared history") {
		t.Fatal(screen)
	}
	m.loadDrafts(nil)
	if len(m.saved) != 0 || m.keptCount() != 0 {
		t.Fatal("private composition reached ordinary recovery")
	}
	deliver(t, m, runes("e"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, runes("changed"))
	deliver(t, m, esc)
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	if screen := m.View(); !strings.Contains(screen, "secret") || strings.Contains(screen, "changed") {
		t.Fatalf("discarded the original rather than the edit:\n%s", screen)
	}
	deliver(t, m, runes("d"))
	flushProposal(t, m)
	deliver(t, m, runes("y"))
	deliver(t, m, esc)
	deliver(t, m, runes("A"))
	if !strings.Contains(m.View(), "Unsent work") {
		t.Fatal("cover note alone did not block changing reviewer")
	}
	deliver(t, m, runes("VN"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, enter)
	deliver(t, m, esc)
	deliver(t, m, runes("AMira"))
	deliver(t, m, enter)
	if m.author != "Mira" || m.unsent() {
		t.Fatal(m.View())
	}
}

func TestPresentationStaleEditorAndNote(t *testing.T) {
	m := presentationModel(t)
	enter, esc := tea.KeyMsg{Type: tea.KeyEnter}, tea.KeyMsg{Type: tea.KeyEsc}
	deliver(t, m, runes("VNcheck both"))
	deliver(t, m, enter)
	deliver(t, m, esc)
	deliver(t, m, runes("$vhcquestion"))
	original := m.view
	v := original
	v.Revision, v.Markdown = "second", v.Markdown+"!"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, snapshotMsg{view: original})
	deliver(t, m, enter)
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	deliver(t, m, runes("s"))
	if !strings.Contains(m.View(), "STALE note") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("N"))
	deliver(t, m, enter)
	flushProposal(t, m)
	deliver(t, m, runes("s"))
	if !strings.Contains(m.View(), "STALE #1") {
		t.Fatal(m.View())
	}
	deliver(t, m, runes("r"))
	deliver(t, m, runes("gllvlc"))
	flushProposal(t, m)
	_, cmd := m.Update(runes("s"))
	if cmd == nil {
		t.Fatal(m.View())
	}
	r := m.batch.pending.request
	if r.Note != "check both" || r.Author != "Jo" || r.Revision != "first" || !reflect.DeepEqual(r.Comments, []review.DraftComment{{Start: 3, Quote: "go", Body: "question"}}) {
		t.Fatalf("wrong reselection: %+v", r)
	}
}

func TestPresentationRegionsOnSameImage(t *testing.T) {
	const quote = "![Plan](panel.png)"
	m := presentView(t, session.View{DocumentID: "doc", Revision: "first", Markdown: quote})
	m.resize(120, 36)
	left := artifact.Target{
		Kind: "region", Artifact: artifact.Ref{Kind: "image", Key: "id:panel"},
		Image: artifact.Image{Path: "panel.png", SHA256: strings.Repeat("a", 64)},
		Rect:  artifact.Rect{Width: 5000, Height: 10000},
	}
	right := left
	right.Rect.X = 5000
	m.view.Artifacts = []artifact.Entry{{Target: artifact.Target{Kind: "artifact", Artifact: left.Artifact}, End: len(quote), Image: left.Image}}
	m.privateTarget(0, quote, left)
	enterField(t, m, "Left")
	m.privateTarget(0, quote, right)
	enterField(t, m, "Right")
	m.privateSelection(0, quote)
	enterField(t, m, "Text")
	deliver(t, m, runes("V"))
	screen := flushProposal(t, m)
	if !strings.Contains(screen, "region 0,0,5000,10000") || !strings.Contains(screen, "region 5000,0,5000,10000") ||
		!strings.Contains(screen, left.Image.SHA256) || strings.Count(screen, quote) != 3 {
		t.Fatal(screen)
	}
	deliver(t, m, runes("nd"))
	if screen := flushProposal(t, m); !strings.Contains(screen, "5000,0,5000,10000") {
		t.Fatal(screen)
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	enterField(t, m, "e!")
	flushProposal(t, m)
	_, cmd := m.Update(runes("s"))
	if cmd == nil {
		t.Fatal(m.View())
	}
	attempt := m.batch.pending
	want := []review.DraftComment{
		{Quote: quote, Target: left, Body: "Left"},
		{Quote: quote, Target: right, Body: "Right!"},
		{Quote: quote, Body: "Text"},
	}
	if !reflect.DeepEqual(attempt.request.Comments, want) {
		t.Fatalf("wrong ordered batch: %+v", attempt.request)
	}
	m.Update(deliveryMsg{attempt: attempt, err: session.ErrSubmissionUncertain})
	v := m.view
	v.Revision, v.Markdown = "changed", "Removed."
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("r"))
	if screen := flushProposal(t, m); !strings.Contains(screen, "retry unchanged") || !strings.Contains(screen, "Right!") {
		t.Fatal(screen)
	}
	_, cmd = m.Update(runes("s"))
	if cmd == nil || !reflect.DeepEqual(m.batch.pending.request, attempt.request) ||
		!reflect.DeepEqual(m.batch.pending.request.Comments, want) {
		t.Fatal("uncertain retry changed the reviewed selections")
	}
}

func TestPresentationStaleTargetReselection(t *testing.T) {
	const quote = "A[Run] --> B[Run]"
	const source = "```mermaid\nflowchart LR\n%% id: plan\n" + quote + "\n```"
	m := presentView(t, session.View{DocumentID: "doc", Revision: "first", Markdown: source})
	m.resize(120, 36)
	a := artifact.Target{Kind: "node", Artifact: artifact.Ref{Kind: "flowchart", Key: "id:plan"}, Element: "A"}
	b := a
	b.Element = "B"
	m.privateTarget(strings.Index(source, quote), quote, a)
	deliver(t, m, runes("Run?"))
	v := m.view
	v.Revision, v.Markdown = "second", "é\n\n"+source
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	enterField(t, m, "Ve!")
	if screen := flushProposal(t, m); !strings.Contains(screen, "Selected revision first") ||
		!strings.Contains(screen, "Target: node A") || !strings.Contains(screen, "Run?!") {
		t.Fatal(screen)
	}
	if _, cmd := m.Update(runes("s")); cmd != nil || m.batch.pending != nil || !strings.Contains(m.View(), "STALE #1") {
		t.Fatal("editing a body must not refresh a stale target")
	}
	deliver(t, m, runes("r"))
	start := strings.Index(v.Markdown, quote)
	m.view.Artifacts = []artifact.Entry{{Target: artifact.Target{Kind: "artifact", Artifact: b.Artifact},
		Elements: []artifact.Element{{Target: b, Start: start, End: start + len(quote)}}}}
	m.privateTarget(start, quote, b)
	flushProposal(t, m)
	_, cmd := m.Update(runes("s"))
	want := review.DraftComment{Start: start, Quote: quote, Target: b, Body: "Run?!"}
	if cmd == nil || m.batch.pending.request.Revision != "second" ||
		!reflect.DeepEqual(m.batch.pending.request.Comments, []review.DraftComment{want}) {
		t.Fatalf("wrong explicit reselection: %s", m.View())
	}
	m.Update(deliveryMsg{attempt: m.batch.pending, err: session.ErrSubmissionRejected})
	deliver(t, m, runes("r"))
	m.privateSelection(start, quote)
	flushProposal(t, m)
	_, cmd = m.Update(runes("s"))
	want.Target = artifact.Target{}
	if cmd == nil || !reflect.DeepEqual(m.batch.pending.request.Comments, []review.DraftComment{want}) {
		t.Fatal("explicit passage reselection retained a previous target")
	}
}

func TestPresentationCompactPreview(t *testing.T) {
	m := presentationModel(t)
	deliver(t, m, runes("$vhcfirst"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("V"))
	deliver(t, m, tea.WindowSizeMsg{Width: 22, Height: 8})
	if screen := flushProposal(t, m); !strings.Contains(screen, "Note shared forever") || !strings.Contains(screen, "bytes [7,9)") {
		t.Fatal(screen)
	}
	deliver(t, m, runes("j"))
	if !strings.Contains(m.View(), "first") {
		t.Fatal("cannot scroll to comment body")
	}
	deliver(t, m, runes("d"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	deliver(t, m, runes("e"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlU})
	deliver(t, m, runes("another"))
	deliver(t, m, tea.WindowSizeMsg{Width: 35, Height: 13})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if screen := flushProposal(t, m); !strings.Contains(screen, "another") || strings.Contains(screen, "first\"") {
		t.Fatal(screen)
	}
}

func TestPresentationRequiresVisibleIntent(t *testing.T) {
	m := presentationModel(t)
	deliver(t, m, runes("VNprivate"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	beforePaint := &inputRead{frame: m.display.Load()}
	flushProposal(t, m)
	deliver(t, m, inputKey{runes("s"), beforePaint, beforePaint})
	deliver(t, m, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("sfyq")})
	deliver(t, m, runes("f"))
	if !strings.Contains(m.View(), "Unsent work") || m.batch.pending != nil {
		t.Fatal(m.View())
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	deliver(t, m, runes("y"))
	if m.ctx.Err() != nil || !strings.Contains(flushProposal(t, m), "Discard unsent") {
		t.Fatal("quit accepted before warning was displayed")
	}
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(m.View(), "private") {
		t.Fatal("quit cancellation lost note")
	}
	m = presentationModel(t)
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	deliver(t, m, runes("fy"))
	deliver(t, m, runes("y"))
	if !strings.Contains(flushProposal(t, m), "Finish review?") || m.batch.pending != nil {
		t.Fatal("finished before confirmation was displayed")
	}
	_, cmd := m.Update(runes("yy"))
	if cmd == nil || !m.batch.pending.request.Finish || m.batch.pending.request.Note != "" || len(m.batch.pending.request.Comments) != 0 {
		t.Fatal("expected an independent finish operation")
	}
}

func TestPresentationIdentityLossQuarantinesWork(t *testing.T) {
	for _, change := range []string{"instance", "document", "presentation", "ordinary", "login", "denial"} {
		t.Run(change, func(t *testing.T) {
			m := presentationModel(t)
			deliver(t, m, runes("VNprivate"))
			deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
			flushProposal(t, m)
			_, send := m.Update(runes("s"))
			if send == nil {
				t.Fatal(m.View())
			}
			attempt := m.batch.pending
			msg := snapshotMsg{view: m.view}
			switch change {
			case "instance":
				msg.view.Instance = "replacement"
			case "document":
				msg.view.DocumentID = "replacement"
			case "presentation":
				msg.view.Presentation = &session.Presentation{ReviewID: "other"}
			case "ordinary":
				msg.view.Presentation = nil
			case "login":
				msg.view.Actor = &session.Actor{Name: "Jo", Role: "editor"}
			case "denial":
				msg.err = session.ErrAccess
			}
			deliver(t, m, msg)
			deliver(t, m, deliveryMsg{attempt: attempt, receipt: review.Receipt{Cursor: 1}})
			deliver(t, m, runes("Vs"))
			if screen := m.View(); strings.Contains(screen, "private") || !strings.Contains(screen, "Review changed") || m.batch.note != "private" {
				t.Fatal(screen)
			}
			deliver(t, m, runes("q"))
			if !strings.Contains(flushProposal(t, m), "Discard unsent") {
				t.Fatal(m.View())
			}
			_, quit := m.Update(runes("y"))
			requireQuit(t, quit)
		})
	}
}

func TestPresentationComparisonUnavailable(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, cause := range []string{"stream", "snapshot", "obsolete snapshot", "denied read", "write", "presence"} {
		t.Run(cause, func(t *testing.T) {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if cause == "denied read" {
					w.WriteHeader(http.StatusForbidden)
					return
				}
				http.NotFound(w, r)
			}))
			defer s.Close()
			m := presentationModel(t)
			m.target = s.URL
			deliver(t, m, runes("$vhcUnsent"))
			deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
			deliver(t, m, runes("K"))
			deliver(t, m, connectionMsg{false})
			if !strings.Contains(m.View(), "Baseline: available") {
				t.Fatal("transient interruption discarded the pass")
			}
			m.Update(connectionMsg{true})
			deliver(t, m, snapshotMsg{view: m.view})
			if !strings.Contains(m.View(), "Baseline: available") {
				t.Fatal("unchanged reconnect discarded the pass")
			}
			var msg tea.Msg
			switch cause {
			case "stream":
				msg = stoppedMsg{err: session.Watch(t.Context(), s.URL, func() { t.Error("unexpected event") })}
			case "presence":
				msg = presenceMsg{finished: true, err: session.ErrDocumentUnavailable}
			case "write":
				_, err := session.Apply(t.Context(), s.URL, session.Action{
					Op: "highlight", Author: m.author, Quote: "go", Revision: m.view.Revision, Instance: m.view.Instance,
				})
				msg = appliedMsg{err: err}
			default:
				_, err := session.Read(t.Context(), s.URL)
				m.obsolete = cause == "obsolete snapshot"
				msg = snapshotMsg{err: err}
			}
			m.Update(msg)
			m.Update(runes("y"))
			m.Update(tea.KeyMsg{Type: tea.KeyF6})
			m.Update(runes("OKS"))
			if m.live != (liveState{}) || m.compare != nil || !strings.Contains(m.View(), "Presentation unavailable") {
				t.Fatalf("pass still accessible after %s failed", cause)
			}
			if !m.streaming {
				m.Update(connectionMsg{true})
			}
			deliver(t, m, snapshotMsg{view: m.view})
			if m.draft == nil || m.draft.Body != "Unsent" || !strings.Contains(m.View(), "Unsent") {
				t.Fatal("lost or edited private draft on reconnect")
			}
			deliver(t, m, tea.KeyMsg{Type: tea.KeyF6})
			if !strings.Contains(m.View(), "Baseline: missing") {
				t.Fatal("old pass reappeared on reconnect")
			}
		})
	}
}

func TestReceiptDoesNotRestorePresentationAccess(t *testing.T) {
	m := presentationModel(t)
	deliver(t, m, runes("OKO"))
	enterField(t, m, "VNprivate")
	flushProposal(t, m)
	m.Update(runes("s"))
	attempt := m.batch.pending
	m.Update(stoppedMsg{err: session.ErrDocumentUnavailable})
	m.Update(deliveryMsg{attempt: attempt, receipt: review.Receipt{Cursor: 1}})
	deliver(t, m, runes("OK"))
	if m.batch.receipt == nil || m.live.pass != nil || !strings.Contains(m.View(), "Presentation unavailable") {
		t.Fatal("late receipt must confirm delivery without restoring access to the previous source")
	}
}

func TestPresentationSubmissionListenerReplacement(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, mode := range []string{"first", "retry"} {
		t.Run(mode, func(t *testing.T) {
			m := presentationModel(t)
			m.view.Path, m.view.Threads = "plan.md", []session.Thread{}
			m.view.Revision = (document.Snapshot{Markdown: []byte(m.view.Markdown)}).Revision()
			snapshot, err := json.Marshal(m.view)
			if err != nil {
				t.Fatal(err)
			}
			var reads, writes, leaked atomic.Int32
			replacement := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					leaked.Add(1)
				}
				w.WriteHeader(http.StatusForbidden)
			})}
			defer replacement.Close()
			var original *httptest.Server
			original = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					writes.Add(1)
					panic(http.ErrAbortHandler) // Lose the first receipt to enable a real retry.
				}
				if reads.Add(1) == 2 || mode == "first" {
					addr := original.Listener.Addr().String()
					if err := original.Listener.Close(); err != nil {
						t.Error(err)
						return
					}
					listener, err := net.Listen("tcp", addr)
					if err != nil {
						t.Error(err)
						return
					}
					go replacement.Serve(listener)
					w.Header().Set("Connection", "close")
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write(snapshot)
			}))
			original.Start()
			defer original.Close()
			m.target = original.URL
			enterField(t, m, "VNprivate")
			send := func() {
				flushProposal(t, m)
				_, cmd := m.Update(runes("s"))
				if cmd == nil {
					t.Fatal(m.View())
				}
				m.Update(cmd()) // Do not run the subsequent background refresh.
			}
			send()
			if mode == "retry" {
				if m.batch.pending == nil || writes.Load() != 1 {
					t.Fatal("lost receipt did not leave one uncertain send")
				}
				id := m.batch.pending.request.SubmissionID
				send()
				if m.batch.pending == nil || m.batch.pending.request.SubmissionID != id {
					t.Error("failed retry lost the original submission")
				}
			} else if m.batch.pending != nil {
				t.Error("failed preflight made unsent work uneditable")
			}
			if reads.Load() != writes.Load()+1 || leaked.Load() != 0 || m.batch.note != "private" {
				t.Fatalf("preflights=%d original POSTs=%d replacement POSTs=%d note retained=%v",
					reads.Load(), writes.Load(), leaked.Load(), m.batch.note == "private")
			}
		})
	}
}

func TestPresentationRecoverRejectedSend(t *testing.T) {
	t.Setenv("DOCT_ORIGIN", "")
	t.Setenv("DOCT_TOKEN", "")
	for _, tc := range []struct {
		name            string
		status          int
		body            string
		retry, editable bool
	}{
		{"capacity", 400, `{"error":"too large","code":"submission_rejected"}`, true, true},
		{"permission", 403, `{"error":"read only","code":"submission_rejected"}`, true, true},
		{"write", 500, `{"error":"not staged","code":"submission_rejected"}`, true, true},
		{"busy after check", 503, `{"error":"busy","code":"submission_rejected"}`, true, true},
		{"lock busy", 503, `{"error":"busy"}`, true, false},
		{"ambiguous write", 500, `{"error":"not staged","code":"unknown","code":"submission_rejected"}`, true, false},
		{"unchecked", 400, `{"error":"too large"}`, true, false},
		{"denied before replay", 403, `{"error":"read only"}`, true, false},
		{"unavailable", 404, `{"error":"unavailable"}`, false, true},
		{"unavailable retry", 404, `{"error":"unavailable"}`, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := presentationModel(t)
			m.view.Path, m.view.Threads = "plan.md", []session.Thread{}
			m.view.Revision = (document.Snapshot{Markdown: []byte(m.view.Markdown)}).Revision()
			snapshot, err := json.Marshal(m.view)
			if err != nil {
				t.Fatal(err)
			}
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/api/document" {
					w.Write(snapshot)
					return
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer s.Close()
			m.target = s.URL
			deliver(t, m, runes("OKO"))
			enterField(t, m, "VNprivate")
			flushProposal(t, m)
			if tc.retry {
				m.Update(runes("s"))
				deliver(t, m, deliveryMsg{attempt: m.batch.pending, err: session.ErrSubmissionUncertain})
				flushProposal(t, m)
			}
			_, cmd := m.Update(runes("s"))
			original := m.batch.pending.request
			deliver(t, m, cmd())
			if (m.live.pass == nil) != (tc.status == http.StatusNotFound) {
				t.Fatal("pass must end on binding loss, not on an ordinary submission failure")
			}
			if m.batch.locked != "" || m.batch.note != "private" || (m.batch.pending == nil) != tc.editable {
				t.Fatalf("unexpected state after restored snapshot:\n%s", m.View())
			}
			if tc.editable {
				enterField(t, m, "N!")
				if m.batch.note != "private!" {
					t.Fatal(m.View())
				}
			}
			flushProposal(t, m)
			_, cmd = m.Update(runes("s"))
			if cmd == nil || (original.SubmissionID != m.batch.pending.request.SubmissionID) != tc.editable {
				t.Fatalf("wrong submission identity on next send:\n%s", m.View())
			}
		})
	}
}

func TestPresentationUncertainKeepsExactRequest(t *testing.T) {
	m := presentationModel(t)
	deliver(t, m, runes("$vhcfirst"))
	deliver(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	deliver(t, m, runes("V"))
	flushProposal(t, m)
	_, cmd := m.Update(runes("ss"))
	if cmd == nil {
		t.Fatal(m.View())
	}
	first := m.batch.pending
	m.Update(deliveryMsg{attempt: first, err: session.ErrSubmissionUncertain})
	v := m.view
	p := *v.Presentation
	p.Cursor, p.Finished = 3, true
	v.Presentation, v.Revision, v.Markdown = &p, "later", "later"
	deliver(t, m, snapshotMsg{view: v})
	deliver(t, m, runes("e"))
	if screen := flushProposal(t, m); !strings.Contains(screen, "Unconfirmed") || !strings.Contains(screen, "first") || !strings.Contains(screen, first.request.SubmissionID) {
		t.Fatal(screen)
	}
	_, cmd = m.Update(runes("s"))
	retry := m.batch.pending
	if cmd == nil || !reflect.DeepEqual(first.request, retry.request) || retry.cursor != 0 {
		t.Fatal("retry changed the original request or receipt floor")
	}
	r := review.Receipt{ReviewID: first.request.ReviewID, DocumentID: "doc", Instance: "instance", Revision: "first", Cursor: 1, SubmissionID: first.request.SubmissionID, ThreadIDs: []string{"t"}}
	deliver(t, m, deliveryMsg{attempt: first, receipt: r})
	if !m.unsent() {
		t.Fatal("late result cleared a pending retry")
	}
	m.Update(deliveryMsg{attempt: retry, receipt: r})
	if m.unsent() || !m.view.Presentation.Finished || m.view.Presentation.Cursor != 3 || !strings.Contains(m.View(), "Review sent · cursor 1") {
		t.Fatal(m.View())
	}
}
