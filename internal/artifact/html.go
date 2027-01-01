package artifact

import "github.com/astrojerms/doct/internal/markup"

// IsHTML reports whether the artifact kind is a native HTML whole element.
func IsHTML(kind string) bool { return htmlLabel(kind) != "" }

func htmlLabel(kind string) string {
	switch kind {
	case "html-figure":
		return "Figure"
	case "html-table":
		return "Table"
	case "html-code":
		return "Code"
	}
	return ""
}

func buildHTML(source []byte) *Index {
	idx := newIndex(source)
	artifacts, complete := markup.HTMLArtifacts(source)
	idx.incomplete = !complete
	if len(artifacts) == 0 {
		return idx
	}
	idx.entries = make([]Entry, len(artifacts))
	idx.parents = make(map[Ref]int, len(artifacts))
	for i, a := range artifacts {
		ref := Ref{Kind: a.Kind, Key: "id:" + a.Name}
		e := Entry{Kind: ref.Kind, Key: ref.Key, Description: htmlLabel(a.Kind) + " " + a.Name, Start: a.Start, End: a.End}
		switch {
		case a.Ambiguous:
			e.Reason = "ambiguous artifact"
		case !complete:
			e.Reason = "artifact inventory limit exceeded"
		default:
			e.Target = Target{Kind: "artifact", Artifact: ref}
		}
		idx.parents[ref] = i
		idx.entries[i] = e
	}
	return idx
}

func quotedHTMLArtifact(ref Ref, quote string) bool {
	artifacts, complete := markup.HTMLArtifacts([]byte(quote))
	if !complete || len(artifacts) == 0 {
		return false
	}
	// A whole artifact must be the outermost indexed element and occupy the
	// entire quote, including its original named opening and closing tags.
	a := artifacts[0]
	return !a.Ambiguous && a.Start == 0 && a.End == len(quote) && a.Kind == ref.Kind && ref.Key == "id:"+a.Name
}
