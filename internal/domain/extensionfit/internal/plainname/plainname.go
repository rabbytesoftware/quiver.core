package plainname

import (
	"regexp"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

const lettersOfAName = `\A[A-Za-z_][A-Za-z0-9_]*\z`

func PlainName(
	name string,
) bool {
	hasPlainLetters, err := regexp.MatchString(lettersOfAName, name)
	return err == nil && hasPlainLetters && !domain.IsReservedVariable(name)
}
