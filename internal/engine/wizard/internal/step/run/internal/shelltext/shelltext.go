package shelltext

func Fill(
	written string,
	vars map[string]string,
	kept []string,
) Text {
	w := &writer{reader: newReader(written), vars: vars, kept: kept, env: map[string]string{}}
	for !w.reader.isAtEnd() {
		w.next()
	}
	return Text{Command: w.out.String(), Env: w.env}
}
