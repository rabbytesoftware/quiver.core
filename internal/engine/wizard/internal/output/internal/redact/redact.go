package redact

import (
	"bytes"
	"slices"
	"strings"
)

const (
	replacement = "[redacted]"
	minLength   = 4
)

func Pieces(
	secrets []string,
) []string {
	var pieces []string
	for _, line := range strings.Split(strings.Join(secrets, "\n"), "\n") {
		line = strings.TrimSpace(line)
		if len(line) >= minLength {
			pieces = append(pieces, line)
		}
	}
	slices.SortFunc(pieces, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(pieces)
}

func Margin(
	pieces []string,
) int64 {
	if len(pieces) == 0 {
		return 0
	}
	return int64(len(pieces[0]))
}

func Past(
	text []byte,
	at int,
	pieces []string,
) int {
	end := 0
	for end < min(at, len(text)) {
		end += max(1, lengthOfPieceAt(text[end:], pieces))
	}
	return end
}

func Between(
	text []byte,
	from int,
	to int,
	pieces []string,
) string {
	var shown bytes.Buffer
	for at := 0; at < to; {
		length := lengthOfPieceAt(text[at:], pieces)
		if length > 0 && at >= from {
			shown.WriteString(replacement)
		}
		if length == 0 && at >= from {
			shown.WriteByte(text[at])
		}
		at += max(1, length)
	}
	return shown.String()
}

func lengthOfPieceAt(
	text []byte,
	pieces []string,
) int {
	for _, piece := range pieces {
		if bytes.HasPrefix(text, []byte(piece)) {
			return len(piece)
		}
	}
	return 0
}
