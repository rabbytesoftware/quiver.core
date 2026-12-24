package retarget

import (
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
)

func TestTargets_Of(
	t *testing.T,
) {
	kept, newer := versionOf(nightly, "c9"), versionOf(nightly, "c10")
	tests := []struct {
		name    string
		kept    map[domain.Namespace]manifest.Fetched
		newest  manifest.Fetched
		failing string
		want    manifest.Fetched
		wantErr error
	}{
		{name: "the one that was kept, without asking", kept: map[domain.Namespace]manifest.Fetched{stable: kept}, newest: newer, want: kept},
		{name: "nothing kept, and it is still the same", newest: kept, want: kept},
		{name: "nothing kept, and it moved", newest: newer, wantErr: apperrors.ErrReleaseMoved},
		{name: "nothing kept, and the host is silent", newest: kept, failing: "fetch", wantErr: assert.AnError},
		{name: "it can't be kept", newest: kept, failing: "keep", wantErr: assert.AnError},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld()
			w.newest = tt.newest
			maps.Copy(w.kept, tt.kept)
			w.failing[tt.failing] = tt.wantErr

			got, err := (&targets{arrow: w, manifests: w}).of(t.Context(), switchJob())

			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestTargets_Again_Failures(
	t *testing.T,
) {
	for _, failing := range []string{"fetch", "fetch again", "keep"} {
		w := newWorld()
		w.kept[stable] = versionOf(nightly, "c9")
		if failing == "fetch" {
			delete(w.kept, stable)
		}
		w.failing[failing] = assert.AnError

		_, err := (&targets{arrow: w, manifests: w}).again(t.Context(), switchJob())

		assert.ErrorIs(t, err, assert.AnError, failing)
	}
}
