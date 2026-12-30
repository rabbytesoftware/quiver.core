package gather_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/fletcher/internal/picker"
)

func draftWith(
	t *testing.T,
	readme string,
	assets []domain.ReleaseAsset,
) (string, []string) {
	t.Helper()
	var asked []string
	host := &stubHost{
		assets: assets,
		page:   pageWith("og:description", "Tool searches things."),
		files:  map[string][]byte{"README.md": []byte(readme)},
	}
	host.onRequest = func(
		r *http.Request,
	) bool {
		host.mu.Lock()
		defer host.mu.Unlock()
		asked = append(asked, r.URL.Path)
		return true
	}
	manifest, err := newDrafter(t, host, picker.New()).Draft(context.Background(), testNS, testTag)
	require.NoError(t, err)
	return strings.ReplaceAll(string(manifest), host.server.URL, ""), asked
}

func TestDrafter_Draft_TheTitleChangesTheNameAndNothingElse(
	t *testing.T,
) {
	plain, before := draftWith(t, "Tool searches things fast.\n", realAssets())
	titled, after := draftWith(t, "# *Tool!*\n\nTool searches things fast.\n", realAssets())

	assert.Contains(t, plain, "\n  name: tool\n")
	assert.Equal(t, strings.Replace(plain, "\n  name: tool\n", "\n  name: Tool!\n", 1), titled)
	assert.ElementsMatch(t, before, after)
}

func TestDrafter_Draft_AReleaseFileConfirmsTheTitle(
	t *testing.T,
) {
	released := []domain.ReleaseAsset{{Name: "SearchThings-x86_64.AppImage", URL: "https://example.test/s.AppImage", Digest: digestA}}

	named, _ := draftWith(t, "# Search Things\n", released)
	unnamed, _ := draftWith(t, "# Search Things\n", realAssets())

	assert.Equal(t, "Search Things", parse(t, []byte(named)).Name)
	assert.Equal(t, "tool", parse(t, []byte(unnamed)).Name)
}

func TestDrafter_Draft_AReleaseFileGivesTheNameItsCapitals(
	t *testing.T,
) {
	released := []domain.ReleaseAsset{
		{Name: "TOOL-1.0-arm64.dmg", URL: "https://example.test/t.dmg", Digest: digestA},
		{Name: "Tool-1.0-x86_64.AppImage", URL: "https://example.test/t.AppImage", Digest: digestB},
	}

	manifest, _ := draftWith(t, "", released)

	drafted := parse(t, []byte(manifest))
	assert.Equal(t, "Tool", drafted.Name, "the first platform's file is asked first")
	assert.Equal(t, "tool", drafted.Targets[domain.OSLinuxAMD64].Expose.Desktop[0].Name, "the entry keeps the repository's name")
}
