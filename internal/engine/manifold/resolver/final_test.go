package resolver

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsFinal(
	t *testing.T,
) {
	testCases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "the repository is too large", err: fmt.Errorf("clone: %w", ErrRepositoryTooLarge), want: true},
		{name: "the manifest is too large", err: ErrManifestTooLarge, want: true},
		{name: "the host asks to wait", err: fmt.Errorf("raw: %w", &HostBusyError{}), want: true},
		{name: "nothing there", err: ErrNotFound},
		{name: "another failure", err: errors.New("reset")},
		{name: "no failure"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, IsFinal(tc.err))
		})
	}
}
