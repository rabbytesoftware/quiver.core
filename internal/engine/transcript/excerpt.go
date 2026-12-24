package transcript

import "strings"

type Excerpt struct {
	Run       string
	Text      string
	Truncated bool
}

func (e Excerpt) Last(
	lines int,
) Excerpt {
	if lines <= 0 {
		return Excerpt{Run: e.Run, Truncated: e.Truncated || e.Text != ""}
	}

	start := len(strings.TrimSuffix(e.Text, "\n"))
	for found := 0; found < lines && start >= 0; found++ {
		start = strings.LastIndexByte(e.Text[:start], '\n')
	}
	if start < 0 {
		return e
	}
	return Excerpt{Run: e.Run, Text: e.Text[start+1:], Truncated: true}
}
