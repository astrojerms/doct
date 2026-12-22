package technical

import (
	"encoding/json"
	"mime"
	"strconv"
	"strings"
	"unicode"

	"github.com/astrojerms/doct/internal/diagram"
)

// A canonical JSON tuple makes identities readable and keeps arbitrary path,
// media and example-name punctuation from changing the field boundaries.
// Operations end after path. A request has an empty status; a singular
// example has no name field, distinct from a named example called "example".
type openAPIID struct {
	method, path, role, status, media, name string
	named                                   bool
}

func (id openAPIID) key() string {
	fields := [...]string{id.method, id.path, id.role, id.status, id.media, id.name}
	n := 2
	if id.role != "" {
		n = 5
		if id.named {
			n++
		}
	}
	key, _ := json.Marshal(fields[:n]) // A tuple of strings always encodes.
	return string(key)
}

func (id openAPIID) description() string {
	text := id.method + " " + id.path
	if id.role == "" {
		return text
	}
	if id.role == "request" {
		text += " — request example"
	} else {
		text += " — response " + id.status + " example"
	}
	text += " (" + id.media + ")"
	if id.named {
		text += ": " + id.name
	}
	return text
}

func openAPIMethod(method string) bool {
	switch method {
	case "GET", "PUT", "POST", "DELETE", "OPTIONS", "HEAD", "PATCH", "TRACE":
		return true
	}
	return false
}

func openAPILabel(label string) bool {
	return strings.TrimSpace(label) != "" && strings.IndexFunc(label, unicode.IsControl) < 0
}

func openAPIPath(path string) bool {
	return strings.HasPrefix(path, "/") && openAPILabel(path)
}

func openAPIMedia(media string) bool {
	if !openAPILabel(media) {
		return false
	}
	parsed, _, err := mime.ParseMediaType(media)
	return err == nil && strings.Contains(parsed, "/")
}

func openAPIStatus(status string) bool {
	return status == "default" || (len(status) == 3 && status[0] >= '1' && status[0] <= '5' &&
		(status[1:] == "XX" || (status[1] >= '0' && status[1] <= '9' && status[2] >= '0' && status[2] <= '9')))
}

func openAPIVersion(version string) bool {
	if !(strings.HasPrefix(version, "3.0.") || strings.HasPrefix(version, "3.1.")) {
		return false
	}
	patch := version[4:]
	if patch == "" || (len(patch) > 1 && patch[0] == '0') {
		return false
	}
	for _, c := range patch {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func parseOpenAPI(source string) (Preview, error) {
	root, err := readOpenAPIJSON(source, false)
	if err != nil {
		return Preview{}, err
	}
	version, hasVersion := root.find("openapi")
	paths, hasPaths := root.find("paths")
	if root.tag != '{' || !hasVersion || version.tag != '"' || !openAPIVersion(version.text) || !hasPaths || paths.tag != '{' {
		return Preview{}, ErrUnsupported
	}
	out := openAPIPreview{source: source}
	out.markup.WriteString(`<section class="technical-openapi" aria-label="OpenAPI operations">`)
	for _, path := range paths.members {
		if strings.HasPrefix(path.name, "x-") {
			continue
		}
		if !openAPIPath(path.name) || path.value.tag != '{' {
			return Preview{}, ErrUnsupported
		}
		for _, method := range path.value.members {
			switch method.name {
			case "summary", "description", "servers", "parameters":
				continue // Passive path metadata.
			}
			if strings.HasPrefix(method.name, "x-") {
				continue
			}
			id := openAPIID{method: strings.ToUpper(method.name), path: path.name}
			if !openAPIMethod(id.method) || method.name != strings.ToLower(id.method) || method.value.tag != '{' {
				return Preview{}, ErrUnsupported
			}
			if err := out.add(Operation, id, method, openAPIJSON{}); err != nil {
				return Preview{}, err
			}
			if err := walkOpenAPIOperation(id, method.value, out.example); err != nil {
				return Preview{}, err
			}
		}
	}
	if len(out.elements) == 0 {
		out.markup.WriteString(`<p>No operations defined.</p>`)
	}
	out.markup.WriteString(`</section>`)
	if out.markup.Len() > MaxOutput {
		return Preview{}, ErrLimit
	}
	return Preview{Markup: out.markup.String(), Elements: out.elements}, nil
}

// The walker validates the whole supported scope even when called without an
// emitter, as for method evidence recovered without its surrounding document.
type openAPIExampleFunc func(openAPIID, openAPIJSONMember, openAPIJSON) error

func walkOpenAPIOperation(id openAPIID, operation openAPIJSON, emit openAPIExampleFunc) error {
	if operation.tag != '{' {
		return ErrUnsupported
	}
	for _, m := range operation.members {
		switch m.name {
		case "requestBody":
			content, ok := m.value.find("content")
			if m.value.tag != '{' || !ok {
				return ErrUnsupported
			}
			request := id
			request.role = "request"
			if err := walkOpenAPIContent(request, content, emit); err != nil {
				return err
			}
		case "responses":
			if m.value.tag != '{' {
				return ErrUnsupported
			}
			for _, response := range m.value.members {
				if strings.HasPrefix(response.name, "x-") {
					continue
				}
				if !openAPIStatus(response.name) || response.value.tag != '{' {
					return ErrUnsupported
				}
				if content, ok := response.value.find("content"); ok {
					result := id
					result.role, result.status = "response", response.name
					if err := walkOpenAPIContent(result, content, emit); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func walkOpenAPIContent(id openAPIID, content openAPIJSON, emit openAPIExampleFunc) error {
	if content.tag != '{' {
		return ErrUnsupported
	}
	for _, media := range content.members {
		if !openAPIMedia(media.name) || media.value.tag != '{' {
			return ErrUnsupported
		}
		id.media = media.name
		hasExample := false
		for _, m := range media.value.members {
			switch m.name {
			case "example", "examples":
				if hasExample {
					return ErrUnsupported
				}
				hasExample = true
			default:
				continue
			}
			if m.name == "example" {
				if emit != nil {
					if err := emit(id, m, m.value); err != nil {
						return err
					}
				}
				continue
			}
			if m.value.tag != '{' {
				return ErrUnsupported
			}
			for _, named := range m.value.members {
				value, ok := namedOpenAPIExample(named)
				if !ok {
					return ErrUnsupported
				}
				if emit != nil {
					identity := id
					identity.name, identity.named = named.name, true
					if err := emit(identity, named, value); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func namedOpenAPIExample(member openAPIJSONMember) (openAPIJSON, bool) {
	if !openAPILabel(member.name) || member.value.tag != '{' {
		return openAPIJSON{}, false
	}
	return member.value.find("value")
}

type openAPIPreview struct {
	source   string
	markup   strings.Builder
	elements []diagram.Element
}

var openAPIEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&#34;", "'", "&#39;")

func (p *openAPIPreview) example(id openAPIID, member openAPIJSONMember, value openAPIJSON) error {
	kind := Request
	if id.role == "response" {
		kind = Response
	}
	return p.add(kind, id, member, value)
}

func (p *openAPIPreview) add(kind string, id openAPIID, member openAPIJSONMember, value openAPIJSON) error {
	key := id.key()
	if len(p.elements) == MaxElements || len(key) > maxKey {
		return ErrLimit
	}
	description := id.description()
	ordinal := strconv.Itoa(len(p.elements))
	p.elements = append(p.elements, diagram.Element{
		Kind: kind, Key: key, Description: description, Start: member.start, End: member.value.end,
	})
	if kind == Operation {
		p.markup.WriteString(`<p data-element="` + ordinal + `"><strong>`)
		openAPIEscape.WriteString(&p.markup, description)
		p.markup.WriteString(`</strong></p>`)
	} else {
		p.markup.WriteString(`<div data-element="` + ordinal + `"><p>`)
		openAPIEscape.WriteString(&p.markup, description)
		p.markup.WriteString(`</p><pre><code>`)
		openAPIEscape.WriteString(&p.markup, p.source[value.start:value.end])
		p.markup.WriteString(`</code></pre></div>`)
	}
	if p.markup.Len() > MaxOutput {
		return ErrLimit
	}
	return nil
}

func openAPIMember(kind, key, quote string) bool {
	var parts []string
	if json.Unmarshal([]byte(key), &parts) != nil || len(parts) < 2 || !openAPIMethod(parts[0]) || !openAPIPath(parts[1]) {
		return false
	}
	id := openAPIID{method: parts[0], path: parts[1]}
	switch kind {
	case Operation:
		if len(parts) != 2 {
			return false
		}
	case Request, Response:
		if len(parts) != 5 && len(parts) != 6 {
			return false
		}
		id.role, id.status, id.media = parts[2], parts[3], parts[4]
		if !openAPIMedia(id.media) || (kind == Request && (id.role != "request" || id.status != "")) ||
			(kind == Response && (id.role != "response" || !openAPIStatus(id.status))) {
			return false
		}
		if len(parts) == 6 {
			id.name, id.named = parts[5], true
			if !openAPILabel(id.name) {
				return false
			}
		}
	default:
		return false
	}
	if key != id.key() {
		return false
	}

	// A member is not itself a JSON value. The braces let the same scanner
	// check its exact extent, scope, duplicates and forbidden constructs.
	// Ancestors absent from the quote are checked against the full snapshot.
	root, err := readOpenAPIJSON(quote, true)
	if err != nil || len(root.members) != 1 {
		return false
	}
	m := root.members[0]
	if m.start != 1 || m.value.end != len(quote)+1 {
		return false
	}
	switch {
	case kind == Operation:
		return m.name == strings.ToLower(id.method) && walkOpenAPIOperation(id, m.value, nil) == nil
	case id.named:
		_, ok := namedOpenAPIExample(m)
		return ok && m.name == id.name
	default:
		return m.name == "example"
	}
}
