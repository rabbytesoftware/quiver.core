package vault

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault/internal/pathsafe"
)

func TestAdversarial_WorkDir_NestedSelectorIsInsideAnotherIdentity(
	t *testing.T,
) {
	v := newTestVault(t)
	ctx := context.Background()
	outer := domain.Namespace("github.com/u/crowbar@release")
	inner := domain.Namespace("github.com/u/crowbar@release/1.0")

	innerDir, err := v.WorkDir(ctx, inner)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(innerDir, "installed.bin"), []byte("bits"), 0o600))
	_, err = v.WorkDir(ctx, outer)
	require.NoError(t, err)

	require.NoError(t, v.DeleteWorkDir(ctx, outer, rowsOf()))

	_, statErr := os.Stat(filepath.Join(innerDir, "installed.bin"))
	assert.NoError(t, statErr, "removing crowbar@release must not delete crowbar@release/1.0's workdir")
}

func TestAdversarial_Identities_DifferingOnlyByCaseShareDisk(
	t *testing.T,
) {
	s := newTestStore(t)
	upper := domain.Namespace("github.com/u/crowbar@Nightly")
	lower := domain.Namespace("github.com/u/crowbar@nightly")

	upperDir, err := s.namespacePath(upper)
	require.NoError(t, err)
	lowerDir, err := s.namespacePath(lower)
	require.NoError(t, err)
	assert.False(t, strings.EqualFold(upperDir, lowerDir),
		"two identities must never map to workdirs a case-insensitive filesystem treats as one: %s vs %s", upperDir, lowerDir)
	assert.False(t, strings.EqualFold(s.manifestFilePath(upper, "ARROW.md"), s.manifestFilePath(lower, "ARROW.md")),
		"two identities must never share a manifest cache file on a case-insensitive filesystem")
}

func TestAdversarial_Identities_GlobAndItsEscapeStayApart(
	t *testing.T,
) {
	s := newTestStore(t)
	glob := domain.Namespace("github.com/u/crowbar@v1.*")
	literal := domain.Namespace("github.com/u/crowbar@v1.%2A")

	globDir, err := s.namespacePath(glob)
	require.NoError(t, err)
	literalDir, err := s.namespacePath(literal)
	require.NoError(t, err)
	assert.NotEqual(t, globDir, literalDir)
	assert.NotEqual(t, s.manifestFilePath(glob, "ARROW.md"), s.manifestFilePath(literal, "ARROW.md"))
	assert.Equal(t, glob, pathsafe.NamespaceOf(strings.TrimPrefix(filepath.ToSlash(globDir), filepath.ToSlash(s.namespacesPath)+"/")))
	assert.Equal(t, literal, pathsafe.NamespaceOf(strings.TrimPrefix(filepath.ToSlash(literalDir), filepath.ToSlash(s.namespacesPath)+"/")))
}

func TestAdversarial_PutArrow_LongSelectorIsCachable(
	t *testing.T,
) {
	v := newTestVault(t)
	ns := domain.Namespace("github.com/u/crowbar@release-" + strings.Repeat("x", 240))

	err := v.PutArrow(context.Background(), ns, ManifestFile{Content: []byte("# m"), Filename: "ARROW.md"})
	assert.NoError(t, err, "a 248-character tag is a legal git ref")
}
