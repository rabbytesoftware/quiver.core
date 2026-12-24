package cut

import (
	"bytes"
	"unicode/utf8"
)

const escape = 0x1b

func Cut(
	text []byte,
	at int,
) int {
	if at == 0 {
		return 0
	}
	for _, end := range []byte{'\n', '\r'} {
		next := at + bytes.IndexByte(text[at-1:], end)
		if next >= at && next < len(text) {
			return next
		}
	}
	return wholeRune(text, afterEscape(text, at))
}

func afterEscape(
	text []byte,
	at int,
) int {
	start := bytes.LastIndexByte(text[:at], escape)
	if start < 0 || start+1 >= len(text) || text[start+1] != '[' {
		return at
	}
	end := start + 2
	for end < len(text) && text[end] >= 0x20 && text[end] < 0x40 {
		end++
	}
	return max(at, min(end+1, len(text)))
}

func wholeRune(
	text []byte,
	at int,
) int {
	start := at
	for start < len(text) && start < at+utf8.UTFMax && !utf8.RuneStart(text[start]) {
		start++
	}
	return start
}
