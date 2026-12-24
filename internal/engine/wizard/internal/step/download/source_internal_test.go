package download

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
)

func TestSourceOf(
	t *testing.T,
) {
	req := wizstep.Request{OSArch: domain.CurrentOS(), Vars: map[string]string{"REF": "v1", "EMPTY": ""}}
	testCases := []struct {
		name     string
		url      string
		checksum string
		want     source
		known    bool
	}{
		{"plain", "https://x/tool", "", source{url: "https://x/tool"}, true},
		{
			"with values", "https://x/${REF}", "sha256sums:https://x/${REF}/sums",
			source{url: "https://x/v1", checksum: "sha256sums:https://x/v1/sums", declaredChecksum: "sha256sums:https://x/${REF}/sums"},
			true,
		},
		{"an address with an unknown value", "https://x/${NOPE}", "", source{url: "https://x/${NOPE}"}, false},
		{
			"a checksum with an unknown value", "https://x/tool", "${NOPE}",
			source{url: "https://x/tool", checksum: "${NOPE}", declaredChecksum: "${NOPE}"},
			false,
		},
		{"a checksum that came out empty", "https://x/tool", "${EMPTY}", source{url: "https://x/tool", declaredChecksum: "${EMPTY}"}, false},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := sourceOf(req, domainstep.NewFetchStep("fetch", tc.url, "tool", tc.checksum, "", true))

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.known, got.known())
		})
	}
}

func TestSource_HeldIn_BelongsToTheOwnerOfTheFolder(
	t *testing.T,
) {
	folder := t.TempDir()
	from := source{url: "https://x/tool", checksum: "sum"}
	assert.Equal(t, heldFile{folder: folder, url: "https://x/tool", checksum: "sum"}, from.heldIn(folder))

	require.NoError(t, ClaimHolding(folder, "job c1"))
	assert.Equal(t, heldFile{folder: folder, owner: "job c1", url: "https://x/tool", checksum: "sum"}, from.heldIn(folder))
}

func TestSource_Verify(
	t *testing.T,
) {
	held := keptFile(t, "tool")

	require.NoError(t, source{}.verify(t.Context(), held.path()))
	require.ErrorIs(t, source{declaredChecksum: "${SUM}"}.verify(t.Context(), held.path()), ErrChecksumUnresolved)
	require.ErrorIs(t, source{checksum: "00"}.verify(t.Context(), held.path()), ErrChecksumMismatch)
}
