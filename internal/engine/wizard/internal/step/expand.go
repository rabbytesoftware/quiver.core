package step

import "strings"

// varOpen begins a Quiver reference. Nothing else in a step field does — a bare
// $NAME is the shell's, whatever it names.
const varOpen = "${"

func (r Request) Expand(
	raw string,
) string {
	var out strings.Builder
	out.Grow(len(raw))
	for rest := raw; rest != ""; {
		next, length := r.next(rest)
		out.WriteString(next)
		rest = rest[length:]
	}
	return out.String()
}

func (r Request) next(
	rest string,
) (expanded string, length int) {
	start := strings.Index(rest, varOpen)
	if start < 0 {
		return rest, len(rest)
	}
	if start > 0 {
		return rest[:start], start
	}
	name, _, isClosed := strings.Cut(rest[len(varOpen):], "}")
	if !isClosed {
		return rest, len(rest)
	}
	if inner := strings.LastIndex(name, varOpen); inner >= 0 {
		outer := len(varOpen) + inner
		return rest[:outer], outer
	}
	written := rest[:len(varOpen)+len(name)+1]
	if value, isKnown := r.Vars[name]; isKnown {
		return value, len(written)
	}
	return written, len(written)
}
