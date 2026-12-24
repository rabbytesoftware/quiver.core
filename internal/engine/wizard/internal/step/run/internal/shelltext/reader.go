package shelltext

import (
	"slices"
	"strings"
)

const (
	beforeWord    = " \t\n;&|()<>"
	continuedLine = "\\\n"
	escapedQuote  = `\"`
	processNumber = "$$"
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

func (r *reader) top() frame {
	return r.frames[len(r.frames)-1]
}

func (r *reader) name() (string, bool) {
	return nameAtStart(r.rest())
}

func (r *reader) nameBehind(
	mark string,
) (string, bool) {
	behind, isMarked := strings.CutPrefix(r.rest(), mark)
	if !isMarked || r.top().kind.readsNothing() {
		return "", false
	}
	return nameAtStart(behind)
}

func (r *reader) skip(
	length int,
) {
	r.at += length
	r.last, r.isAtWord = "", false
}

func (r *reader) follow(
	next move,
) {
	r.isAtWord = r.startsWord(next)
	r.at += len(next.text)
	r.last, r.frames, r.waiting = next.text, next.frames, next.waiting
}

func (r *reader) startsWord(
	next move,
) bool {
	switch next.text {
	case continuedLine:
		return r.isAtWord
	case "`":
		return len(next.frames) > len(r.frames)
	case r.top().until:
		return r.top().isCommand
	default:
		return next.text[0] != '\\' && strings.IndexByte(beforeWord, next.text[len(next.text)-1]) >= 0
	}
}

func (r *reader) next() move {
	top, rest := r.top(), r.rest()
	if top.kind == document || top.kind == quotedDocument {
		return r.inDocument(rest)
	}
	if opened := r.openBacktick(); rest[0] == '`' && opened > 0 {
		return r.closing(opened, "`")
	}
	if top.kind == comment && rest[0] == '\n' {
		return r.afterComment()
	}
	if top.until != "" && strings.HasPrefix(rest, top.until) {
		return r.closing(len(r.frames)-1, top.until)
	}
	switch {
	case top.kind.readsNothing():
		return r.staying(rest[:1])
	case top.kind == double:
		return r.inDouble(rest)
	case top.kind == arithmetic:
		return r.inArithmetic(rest)
	default:
		return r.inCommand(rest)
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

func (r *reader) readsEscapedQuotes() bool {
	opened := r.openBacktick()
	return opened > 0 && r.frames[opened-1].kind == double
}

func (r *reader) inDocument(
	rest string,
) move {
	top := r.top()
	line, _, _ := strings.Cut(rest, "\n")
	word := line
	if top.isIndented {
		word = strings.TrimLeft(line, "\t")
	}
	if r.last == "\n" && word == top.until {
		return r.closing(len(r.frames)-1, line)
	}
	if top.kind == quotedDocument {
		return r.staying(rest[:1])
	}
	return r.inDouble(rest)
}

func (r *reader) inDouble(
	rest string,
) move {
	_, isBehindEscape := r.nameBehind(escape)
	switch {
	case isBehindEscape:
		return r.staying(escape)
	case rest[0] == '\\':
		return r.staying(rest[:min(len(rest), len(`\\`))])
	case strings.HasPrefix(rest, processNumber):
		return r.staying(processNumber)
	case rest[0] == '$' && isArithmetic(rest[1:]):
		return r.opening(frame{kind: arithmetic, until: arithmeticEnd}, "$"+arithmeticOpen)
	case strings.HasPrefix(rest, "$("):
		return r.opening(frame{kind: command, until: ")"}, "$(")
	case rest[0] == '`':
		return r.opening(frame{kind: backtick}, "`")
	default:
		return r.staying(rest[:1])
	}
}

func (r *reader) inArithmetic(
	rest string,
) move {
	if rest[0] == '(' {
		return r.opening(frame{kind: arithmetic, until: ")"}, "(")
	}
	return r.inDouble(rest)
}

func (r *reader) inCommand(
	rest string,
) move {
	switch {
	case strings.HasPrefix(rest, escapedQuote) && r.readsEscapedQuotes():
		return r.opening(frame{kind: double, until: escapedQuote}, escapedQuote)
	case rest[0] == '\'':
		return r.opening(frame{kind: single, until: "'"}, "'")
	case rest[0] == '"':
		return r.opening(frame{kind: double, until: `"`}, `"`)
	case isArithmetic(rest):
		return r.opening(frame{kind: arithmetic, until: arithmeticEnd, isCommand: true}, arithmeticOpen)
	case rest[0] == '(':
		return r.opening(frame{kind: command, until: ")", isCommand: true}, "(")
	case rest[0] == '#' && r.isAtWord:
		return r.opening(frame{kind: comment}, "#")
	default:
		return r.inRedirection(rest)
	}
}

func (r *reader) inRedirection(
	rest string,
) move {
	switch {
	case strings.HasPrefix(rest, hereString):
		return r.staying(hereString)
	case strings.HasPrefix(rest, documentOpen):
		next, written := readHereDocument(rest)
		return move{text: written, frames: r.frames, waiting: append(slices.Clone(r.waiting), next)}
	case rest[0] == '\n':
		return r.endingLine(r.frames)
	default:
		return r.inDouble(rest)
	}
}

func (r *reader) afterComment() move {
	return r.endingLine(r.frames[:len(r.frames)-1])
}

func (r *reader) endingLine(
	frames []frame,
) move {
	opened := slices.Clone(frames)
	for _, next := range slices.Backward(r.waiting) {
		opened = append(opened, documentFrame(next))
	}
	return move{text: "\n", frames: opened}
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

func (r *reader) staying(
	text string,
) move {
	return move{text: text, frames: r.frames, waiting: r.waiting}
}

func (r *reader) opening(
	next frame,
	text string,
) move {
	return move{text: text, frames: append(slices.Clone(r.frames), next), waiting: r.waiting}
}

func (r *reader) closing(
	left int,
	text string,
) move {
	return move{text: text, frames: r.frames[:left], waiting: r.waiting}
}
