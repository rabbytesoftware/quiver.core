package output

import (
	"cmp"
	"strconv"
)

const (
	defaultMethod = "execute"
	defaultLines  = 200
	maxLines      = 5000
)

type Request struct {
	Method string
	Lines  int
}

func RequestFrom(
	method string,
	tail string,
) Request {
	return Request{
		Method: stored(cmp.Or(method, defaultMethod)),
		Lines:  linesFrom(tail),
	}
}

func linesFrom(
	tail string,
) int {
	lines, err := strconv.Atoi(tail)
	if err != nil || lines < 0 {
		return defaultLines
	}
	return min(lines, maxLines)
}
