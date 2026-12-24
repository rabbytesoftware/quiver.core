package shelltext

import "strings"

const startsWord = " \t\n;&|("

type reader struct {
	text    string
	at      int
	frames  []frame
	waiting []hereDocument
}

func newReader(
	text string,
) *reader {
	return &reader{text: text, frames: []frame{{kind: command}}}
}

func (r *reader) isAtEnd() bool {
	return r.at >= len(r.text)
}

func (r *reader) rest() string {
	return r.text[r.at:]
}

func (r *reader) kind() kind {
	return r.frames[len(r.frames)-1].kind
}

func (r *reader) skip(
	length int,
) {
	r.at += length
}

func (r *reader) name() (string, bool) {
	return nameAtStart(r.rest())
}

func (r *reader) escapedName() (string, bool) {
	escaped, isEscaped := strings.CutPrefix(r.rest(), `\`)
	if !isEscaped || r.kind().readsNothing() {
		return "", false
	}
	return nameAtStart(escaped)
}

func nameAtStart(
	text string,
) (string, bool) {
	body, isOpen := strings.CutPrefix(text, nameOpen)
	name, _, isClosed := strings.Cut(body, nameClose)
	return name, isOpen && isClosed
}

func (r *reader) take() string {
	taken := r.taken()
	r.skip(len(taken))
	return taken
}

func (r *reader) taken() string {
	top := r.frames[len(r.frames)-1]
	rest := r.rest()
	if top.kind == document || top.kind == quotedDocument {
		return r.takenInDocument(rest, top)
	}
	if r.closesBacktick(rest) {
		return rest[:1]
	}
	if top.kind == comment && rest[0] == '\n' {
		r.pop()
		return r.takenInCommand(rest)
	}
	if top.until != "" && strings.HasPrefix(rest, top.until) {
		r.pop()
		return top.until
	}
	switch {
	case top.kind.readsNothing():
		return rest[:1]
	case top.kind == double:
		return r.takenInDouble(rest)
	default:
		return r.takenInCommand(rest)
	}
}

func (r *reader) closesBacktick(
	rest string,
) bool {
	if rest[0] != '`' {
		return false
	}
	for i := len(r.frames) - 1; i > 0; i-- {
		if r.frames[i].kind != backtick {
			continue
		}
		r.frames = r.frames[:i]
		return true
	}
	return false
}

func (r *reader) takenInDocument(
	rest string,
	top frame,
) string {
	line, _, _ := strings.Cut(rest, "\n")
	isLineStart := r.at > 0 && r.text[r.at-1] == '\n'
	if isLineStart && strings.TrimLeft(line, "\t") == top.until {
		r.pop()
		return line
	}
	if top.kind == quotedDocument {
		return rest[:1]
	}
	return r.takenInDouble(rest)
}

func (r *reader) takenInDouble(
	rest string,
) string {
	_, isEscapedName := r.escapedName()
	switch {
	case isEscapedName:
		return rest[:1]
	case rest[0] == '\\':
		return rest[:min(len(rest), len(`\\`))]
	case strings.HasPrefix(rest, "$("):
		return r.push(frame{kind: command, until: ")"}, "$(")
	case rest[0] == '`':
		return r.push(frame{kind: backtick}, "`")
	default:
		return rest[:1]
	}
}

func (r *reader) takenInCommand(
	rest string,
) string {
	switch {
	case rest[0] == '\'':
		return r.push(frame{kind: single, until: "'"}, "'")
	case rest[0] == '"':
		return r.push(frame{kind: double, until: `"`}, `"`)
	case rest[0] == '(':
		return r.push(frame{kind: command, until: ")"}, "(")
	case rest[0] == '#' && r.isAtWordStart():
		return r.push(frame{kind: comment}, "#")
	case strings.HasPrefix(rest, hereString):
		return hereString
	case strings.HasPrefix(rest, documentOpen):
		return r.waitFor(readHereDocument(rest))
	case rest[0] == '\n' && len(r.waiting) > 0:
		return r.openDocuments()
	default:
		return r.takenInDouble(rest)
	}
}

func (r *reader) isAtWordStart() bool {
	return r.at == 0 || strings.IndexByte(startsWord, r.text[r.at-1]) >= 0
}

func (r *reader) waitFor(
	next hereDocument,
	written string,
) string {
	r.waiting = append(r.waiting, next)
	return written
}

func (r *reader) openDocuments() string {
	for i := len(r.waiting) - 1; i >= 0; i-- {
		r.frames = append(r.frames, documentFrame(r.waiting[i]))
	}
	r.waiting = nil
	return "\n"
}

func documentFrame(
	next hereDocument,
) frame {
	if next.isQuoted {
		return frame{kind: quotedDocument, until: next.until}
	}
	return frame{kind: document, until: next.until}
}

func (r *reader) push(
	next frame,
	opening string,
) string {
	r.frames = append(r.frames, next)
	return opening
}

func (r *reader) pop() {
	r.frames = r.frames[:len(r.frames)-1]
}
