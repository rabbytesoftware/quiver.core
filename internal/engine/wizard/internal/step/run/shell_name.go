package run

import "strings"

const (
	letters = "_abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits  = "0123456789"
)

func isShellName(
	name string,
) bool {
	return name != "" && strings.Trim(name, letters+digits) == "" && strings.IndexAny(name, digits) != 0
}
