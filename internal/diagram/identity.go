package diagram

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
)

// Element identifies a diagram member and its complete statement in Parse's
// input. Reason is nonempty for choices that cannot be selected uniquely.
type Element struct {
	Kind, Key, Description, Reason string
	Start, End                     int
}

var (
	portableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,63}$`)
	edgeDigest   = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidName checks an authored artifact or connection name, not a Mermaid ID.
func ValidName(name string) bool {
	return len(name) <= 64 && portableName.MatchString(name)
}

func hintName(comment, prefix string) (string, bool) {
	value, ok := strings.CutPrefix(strings.TrimLeft(comment, " \t"), prefix)
	if !ok {
		return "", false
	}
	name := strings.Trim(value, " \t")
	if !ValidName(name) {
		return "", true
	}
	return name, true
}

// Names returns every id hint, including duplicates and an empty string for
// each malformed hint. Even a source-only fallback can compete for a name.
func Names(source string) []string {
	var names []string
	for line := range strings.SplitSeq(source, "\n") {
		comment, ok := strings.CutPrefix(strings.TrimLeft(strings.TrimSuffix(line, "\r"), " \t"), "%%")
		if ok {
			if name, hinted := hintName(comment, "id:"); hinted {
				names = append(names, name)
			}
		}
	}
	return names
}

func familyKind(family string) Kind {
	switch family {
	case "flowchart":
		return Flowchart
	case "state":
		return State
	case "sequence":
		return Sequence
	case "er":
		return ER
	}
	return ""
}

// ValidElement checks the grammar of a stored identity. Existence and
// uniqueness require a fresh comparison against the actual drawing.
func ValidElement(family, kind, key string) bool {
	diagram := familyKind(family)
	if diagram == "" {
		return false
	}
	switch kind {
	case "node":
		return diagram != Sequence && (validID(diagram, key) || diagram == State && (key == "[*]:start" || key == "[*]:end"))
	case "participant":
		return diagram == Sequence && validID(Sequence, key)
	case "edge":
		if name, ok := strings.CutPrefix(key, "id:"); ok {
			return ValidName(name)
		}
		from, rest, _ := strings.Cut(key, "->")
		to, digest, _ := strings.Cut(rest, "@sha256:")
		return (validID(diagram, from) || diagram == State && from == "[*]:start") &&
			(validID(diagram, to) || diagram == State && to == "[*]:end") && edgeDigest.MatchString(digest)
	}
	return false
}

// MatchesStatement checks a stored member against its entire original logical
// statement. A preceding edge name is outside the quote: only a single
// connection could have received it. The full drawing must verify the name.
func MatchesStatement(family, kind, key, quote string) bool {
	if len(quote) > MaxSource {
		return false
	}
	d := &Diagram{Kind: familyKind(family)}
	lines := statements(quote, d.Kind)
	if len(lines) == 0 || lines[0].Span.Start != 0 || lines[len(lines)-1].Span.End != len(quote) {
		return false
	}
	if len(lines) != 1 && !(d.Kind == ER && kind == "node") {
		return false
	}
	var ok bool
	switch d.Kind {
	case Flowchart, State:
		ok = parseGraph(d, lines)
	case Sequence:
		// Activation pairs can span statements. Check the event itself,
		// without requiring the rest of its lifeline in this quote.
		ok = parseSequence(d, lines)
	case ER:
		ok = parseER(d, lines)
	}
	if !ok || !withinLimits(d) {
		return false
	}
	switch kind {
	case "node":
		for _, n := range d.Nodes {
			if n.ID == key && !n.member.ambiguous && n.member.span == (Span{0, len(quote)}) {
				return true
			}
		}
	case "participant":
		// Closing an activation cannot be the first use of its sender.
		if len(d.Messages) == 1 && d.Messages[0].Activation < 0 && d.Messages[0].From == key {
			return false
		}
		for _, p := range d.Participants {
			if p.ID == key {
				return true
			}
		}
	case "edge":
		named := strings.HasPrefix(key, "id:")
		if len(d.Messages) == 1 {
			m := &d.Messages[0]
			return m.Arrow != "" && (named || key == edgeKey(d.Kind, m.From, m.To, m.connector(), "", "", m.Label))
		}
		if named {
			return len(d.Edges) == 1
		}
		matches := 0
		for _, e := range d.Edges {
			if key == edgeKey(d.Kind, e.From, e.To, string(e.Arrow), string(e.Left), string(e.Right), e.Label) {
				matches++
			}
		}
		return matches == 1
	}
	return false
}

// member binds a model object to one statement and one drawing-local ordinal.
// Neither the ordinal nor the statement's position is part of its identity.
type member struct {
	span                Span
	index               int
	declared, ambiguous bool
	name                string
}

func (m *member) use(span Span, declaration bool) {
	if declaration && m.declared {
		m.ambiguous = true
	} else if declaration || m.span.End == 0 {
		m.span = span
		m.declared = declaration
	}
}

type edgeHint struct {
	name      string
	ambiguous bool
}

func (line statement) connection(segment Span) member {
	// A named chain cannot assign the name to any one segment. Unnamed
	// segments may still have distinct endpoint/arrow/label identities.
	return member{
		span: line.Span, name: line.hint.name,
		ambiguous: line.hint.ambiguous || line.hint.name != "" && segment != line.Span,
	}
}

func (d *Diagram) indexMembers() {
	order := make([]*member, 0, len(d.Nodes)+len(d.Edges)+len(d.Participants)+len(d.Messages))
	for i := range d.Nodes {
		order = append(order, &d.Nodes[i].member)
	}
	for i := range d.Participants {
		order = append(order, &d.Participants[i].member)
	}
	for i := range d.Edges {
		order = append(order, &d.Edges[i].member)
	}
	for i := range d.Messages {
		if d.Messages[i].Arrow != "" {
			order = append(order, &d.Messages[i].member)
		}
	}
	// A later declaration supersedes an implicit use for evidence without
	// changing the renderer's model order. Keep chain segments in order.
	slices.SortStableFunc(order, func(a, b *member) int { return cmp.Compare(a.span.Start, b.span.Start) })
	for i, m := range order {
		m.index = i
	}
	d.memberCount = len(order)
}

func (m member) element(kind, key, description string) Element {
	e := Element{Kind: kind, Key: key, Description: description, Start: m.span.Start, End: m.span.End}
	if m.ambiguous {
		e.Reason = "ambiguous"
	}
	return e
}

func describe(id, label string) string {
	if label == "" || label == id {
		return id
	}
	return id + ": " + label
}

// IDs, parsed labels and connector tokens cannot contain NUL. Keep field
// boundaries even for empty labels and punctuation inside quoted strings.
func digest(fields ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(fields, "\x00")))
	return hex.EncodeToString(sum[:])
}

func edgeKey(kind Kind, from, to, arrow, left, right, label string) string {
	return from + "->" + to + "@sha256:" + digest("doct-edge-v1", string(kind), from, to, arrow, left, right, label)
}

func (m *Message) connector() string {
	arrow := string(m.Arrow)
	switch m.Activation {
	case 1:
		arrow += "+"
	case -1:
		arrow += "-"
	}
	return arrow
}

// Identity describes a complete drawing in the same order as the SVG's
// data-element ordinals. A caller must withhold choices on preview fallback.
func Identity(d *Diagram) (signature string, elements []Element) {
	elements = make([]Element, d.memberCount)
	parts := make([]string, 0, d.memberCount+2)
	parts = append(parts, "doct-diagram-v1", string(d.Kind))
	for _, n := range d.Nodes {
		parts = append(parts, "node:"+n.ID)
		elements[n.member.index] = n.member.element("node", n.ID, describe(n.ID, n.Label))
	}
	for _, p := range d.Participants {
		parts = append(parts, "participant:"+p.ID)
		elements[p.member.index] = p.member.element("participant", p.ID, describe(p.ID, p.Label))
	}
	counts := make(map[string]int, len(d.Edges)+len(d.Messages))
	connection := func(m member, from, to, arrow, left, right, label string) {
		key := edgeKey(d.Kind, from, to, arrow, left, right, label)
		// Count even named relationships against anonymous ones. Giving one
		// of two identical arrows a name cannot establish the other's past.
		counts[key]++
		parts = append(parts, "edge:"+key)
		description := from + " " + left + arrow + right + " " + to
		if label != "" {
			description += ": " + label
		}
		if m.name != "" {
			key = "id:" + m.name
			description = m.name + ": " + description
		}
		elements[m.index] = m.element("edge", key, description)
	}
	for _, e := range d.Edges {
		connection(e.member, e.From, e.To, string(e.Arrow), string(e.Left), string(e.Right), e.Label)
	}
	for _, m := range d.Messages {
		if m.Arrow == "" {
			continue
		}
		connection(m.member, m.From, m.To, m.connector(), "", "", m.Label)
	}
	for i, e := range elements {
		if e.Kind == "edge" && counts[e.Key] > 1 {
			elements[i].Reason = "ambiguous"
		}
	}
	slices.Sort(parts[2:])
	return digest(parts...), elements
}
