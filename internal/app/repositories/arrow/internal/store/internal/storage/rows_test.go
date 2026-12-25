package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestStorage_KeepsWhetherAnAppWasPlaced(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		placed *bool
	}{
		{name: "not known"},
		{name: "placed", placed: new(true)},
		{name: "not placed", placed: new(false)},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, s := newTestStoreWithDB(t)
			ns := domain.Namespace("github.com/user/chromium@v1.0.0")
			arrow := testArrow(ns)
			arrow.AppPlaced = tc.placed

			require.NoError(t, s.SaveVersion(context.Background(), ns, arrow))

			found, err := s.FindByKey(context.Background(), ns.BareNamespace().String())
			require.NoError(t, err)
			require.Len(t, found.Versions, 1)
			assert.Equal(t, tc.placed, found.Metadata.AppPlaced)
			assert.Equal(t, tc.placed, found.Versions[0].Metadata.AppPlaced)
		})
	}
}
