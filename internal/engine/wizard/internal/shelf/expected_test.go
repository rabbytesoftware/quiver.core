package shelf

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf/mocks"
)

func TestShelf_Expected_KnowsADeclaredProgramBeforeItIsPlaced(
	t *testing.T,
) {
	f := newFixture(t, "windows")
	programs := t.TempDir()
	f.Env["PROGRAMFILES"] = programs
	wd := f.Workdir(t, mocks.NsA)
	desktop := []domain.ExposeEntry{
		{Name: "Vendor", Path: `${PROGRAMFILES}/Vendor/vendor.exe`},
		{Name: "Found later", Path: domain.ExposeAuto},
		{Name: "Elsewhere", Path: "../../escape.exe"},
	}
	assert.Empty(t, f.shelf.Expected(t.Context(), wd, desktop))

	exe := filepath.Join(programs, "Vendor", "vendor.exe")
	mocks.WriteFile(t, exe, "x", 0o755)
	assert.Equal(t, []string{exe}, f.shelf.Expected(t.Context(), wd, desktop))

	_, err := f.shelf.Apply(t.Context(), mocks.NsA, wd, domain.Expose{Desktop: desktop[:1]}, domain.ArrowMedia{})
	require.NoError(t, err)
	assert.Equal(t, []string{exe}, f.shelf.Expected(t.Context(), wd, nil), "a later method knows it without the entries")
}
