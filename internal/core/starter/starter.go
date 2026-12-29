package starter

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
)

const variable = "QUIVER_STARTED_BY"

var ErrNotAnID = errors.New("starter: " + variable + " is not at most 64 letters, digits and hyphens")

var shape = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func Take() (string, error) {
	id, isSet := os.LookupEnv(variable)
	if !isSet {
		return "", nil
	}
	if err := os.Unsetenv(variable); err != nil {
		return "", fmt.Errorf("starter: %w", err)
	}
	if !shape.MatchString(id) {
		return "", ErrNotAnID
	}
	return id, nil
}

func Environ(
	id string,
) []string {
	environ := slices.DeleteFunc(os.Environ(), isStarter)
	if id == "" {
		return environ
	}
	return append(environ, variable+"="+id)
}

func isStarter(
	entry string,
) bool {
	name, _, _ := strings.Cut(entry, "=")
	return strings.EqualFold(name, variable)
}
