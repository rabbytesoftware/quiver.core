package assemblerinternal_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	assemblerinternal "github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestWorkDirError(
	t *testing.T,
) {
	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{name: "another identity's folder", err: vault.ErrWorkDirCollision, wantCode: apperrors.CodeAlreadyExists},
		{name: "a damaged list of folders", err: vault.ErrFoldersUnreadable, wantCode: apperrors.CodeFoldersUnreadable},
		{name: "a full disk", err: errors.New("disk full"), wantCode: apperrors.CodeWorkDirUnavailable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := assemblerinternal.WorkDirError("github.com/u/r@stable", tt.err)

			code, _, _ := apperrors.Describe(err)
			assert.Equal(t, tt.wantCode, code)
			assert.ErrorIs(t, err, apperrors.ErrWorkDirUnavailable)
			assert.ErrorIs(t, err, tt.err)
		})
	}
}

func TestWorkDirError_DamagedListOfFolders_NamesItsFiles(
	t *testing.T,
) {
	namespaces := t.TempDir()
	record := filepath.Join(namespaces, "folders.json")
	require.NoError(t, os.WriteFile(record, []byte("damaged"), 0o600))
	v, err := vault.New(t.TempDir(), namespaces, time.Hour)
	require.NoError(t, err)
	t.Cleanup(func() { _ = v.Close() })
	_, err = v.WorkDir(context.Background(), "github.com/u/r@stable")

	code, _, detail := apperrors.Describe(assemblerinternal.WorkDirError("github.com/u/r@stable", err))

	assert.Equal(t, apperrors.CodeFoldersUnreadable, code)
	assert.Equal(t, map[string]any{"path": record, "backup": record + ".bak"}, detail)
}
