package plainvalue

import "regexp"

const (
	writtenByCore = `%[0-9A-F]{2}|~[0-9a-f]{32}$`
	placeholder   = "x"
)

func PlainFolder(
	name string,
) bool {
	escaped, err := regexp.Compile(writtenByCore)
	return err == nil && PlainValue(escaped.ReplaceAllString(name, placeholder))
}
