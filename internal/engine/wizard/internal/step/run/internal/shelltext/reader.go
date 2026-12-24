package shelltext

import "strings"

const (
	beforeWord     = " \t\n;&|()<>"
	continuedLine  = "\\\n"
	arithmeticOpen = "(("
	arithmeticEnd  = "))"
)

type reader struct {
	text    string
	at      int
	frames  []frame
	waiting []hereDocument

	last     string
	isAtWord bool
}

func newReader(
	text string,
) *reader {
	return &reader{text: text, frames: []frame{{kind: command}}, isAtWord: true}
}

func (r *reader) isAtEnd() bool {
	return r.at >= len(r.text)
}

func (r *reader) rest() string {
	return r.text[r.at:]
}

func (r *reader) kind() kind {
	return r.top().kind
}

func (r *reader) skip(
	length int,
) {
	r.at += length
	r.last, r.isAtWord = "", false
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
	left, wasAtWord := r.top(), r.isAtWord
	taken := r.taken()
	r.skip(len(taken))
	r.last = taken
	r.isAtWord = r.startsWord(left, wasAtWord)
	return taken
}

func (r *reader) startsWord(
	left frame,
	wasAtWord bool,
) bool {
	switch r.last {
	case continuedLine:
		return wasAtWord
	case "`":
		return r.kind() == backtick
	case left.until:
		return left.isCommand
	default:
		return r.last[0] != '\\' && strings.IndexByte(beforeWord, r.last[len(r.last)-1]) >= 0
	}
}

func (r *reader) top() frame {
	return r.frames[len(r.frames)-1]
}

func (r *reader) taken() string {
	top := r.top()
	rest := r.rest()
	if top.kind == document || top.kind == quotedDocument {
		return r.takenInDocument(rest, top)
	}
	if opened := r.openBacktick(); rest[0] == '`' && opened > 0 {
		r.frames = r.frames[:opened]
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
	case top.kind == arithmetic:
		return r.takenInArithmetic(rest)
	default:
		return r.takenInCommand(rest)
	}
}

func (r *reader) openBacktick() int {
	for i := len(r.frames) - 1; i > 0; i-- {
		if r.frames[i].kind == backtick {
			return i
		}
	}
	return 0
}

func (r *reader) takenInDocument(
	rest string,
	top frame,
) string {
	line, _, _ := strings.Cut(rest, "\n")
	word := line
	if top.isIndented {
		word = strings.TrimLeft(line, "\t")
	}
	if r.last == "\n" && word == top.until {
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
	case strings.HasPrefix(rest, "$") && isArithmetic(rest[1:]):
		return r.push(frame{kind: arithmetic, until: arithmeticEnd}, "$"+arithmeticOpen)
	case strings.HasPrefix(rest, "$("):
		return r.push(frame{kind: command, until: ")"}, "$(")
	case rest[0] == '`':
		return r.push(frame{kind: backtick}, "`")
	default:
		return rest[:1]
	}
}

func (r *reader) takenInArithmetic(
	rest string,
) string {
	if rest[0] == '(' {
		return r.push(frame{kind: arithmetic, until: ")"}, "(")
	}
	return r.takenInDouble(rest)
}

func isArithmetic(
	text string,
) bool {
	if !strings.HasPrefix(text, arithmeticOpen) {
		return false
	}
	depth := 0
	for i, letter := range text {
		depth += depthOf(letter)
		if depth == 1 && letter == ')' {
			return strings.HasPrefix(text[i:], arithmeticEnd)
		}
	}
	return false
}

func depthOf(
	letter rune,
) int {
	switch letter {
	case '(':
		return 1
	case ')':
		return -1
	default:
		return 0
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
	case isArithmetic(rest):
		return r.push(frame{kind: arithmetic, until: arithmeticEnd, isCommand: true}, arithmeticOpen)
	case rest[0] == '(':
		return r.push(frame{kind: command, until: ")", isCommand: true}, "(")
	case rest[0] == '#' && r.isAtWord:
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
	opened := frame{kind: document, until: next.until, isIndented: next.isIndented}
	if next.isQuoted {
		opened.kind = quotedDocument
	}
	return opened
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
