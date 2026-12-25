package advance_test

import (
	"context"
	"testing"

	"github.com/char2cs/asynx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type rowWrite func(
	ctx context.Context,
	cat advance.Advancer,
) error

func refuseAll(
	_ context.Context,
	ns domain.Namespace,
	_ *domain.Arrow,
	_ *domain.Arrow,
) error {
	return apperrors.NewExtensionNotAccepted(ns, []extensionfit.Problem{{Rule: extensionfit.RuleOtherParent}})
}

func jiraManifest(
	name string,
) *domain.Arrow {
	return &domain.Arrow{
		ArrowMeta:  domain.ArrowMeta{Name: name},
		Extends:    &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
		Extensions: []domain.ExtensionType{{Key: "skin"}},
	}
}

func seedExtension(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
) domain.Arrow {
	t.Helper()
	installed := jiraManifest("Installed")
	_, err := axArrow.SendWait(t.Context(), arrowcmds.AddArrow{
		Namespace:  rollingNs(),
		ArrowMeta:  installed.ArrowMeta,
		Extends:    installed.Extends,
		Extensions: installed.Extensions,
		Resolved:   domain.Resolved{Ref: "nightly-latest", Commit: "c1", Fingerprint: "c1"},
	})
	require.NoError(t, err)
	return rowOf(t, axArrow)
}

func rowOf(
	t *testing.T,
	axArrow asynx.Asynx[domain.Arrow],
) domain.Arrow {
	t.Helper()
	row, err := axArrow.Get(t.Context(), rollingNs().String())
	require.NoError(t, err)
	return row
}

func writesOf(
	name string,
) map[string]rowWrite {
	ahead := domain.Available{Ref: "nightly-latest", Commit: "c2"}
	return map[string]rowWrite{
		"an advance": func(ctx context.Context, cat advance.Advancer) error {
			return cat.Advance(ctx, rollingNs(), ahead, nil)
		},
		"a re-read": func(ctx context.Context, cat advance.Advancer) error {
			_, err := cat.RefreshToTarget(ctx, rollingNs(), domain.Available{Ref: "nightly-latest", Commit: "c1"})
			return err
		},
		"a staged update": func(ctx context.Context, cat advance.Advancer) error {
			_, err := cat.StageTarget(ctx, rollingNs(), manifest.Fetched{Arrow: jiraManifest(name), Release: ahead})
			return err
		},
	}
}

func TestAdopt_IsRecordedWhateverItsParentAccepts(
	t *testing.T,
) {
	installed := domain.Resolved{Ref: "nightly-latest", Commit: "c1", Fingerprint: "c1"}
	testCases := []struct {
		name  string
		seed  func(t *testing.T, axArrow asynx.Asynx[domain.Arrow]) domain.Arrow
		moved domain.Resolved
	}{
		{"a newer version", seedExtension, domain.Resolved{Ref: "nightly-latest", Commit: "c2"}},
		{"the same version", seedExtension, installed},
		{"a new row", func(*testing.T, asynx.Asynx[domain.Arrow]) domain.Arrow { return domain.Arrow{} }, installed},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			tc.seed(t, axArrow)
			cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, manifoldThatServes("New"), withFitCheck(refuseAll))

			require.NoError(t, cat.Adopt(t.Context(), rollingNs(), domain.SelectorPin, tc.moved, []byte("raw"), "arrow.yaml"))

			row := rowOf(t, axArrow)
			assert.Equal(t, tc.moved, row.Resolved)
			assert.Equal(t, jiraManifest("New").ArrowMeta, row.ArrowMeta)
		})
	}
}

func manifoldThatServes(
	name string,
) *mocks.Manifold {
	return &mocks.Manifold{ResolveArrowAtCommitResult: jiraManifest(name), ParseArrowResult: jiraManifest(name)}
}

func TestExtensionRow_NewManifestThatDoesNotFit_KeepsTheOneItHad(
	t *testing.T,
) {
	for name, write := range writesOf("New") {
		t.Run(name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			before := seedExtension(t, axArrow)
			untouched := &mocks.Vault{}
			cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, untouched, manifoldThatServes("New"), withFitCheck(refuseAll))

			require.ErrorIs(t, write(t.Context(), cat), apperrors.ErrExtensionNotAccepted)

			assert.Equal(t, before, rowOf(t, axArrow))
			assert.Empty(t, untouched.ArrowOps)
		})
	}
}

func TestExtensionRow_NewManifestThatFits_IsWrittenWhole(
	t *testing.T,
) {
	for name, write := range writesOf("New") {
		t.Run(name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			seedExtension(t, axArrow)
			cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, manifoldThatServes("New"))

			require.NoError(t, write(t.Context(), cat))

			row, want := rowOf(t, axArrow), jiraManifest("New")
			assert.Equal(t, want.ArrowMeta, row.ArrowMeta)
			assert.Equal(t, want.Extends, row.Extends)
			assert.Equal(t, want.Extensions, row.Extensions)
		})
	}
}

func TestExtensionRow_SameManifest_IsNotAskedAbout(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	seedExtension(t, axArrow)
	cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, manifoldThatServes("Installed"), withFitCheck(refuseAll))
	target := domain.Available{Ref: "nightly-latest", Commit: "c2"}

	require.NoError(t, cat.Advance(t.Context(), rollingNs(), target, nil))

	assert.Equal(t, "c2", rowOf(t, axArrow).Resolved.Commit)
}

func TestStageTarget_InstalledManifestPutBack_IsNeverRefused(
	t *testing.T,
) {
	axArrow := newTestAsynxArrow(t)
	before := seedExtension(t, axArrow)
	ahead := domain.Available{Ref: "nightly-latest", Commit: "c2"}
	installed, err := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, nil).InstalledManifest(t.Context(), rollingNs())
	require.NoError(t, err)
	_, err = newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, nil).
		StageTarget(t.Context(), rollingNs(), manifest.Fetched{Arrow: jiraManifest("New"), Release: ahead})
	require.NoError(t, err)

	_, err = newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, nil, withFitCheck(refuseAll)).
		StageTarget(t.Context(), rollingNs(), installed)

	require.NoError(t, err)
	assert.Equal(t, before, rowOf(t, axArrow))
}

func TestStageTarget_NoRow_IsNotFound(
	t *testing.T,
) {
	cat := newTestable(&arrowStoreMocks.MockCQRS{}, newTestAsynxArrow(t), &mocks.Vault{}, nil)

	_, err := cat.StageTarget(t.Context(), rollingNs(), manifest.Fetched{Arrow: jiraManifest("New")})

	require.ErrorIs(t, err, apperrors.ErrNotFound)
}

func TestNewExtensionRow(
	t *testing.T,
) {
	add := map[string]rowWrite{
		"a dependency": func(ctx context.Context, cat advance.Advancer) error {
			_, err := cat.AddDependency(ctx, rollingNs())
			return err
		},
	}
	store := &arrowStoreMocks.MockCQRS{ResolveInstallFn: func(context.Context, domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
		return rollingNs(), jiraManifest("New"), nil
	}}
	for name, write := range add {
		t.Run(name+" that does not fit is not added", func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			untouched := &mocks.Vault{}
			cat := newTestable(store, axArrow, untouched, manifoldThatServes("New"), withFitCheck(refuseAll))

			require.ErrorIs(t, write(t.Context(), cat), apperrors.ErrExtensionNotAccepted)

			exists, err := axArrow.Exists(t.Context(), rollingNs().String())
			require.NoError(t, err)
			assert.False(t, exists)
			assert.Empty(t, untouched.ArrowOps)
		})
		t.Run(name+" that fits is added whole", func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			cat := newTestable(store, axArrow, &mocks.Vault{}, manifoldThatServes("New"))

			require.NoError(t, write(t.Context(), cat))

			row, want := rowOf(t, axArrow), jiraManifest("New")
			assert.Equal(t, want.Extends, row.Extends)
			assert.Equal(t, want.Extensions, row.Extensions)
		})
	}
}

func TestRequireAccepted_AnotherVersionOfAnExtension(
	t *testing.T,
) {
	testCases := map[string]struct {
		version *domain.Arrow
		check   advance.FitCheck
		want    error
	}{
		"it fits":          {jiraManifest("Newer"), fitting, nil},
		"it doesn't fit":   {jiraManifest("Newer"), refuseAll, apperrors.ErrExtensionNotAccepted},
		"nothing is newer": {jiraManifest("Installed"), refuseAll, nil},
	}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			axArrow := newTestAsynxArrow(t)
			before := seedExtension(t, axArrow)

			cat := newTestable(&arrowStoreMocks.MockCQRS{}, axArrow, &mocks.Vault{}, nil, withFitCheck(tc.check))

			err := cat.RequireAccepted(t.Context(), rollingNs(), tc.version)

			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, before, rowOf(t, axArrow))
		})
	}
}

func fitting(
	context.Context,
	domain.Namespace,
	*domain.Arrow,
	*domain.Arrow,
) error {
	return nil
}
