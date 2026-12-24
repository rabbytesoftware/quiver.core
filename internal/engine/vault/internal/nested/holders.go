package nested

import (
	"slices"
	"strings"
)

func Holders(
	folder string,
) []string {
	names := strings.Split(folder, "/")
	holders := make([]string, 0, len(names))
	for i := range names {
		holders = append(holders, strings.Join(names[:i], "/"))
	}
	return slices.DeleteFunc(holders, func(holder string) bool { return !strings.Contains(holder, "@") })
}
