package extension_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/usecases/internal/extension"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestRequireWords(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		parent domain.Namespace
		text   string
		want   error
	}{
		{name: "words", parent: "github.com/char2cs/crowbar", text: "jira"},
		{name: "no words", parent: "github.com/char2cs/crowbar", want: apperrors.ErrSearchWordsRequired},
		{name: "spaces alone", parent: "github.com/char2cs/crowbar", text: " \t", want: apperrors.ErrSearchWordsRequired},
		{name: "a version of the parent", parent: "github.com/char2cs/crowbar@stable", text: "jira", want: apperrors.ErrInvalidNamespace},
		{name: "no namespace", parent: "crowbar", text: "jira", want: apperrors.ErrInvalidNamespace},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			require.ErrorIs(t, extension.RequireWords(tc.parent, tc.text), tc.want)
		})
	}
}
