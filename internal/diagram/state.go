package diagram

import "strings"

func (g *graph) stateLine(line statement) bool {
	if word, rest := splitWord(line.Text); word == "state" {
		return g.namedState(rest, line.Span)
	}
	path, label, labeled := strings.Cut(line.Text, ":")
	path = strings.TrimRight(path, " \t")
	if labeled {
		label = strings.TrimLeft(label, " \t")
		if !plainText.MatchString(label) || strings.Contains(label, "::") || strings.HasSuffix(label, ":") {
			return false
		}
	}
	left, right, transition := strings.Cut(path, "-->")
	if !transition {
		if !validID(State, path) {
			return false
		}
		n := Node{ID: path}
		if labeled {
			n.Label, n.Shape = label, Rounded
		}
		return g.add(n, line.Span, line.Span)
	}
	if len(g.Edges) == maxEdges {
		return false
	}
	left, right = strings.TrimRight(left, " \t"), strings.TrimLeft(right, " \t")
	from, to := Node{ID: left}, Node{ID: right}
	// The same Mermaid token means entry as a source and exit as a target.
	// Use separate IDs outside the alphabet of an authored name.
	if left == "[*]" {
		from.ID, from.Shape = "[*]:start", Start
	} else if !validID(State, left) {
		return false
	}
	if right == "[*]" {
		to.ID, to.Shape = "[*]:end", End
	} else if !validID(State, right) {
		return false
	}
	start, end := line.Span.Start, line.Span.Start+len(path)
	if !g.add(from, Span{start, start + len(left)}, line.Span) || !g.add(to, Span{end - len(right), end}, line.Span) {
		return false
	}
	g.Edges = append(g.Edges, Edge{From: from.ID, To: to.ID, Label: label, Arrow: Directed, Span: line.Span, member: line.connection(line.Span)})
	return true
}

func (g *graph) namedState(rest string, span Span) bool {
	body, ok := strings.CutPrefix(rest, `"`)
	if !ok {
		return false
	}
	label, tail, ok := strings.Cut(body, `"`)
	if !ok || strings.Contains(label, "[[") || len(tail) == 0 || tail[0] != ' ' && tail[0] != '\t' {
		return false
	}
	word, id := splitWord(strings.TrimLeft(tail, " \t"))
	return word == "as" && validID(State, id) && g.add(Node{ID: id, Label: label, Shape: Rounded}, span, span)
}
