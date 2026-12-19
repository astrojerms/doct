package tui

import (
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/astrojerms/doct/internal/preferences"
	"github.com/astrojerms/doct/internal/review"
	"github.com/astrojerms/doct/internal/revision"
	"github.com/astrojerms/doct/internal/session"
	"github.com/astrojerms/doct/internal/strictjson"
	tea "github.com/charmbracelet/bubbletea"
)

// passBinding is the exact context a live pass belongs to. Any difference,
// including a reviewer name differing only by case, discards the pass.
type passBinding struct {
	instance, document, review, reviewer string
	actor                                session.Actor
	authenticated                        bool
}

// A live pass holds only the inspected Markdown, its revision and the
// visible-record fingerprints. It is never sent anywhere.
type livePass struct {
	binding       passBinding
	revision      string
	markdown      string
	records       revision.Fingerprints
	kept          time.Time
	restored      bool
	otherListener bool
}

// A new in-memory pass does not replace the encrypted copy until S.
type passStorage struct {
	store    *preferences.Recovery
	at       time.Time
	origin   string
	issue    string
	previous bool
}

func (s passStorage) timestamp() string { return s.at.UTC().Format(time.RFC3339) }

type liveState struct {
	passStorage
	pass   *livePass
	failed bool // a deliberate restore failed
	bound  passBinding
}

type pendingSave struct {
	passStorage
	code  string
	bound passBinding
}

// savedPass is the complete saved record: the pass, its listener origin and
// save time. The binding is authenticated by the encryption scope.
type savedPass struct {
	Version  int                   `json:"version"`
	Origin   string                `json:"origin"`
	Instance string                `json:"instance"`
	SavedAt  time.Time             `json:"saved_at"`
	Revision string                `json:"revision"`
	Markdown string                `json:"markdown"`
	Records  revision.Fingerprints `json:"records"`
}

func reviewThreads(v session.View) []review.Thread {
	out := make([]review.Thread, len(v.Threads))
	for i := range v.Threads {
		out[i] = v.Threads[i].Thread
	}
	return out
}

func (m *model) passBinding() passBinding {
	b := passBinding{instance: m.view.Instance, document: m.view.DocumentID, reviewer: m.reviewer()}
	if p := m.view.Presentation; p != nil {
		b.review = p.ReviewID
	}
	if a := m.view.Actor; a != nil {
		b.actor, b.authenticated = *a, true
	}
	return b
}

// livePass discards the pass, any failure and the saved record handle as
// soon as the access, listener, reviewer, document or presentation changes.
func (m *model) livePass() *livePass {
	l := &m.live
	if (l.pass != nil || l.failed || l.store != nil) && l.bound != m.passBinding() {
		*l = liveState{}
	}
	return l.pass
}

func (l *liveState) labels() []string {
	var lines []string
	prefix, images := "Pass: ", "Images not compared · a live pass holds no images"
	if l.store == nil || l.previous {
		lines = append(lines, prefix+"kept for this session only · kept "+l.pass.kept.UTC().Format(time.RFC3339))
		prefix = "Earlier pass: "
	} else if l.pass.restored {
		prefix, images = "Pass: restored · ", "Current images not verified against the pass"
	}
	if l.store != nil {
		status := l.issue
		if status == "" {
			status = "saved encrypted locally"
		}
		lines = append(lines, prefix+status+" · "+l.timestamp(), "Saved origin "+Safe(l.origin))
	}
	return append(lines, images)
}

func (m *model) refreshPassLabel() {
	c := m.compare
	c.origin = m.live.labels()
	if delta := m.layoutCompareHeader(); c.top > 0 {
		c.top = min(max(0, c.top+delta), m.lastComparePage())
	}
}

func (m *model) origin() string {
	u, err := url.Parse(m.target)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Scheme) + "://" + u.Host
}

// Only ordinary open loopback reviews and trusted local presentations may
// write a pass to personal storage. Protected and remote reviews never do.
func (m *model) canSavePass() bool {
	if !m.remote || m.work != nil || m.view.Actor != nil {
		return false
	}
	u, err := url.Parse(m.target)
	if err != nil || !strings.EqualFold(u.Scheme, "http") || u.User != nil {
		return false
	}
	addr, err := netip.ParseAddr(u.Hostname())
	return err == nil && addr.IsLoopback() && addr.Zone() == ""
}

func (m *model) livePassKey(key string) {
	c := m.compare
	if c.local {
		m.notice = "Local reviews use the durable pass · M mark reviewed"
		return
	}
	switch key {
	case "K":
		if c.outdated || c.afterRevision != m.view.Revision {
			m.notice = "Outdated · u to recompute before keeping a pass"
			return
		}
		m.livePass()
		m.live.failed = false
		m.live.previous = m.live.store != nil
		m.live.pass = &livePass{binding: m.passBinding(), revision: m.view.Revision, markdown: m.view.Markdown,
			records: revision.RecordFingerprints(reviewThreads(m.view)), kept: time.Now()}
		m.live.bound = m.live.pass.binding
		m.connectedComparison()
		m.notice = "Pass kept for this session only"
	case "S":
		m.startSave()
	case "R":
		switch {
		case !m.canSavePass():
			m.notice = "Saved passes are unavailable for this review"
		case !m.streaming || m.syncing:
			m.notice = "Reconnect before restoring"
		default:
			code := ""
			c.entry = &code
		}
	case "X":
		m.discardPass()
	}
}

func (m *model) startSave() {
	c := m.compare
	p := m.livePass()
	switch {
	case !m.canSavePass():
		m.notice = "Saving unavailable for protected or remote reviews · pass ends with this session"
		return
	case p == nil:
		m.notice = "Keep a pass first with K"
		return
	case m.live.store != nil:
		m.writePass(m.live.store)
		return
	}
	store, code, err := preferences.ProtectPass(m.view.DocumentID, p.binding.review, p.binding.reviewer)
	if err != nil {
		c.problem = "Not saved · encryption unavailable · pass kept only in memory"
		return
	}
	c.saving = &pendingSave{passStorage: passStorage{store: store}, code: code, bound: p.binding}
	m.beginCompareDialog("save")
}

func (m *model) savePass() {
	c := m.compare
	s := c.saving
	c.confirm, c.saving = "", nil
	if p := m.livePass(); p == nil || s == nil || p.binding != s.bound {
		m.notice = "Pass no longer applies · nothing saved"
		return
	}
	m.writePass(s.store)
}

// Fingerprints enforces its own restore constraints when marshaled. Check
// the rest of the record before giving storage a chance to replace a pass.
func (s *savedPass) valid() bool {
	return s.Version == 1 && s.Origin != "" && s.Instance != "" && !s.SavedAt.IsZero() && validRevision(s.Revision)
}

func (m *model) writePass(store *preferences.Recovery) {
	p := m.live.pass
	s := savedPass{Version: 1, Origin: m.origin(), Instance: m.view.Instance,
		SavedAt: time.Now().UTC().Truncate(time.Second), Revision: p.revision, Markdown: p.markdown, Records: p.records}
	err := preferences.ErrUnlockPass
	if s.valid() {
		var data []byte
		data, err = json.Marshal(s)
		if err == nil {
			err = store.Save(data)
		}
	}
	m.passSaveResult(passStorage{store: store, at: s.SavedAt, origin: s.Origin}, err)
}

func (m *model) passSaveResult(saved passStorage, err error) {
	switch {
	case err == nil:
		m.notice = "Pass saved encrypted · R and the code restore it"
	case errors.Is(err, preferences.ErrRecoveryUncertain):
		saved.issue = "durability uncertain · keep the code"
		m.compare.problem = "Pass durability uncertain · keep the code · R to restore or X to discard"
	default:
		m.compare.problem = "Not saved · pass kept only in memory"
		if m.live.store != nil && !m.live.previous {
			m.compare.problem = "Not saved · previous save not replaced"
		}
		if m.live.store != nil && errors.Is(err, preferences.ErrDraftChanged) {
			m.live.issue = "saved copy changed or removed"
			m.compare.problem = "Not saved · saved copy changed or removed · R to restore"
			m.refreshPassLabel()
		}
		return
	}
	m.live.passStorage = saved
	m.live.pass.restored = false
	m.refreshPassLabel()
}

func (m *model) discardPass() {
	m.livePass()
	if s := m.live.store; s != nil {
		if err := s.Discard(); err != nil {
			m.live.issue = "discard unconfirmed · keep the code"
			m.compare.problem = "Cannot confirm discard · " + err.Error()
			if errors.Is(err, preferences.ErrDraftChanged) {
				m.live.issue = "saved copy changed or removed"
				m.compare.problem = "Saved pass changed or removed · not discarded · R to restore"
			}
			m.refreshPassLabel()
			return
		}
	} else if m.live.pass == nil {
		m.notice = "No pass to discard"
		return
	}
	m.live = liveState{}
	m.connectedComparison()
	m.notice = "Pass discarded"
}

func (m *model) passCodeKey(k tea.KeyMsg) tea.Cmd {
	c := m.compare
	code := c.entry
	if k.Alt || k.Paste && k.Type != tea.KeyRunes {
		return nil
	}
	switch k.Type {
	case tea.KeyEsc:
		c.entry, c.problem = nil, ""
	case tea.KeyCtrlU:
		*code, c.problem = "", ""
	case tea.KeyBackspace, tea.KeyCtrlH:
		if n := len(*code); n > 0 {
			*code = (*code)[:n-1]
		}
	case tea.KeyRunes:
		// Never interpret any of it as a shortcut. Oversize input needs a fresh entry.
		if len(*code)+len(string(k.Runes)) > 128 {
			*code, c.problem = "", "Too long · Ctrl+U clear"
			return nil
		}
		*code += string(k.Runes)
	case tea.KeyEnter:
		if !m.streaming || m.syncing {
			c.problem = "Reconnect before restoring"
			return nil
		}
		m.restorePass(*code)
	}
	return nil
}

func requiredPassFields(field string, value any) error {
	keys, ok := value.(map[string]bool)
	if !ok || field != "" {
		return nil
	}
	for _, key := range []string{"version", "origin", "instance", "saved_at", "revision", "markdown", "records"} {
		if !keys[key] {
			return preferences.ErrUnlockPass
		}
	}
	return nil
}

func validRevision(r string) bool {
	d, ok := strings.CutPrefix(r, "sha256:")
	return ok && len(d) == 64 && strings.Trim(d, "0123456789abcdef") == ""
}

// A failed restore reveals nothing about whether a pass exists and leaves
// the baseline unavailable, with no other pass substituted.
func (m *model) restorePass(code string) {
	c := m.compare
	c.entry, c.problem = nil, ""
	b := m.passBinding()
	store, data, err := preferences.UnlockPass(b.document, b.review, b.reviewer, code)
	var s savedPass
	if err == nil {
		err = strictjson.Decode(data, &s, requiredPassFields)
	}
	if err != nil || !s.valid() {
		m.live = liveState{failed: true, bound: b}
		m.connectedComparison()
		m.notice = "Cannot restore · check code, reviewer and review"
		return
	}
	m.beginCompareDialog("restore")
	c.candidate = &livePass{revision: s.Revision, markdown: s.Markdown, records: s.Records, restored: true,
		otherListener: s.Instance != m.view.Instance || s.Origin != m.origin()}
	c.saving = &pendingSave{passStorage: passStorage{store: store, at: s.SavedAt, origin: s.Origin}, bound: b}
}

func (m *model) adoptPass() {
	c := m.compare
	p, s := c.candidate, c.saving
	if !m.streaming || m.syncing {
		c.problem = "Reconnect before restoring"
		return
	}
	c.confirm, c.candidate, c.saving, c.problem = "", nil, nil, ""
	if s.bound != m.passBinding() {
		m.notice = "Review changed · restore again"
		return
	}
	p.binding, p.kept = s.bound, time.Now()
	m.live = liveState{pass: p, passStorage: s.passStorage, bound: p.binding}
	m.connectedComparison()
	m.notice = "Pass restored · encrypted copy kept locally"
}
