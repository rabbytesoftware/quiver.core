package usecases

import (
	"fmt"
	"strings"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func requireExtensionWords(
	parent domain.Namespace,
	text string,
) error {
	if !(domain.Extends{Arrow: parent}).NamesOneArrow() {
		return fmt.Errorf("extensions of %q: %w", parent, apperrors.ErrInvalidNamespace)
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Errorf("extensions of %s: %w", parent, apperrors.ErrSearchWordsRequired)
	}
	return nil
}
