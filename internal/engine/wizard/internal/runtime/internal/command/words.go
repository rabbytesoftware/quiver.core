package command

const (
	separators = " \t\r\n;&|()<>`"
	unquoted   = 0
)

func Words(
	line string,
) []string {
	var found []string
	for _, word := range split(line) {
		found = append(found, expanded(word))
		if isLine(word) {
			found = append(found, Words(word)...)
		}
	}
	return found
}

func split(
	line string,
) []string {
	s := &splitter{}
	for _, r := range line {
		s.take(r)
	}
	s.end()
	return s.words
}
