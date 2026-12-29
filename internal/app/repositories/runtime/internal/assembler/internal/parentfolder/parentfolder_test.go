package parentfolder_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	appmocks "github.com/rabbytesoftware/quiver.core/internal/app/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/assembler/internal/parentfolder"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

func TestParentFolder_Of_PassesOnWhatItCannotRead(
	t *testing.T,
) {
	const parent = domain.Namespace("github.com/user/parent@stable")
	boom := errors.New("disk")
	extension := domain.Arrow{
		Namespace: "github.com/user/theme@v1",
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: parent.BareNamespace(), Type: "theme"}},
		Resolved:  domain.Resolved{Ref: "v1"},
	}
	testCases := []struct {
		name      string
		stateErr  error
		arrowErr  error
		folderErr error
	}{
		{name: "the state", stateErr: boom},
		{name: "the manifest", arrowErr: boom},
		{name: "the folder", folderErr: boom},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parentOf := func(context.Context, domain.Namespace) (domain.Namespace, bool, error) {
				return parent, true, nil
			}
			getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
				return &domain.Arrow{Namespace: parent, Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme"}}}}, tc.arrowErr
			}
			axRuntime := &appmocks.AsynxRuntime{GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
				return domainRuntime.ArrowRuntime{State: domain.ArrowStateReady}, tc.stateErr
			}}
			folder := parentfolder.New(parentOf, getArrow, axRuntime, &mocks.Vault{WorkDirErr: tc.folderErr}, domain.OSLinuxAMD64)

			_, err := folder.Of(context.Background(), extension, false)

			assert.ErrorIs(t, err, boom)
		})
	}
}

func TestParentFolder_Of(
	t *testing.T,
) {
	const parent = domain.Namespace("github.com/user/parent@stable")
	testCases := []struct {
		name     string
		isPlaced bool
		state    domain.ArrowState
		leaves   bool
		want     string
		wantErr  error
	}{
		{name: "its parent is there", isPlaced: true, state: domain.ArrowStateReady, want: "/parent"},
		{name: "its parent is leaving", isPlaced: true, state: domain.ArrowStateUninstalling, wantErr: apperrors.ErrExtensionParentMissing},
		{name: "it leaves with its parent", isPlaced: true, state: domain.ArrowStateUninstalling, leaves: true, want: "/parent"},
		{name: "it has no parent", wantErr: apperrors.ErrExtensionParentMissing},
		{name: "it leaves and has no parent", leaves: true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			parentOf := func(context.Context, domain.Namespace) (domain.Namespace, bool, error) {
				return parent, tc.isPlaced, nil
			}
			getArrow := func(context.Context, domain.Namespace) (*domain.Arrow, error) {
				return &domain.Arrow{Namespace: parent, Extending: domain.Extending{Extensions: []domain.ExtensionType{{Key: "theme"}}}}, nil
			}
			axRuntime := &appmocks.AsynxRuntime{GetFn: func(context.Context, string) (domainRuntime.ArrowRuntime, error) {
				return domainRuntime.ArrowRuntime{State: tc.state}, nil
			}}
			extension := domain.Arrow{
				Namespace: "github.com/user/theme@v1",
				Extending: domain.Extending{Extends: &domain.Extends{Arrow: parent.BareNamespace(), Type: "theme"}},
				Resolved:  domain.Resolved{Ref: "v1"},
			}
			folder := parentfolder.New(parentOf, getArrow, axRuntime, &mocks.Vault{WorkDirValue: "/parent"}, domain.OSLinuxAMD64)

			got, err := folder.Of(context.Background(), extension, tc.leaves)

			assert.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
		})
	}
}
