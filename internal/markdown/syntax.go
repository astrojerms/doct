package markdown

import (
	"bytes"
	"regexp"
	"strings"
)

func syntaxLanguage(name string) string {
	if len(name) > len("javascript") {
		return ""
	}
	switch strings.ToLower(name) {
	case "go", "golang":
		return "go"
	case "python", "python3", "py":
		return "py"
	case "javascript", "js", "jsx":
		return "js"
	case "typescript", "ts", "tsx":
		return "ts"
	case "json":
		return "json"
	case "shell", "sh", "bash", "zsh":
		return "sh"
	case "sql":
		return "sql"
	case "yaml", "yml":
		return "yaml"
	}
	return ""
}

func keywords(list string) map[string]bool {
	set := make(map[string]bool)
	for word := range strings.FieldsSeq(list) {
		set[word] = true
	}
	return set
}

var syntaxWords = map[string]map[string]bool{
	"go": keywords(`break case chan const continue default defer else fallthrough for func go goto
		if import interface map package range return select struct switch type var true false nil`),
	"py": keywords(`False None True and as assert async await break case class continue def del elif
		else except finally for from global if import in is lambda match nonlocal not or pass raise
		return try while with yield`),
	"js": keywords(`as async await break case catch class const continue debugger default delete do
		else export extends false finally for from function if import in instanceof let new null of
		return static super switch this throw true try typeof undefined var void while with yield`),
	"ts": keywords(`abstract any bigint boolean declare enum implements infer interface keyof module
		namespace never number private protected public readonly satisfies string type unknown`),
	"json": keywords(`true false null`),
	"sh": keywords(`break case cd continue do done echo elif else esac eval exec exit export false fi
		for function if in local printf read return set shift source then trap true unset until while`),
	"sql": keywords(`add all alter and as asc avg begin between by case check column commit constraint
		count create database default delete desc distinct drop else end exists false foreign from full
		group having in index inner insert into is join key left like limit max min not null offset on
		or order outer primary references returning right rollback select set sum table then true union
		unique update values view when where with`),
	"yaml": keywords(`true false null`),
}

var syntaxNumber = regexp.MustCompile(`^(?:0[xX][0-9a-fA-F_]+|0[bB][01_]+|[0-9][0-9_]*(?:\.[0-9_]*)?(?:[eE][+-]?[0-9_]+)?)`)

// Color lexical landmarks, not a parse tree. Only an open comment or literal
// can carry state to the next line; nothing is shared between fences.
type syntaxLexer struct {
	language string
	closing  string
	command  int // Start of a shell command, including non-builtins.
}

func (l *syntaxLexer) next(line []byte, start int) (int, string) {
	if l.closing != "" {
		return l.finish(line, start)
	}
	b := line[start:]
	lang := l.language
	switch b[0] {
	case '#':
		separated := start == 0 || line[start-1] == ' ' || line[start-1] == '\t'
		if lang == "py" || separated && (lang == "sh" || lang == "yaml") {
			return len(line), "tok-comment"
		}
	case '-':
		if lang == "sql" && bytes.HasPrefix(b, []byte("--")) {
			return len(line), "tok-comment"
		}
	case '/':
		if lang == "go" || lang == "js" || lang == "ts" || lang == "sql" {
			if lang != "sql" && bytes.HasPrefix(b, []byte("//")) {
				return len(line), "tok-comment"
			}
			if bytes.HasPrefix(b, []byte("/*")) {
				l.closing = "*/"
				return l.finish(line, start+2)
			}
		}
	case '\'', '"', '`':
		if b[0] == '`' && (lang == "py" || lang == "yaml") || lang == "json" && b[0] != '"' {
			break
		}
		width := 1
		if lang == "py" && len(b) >= 3 && b[1] == b[0] && b[2] == b[0] {
			width = 3
		}
		l.closing = string(b[:width])
		return l.finish(line, start+width)
	}
	if '0' <= b[0] && b[0] <= '9' {
		return start + len(syntaxNumber.Find(b)), "tok-number"
	}
	end := start
	for end < len(line) && syntaxWordByte(lang, line[end], end == start) {
		end++
	}
	if end == start {
		return start + 1, ""
	}
	if lang == "yaml" && end < len(line) && line[end] == ':' {
		if end+1 == len(line) || line[end+1] == ' ' || line[end+1] == '\t' {
			return end, "tok-keyword"
		}
	}
	if lang == "sh" && start == l.command && (end == len(line) || line[end] != '=') {
		return end, "tok-keyword"
	}
	if end-start <= 16 {
		word := string(line[start:end])
		if lang == "sql" || lang == "yaml" {
			word = strings.ToLower(word)
		}
		if syntaxWords[lang][word] || lang == "ts" && syntaxWords["js"][word] {
			return end, "tok-keyword"
		}
	}
	return end, ""
}

func syntaxWordByte(lang string, c byte, first bool) bool {
	switch c {
	case '$':
		return lang == "js" || lang == "ts"
	case '-', '.':
		return !first && (lang == "yaml" || lang == "sh")
	}
	return c >= 128 || c == '_' || 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9'
}

func (l *syntaxLexer) finish(line []byte, i int) (int, string) {
	class := "tok-string"
	if l.closing == "*/" {
		class = "tok-comment"
	}
	escapes := class != "tok-comment" && !(l.closing == "`" && l.language == "go") &&
		!(l.closing == "'" && (l.language == "sh" || l.language == "yaml"))
	for ; i < len(line); i++ {
		if escapes && line[i] == '\\' {
			i++
		} else if bytes.HasPrefix(line[i:], []byte(l.closing)) {
			i += len(l.closing)
			l.closing = ""
			return i, class
		}
	}
	if len(l.closing) == 1 && l.closing != "`" && l.language != "sh" && l.language != "sql" && l.language != "yaml" {
		l.closing = ""
	}
	return len(line), class
}
