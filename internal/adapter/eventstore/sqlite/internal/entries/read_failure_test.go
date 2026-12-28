package entries

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type sqliteError int

func (e sqliteError) Error() string { return "sqlite" }

func (e sqliteError) Code() int { return int(e) }

func TestReadFailure(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want error
	}{
		{"corrupt", sqliteError(codeCorrupt), errDamaged},
		{"corrupt, with more detail", sqliteError(codeCorrupt | 1<<8), errDamaged},
		{"no database", sqliteError(codeNotDatabase), errDamaged},
		{"busy", sqliteError(5), ErrRead},
		{"not from sqlite", assert.AnError, ErrRead},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := ReadFailure(tc.err)

			require.ErrorIs(t, got, tc.err)
			require.ErrorIs(t, got, tc.want)
			assert.NotEqual(t, errors.Is(got, ErrRead), errors.Is(got, errDamaged))
		})
	}
}
