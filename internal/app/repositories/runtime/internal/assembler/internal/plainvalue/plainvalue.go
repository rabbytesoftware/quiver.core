package plainvalue

import "strings"

const allowed = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ" +
	"0123456789" +
	"._-+/@:="

func PlainValue(
	value string,
) bool {
	return !strings.HasPrefix(value, "-") && strings.Trim(value, allowed) == ""
}
