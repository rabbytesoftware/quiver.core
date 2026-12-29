package starter_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/starter"
)

const variable = "QUIVER_STARTED_BY"

func TestTake_AnswersTheIDAndForgetsTheVariable(
	t *testing.T,
) {
	tests := map[string]struct {
		set  string
		want string
		err  error
	}{
		"an id":                {"0f8b-Quiver-1", "0f8b-Quiver-1", nil},
		"as long as it may be": {strings.Repeat("a", 64), strings.Repeat("a", 64), nil},
		"too long":             {strings.Repeat("a", 65), "", starter.ErrNotAnID},
		"another letter":       {"a b", "", starter.ErrNotAnID},
		"more than a line":     {"a\n", "", starter.ErrNotAnID},
		"empty":                {"", "", starter.ErrNotAnID},
	}

	for name, tc := range tests {
		t.Run(name, func(
			t *testing.T,
		) {
			t.Setenv(variable, tc.set)

			got, err := starter.Take()

			require.ErrorIs(t, err, tc.err)
			assert.Equal(t, tc.want, got)
			_, isSet := os.LookupEnv(variable)
			assert.False(t, isSet)
		})
	}
}

func TestTake_NobodySaidIt_IsNobody(
	t *testing.T,
) {
	t.Setenv(variable, "")
	require.NoError(t, os.Unsetenv(variable))

	got, err := starter.Take()

	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestEnviron_NamesTheStarterAlone(
	t *testing.T,
) {
	t.Setenv(variable, "another")
	t.Setenv("QUIVER_STARTER_TEST", "stays")

	for id, want := range map[string][]string{"mine": {variable + "=mine"}, "": nil} {
		environ := starter.Environ(id)

		assert.Contains(t, environ, "QUIVER_STARTER_TEST=stays")
		named := slices.DeleteFunc(environ, func(
			entry string,
		) bool {
			return !strings.HasPrefix(entry, variable+"=")
		})
		assert.ElementsMatch(t, want, named)
	}
}
