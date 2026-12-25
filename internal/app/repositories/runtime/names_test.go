package runtime

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
)

func TestNewNames_AnArrowWithoutAFolderHasNone(
	t *testing.T,
) {
	home := t.TempDir()
	w, err := wizard.New(nil, 1, wizard.WithSandboxHome(home))
	require.NoError(t, err)
	v, err := vault.New(filepath.Join(home, "vault"), filepath.Join(home, "namespaces"), time.Hour)
	require.NoError(t, err)

	require.NoError(t, NewNames(w, v).RegainNames(t.Context(), domain.Namespace("github.com/acme/app@stable"), nil))
}
