package advance_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/advance"
	arrowcmds "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/commands"
	arrowStoreMocks "github.com/rabbytesoftware/quiver.core/internal/app/repositories/arrow/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

const extendedNs = domain.Namespace("github.com/user/parent")

func extensionThat(
	command string,
) *domain.Arrow {
	install := step.StepList{step.NewRunStep("", command, false, "", true)}
	return &domain.Arrow{
		ArrowMeta: domain.ArrowMeta{Name: command},
		Extending: domain.Extending{Extends: &domain.Extends{Arrow: extendedNs, Type: "theme"}},
		Targets:   map[domain.OS]domain.Target{domain.CurrentOS(): {Lifecycle: domain.TargetLifecycle{Install: install}}},
	}
}

func libraryWithParent() *arrowStoreMocks.MockCQRS {
	parent := domain.Arrow{
		Namespace: extendedNs + "@stable",
		Extending: domain.Extending{Extensions: []domain.ExtensionType{{
			Key: "theme", Rules: map[string]domain.StepRule{"install": {Run: []string{"paint *"}}},
		}}},
	}
	return &arrowStoreMocks.MockCQRS{
		ListRepositoryFn: func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
			return []domain.Arrow{parent}, nil
		},
	}
}

func resolvingTo(
	store *arrowStoreMocks.MockCQRS,
	arrow *domain.Arrow,
	ref string,
) *arrowStoreMocks.MockCQRS {
	store.ResolveInstallFn = func(_ context.Context, ns domain.Namespace) (domain.Namespace, *domain.Arrow, error) {
		found := *arrow
		found.Resolved = domain.Resolved{Ref: ref, Commit: "c1"}
		return ns, &found, nil
	}
	return store
}

func TestAdd_AndTheReleaseOfASwitch_AskTheExtendedArrow(
	t *testing.T,
) {
	testCases := []struct {
		name  string
		store *arrowStoreMocks.MockCQRS
		want  error
	}{
		{name: "it fits", store: resolvingTo(libraryWithParent(), extensionThat("paint red"), "v1")},
		{name: "it doesn't fit", store: resolvingTo(libraryWithParent(), extensionThat("rm -r x"), "v1"), want: apperrors.ErrExtensionNotAccepted},
		{name: "the extended arrow isn't here", store: resolvingTo(&arrowStoreMocks.MockCQRS{}, extensionThat("rm -r x"), "v1")},
		{name: "a release a shell would read", store: resolvingTo(&arrowStoreMocks.MockCQRS{}, extensionThat("paint red"), "v1;id"), want: apperrors.ErrExtensionNotAccepted},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			axArrow := newTestAsynxArrow(t)
			cat := newTestable(tc.store, axArrow, &mocks.Vault{}, &mocks.Manifold{})

			addErr := cat.Add(ctx, stableNs())
			_, dependencyErr := cat.AddDependency(ctx, stableNs())
			_, releaseErr := cat.ResolveRelease(ctx, stableNs())

			require.ErrorIs(t, addErr, tc.want)
			require.ErrorIs(t, dependencyErr, tc.want)
			require.ErrorIs(t, releaseErr, tc.want)
			exists, err := axArrow.Exists(ctx, stableNs().String())
			require.NoError(t, err)
			assert.Equal(t, tc.want == nil, exists)
		})
	}
}

func TestAdd_LibraryCannotBeRead(
	t *testing.T,
) {
	boom := errors.New("disk")
	store := resolvingTo(&arrowStoreMocks.MockCQRS{}, extensionThat("paint red"), "v1")
	store.ListRepositoryFn = func(context.Context, domain.Namespace) ([]domain.Arrow, error) {
		return nil, boom
	}
	cat := newTestable(store, newTestAsynxArrow(t), &mocks.Vault{}, &mocks.Manifold{})

	assert.ErrorIs(t, cat.Add(context.Background(), stableNs()), boom)
}

func TestMoves_KeepTheRowWhenTheNewManifestIsNotAccepted(
	t *testing.T,
) {
	ordinary := extensionThat("paint red")
	ordinary.Extends = nil
	target := domain.Available{Ref: "v2", Commit: "c2"}
	installed := domain.Available{Ref: "v1", Commit: "c1"}
	moves := map[string]func(ctx context.Context, cat advance.Advancer, to domain.Available) error{
		"advance": func(ctx context.Context, cat advance.Advancer, to domain.Available) error {
			return cat.Advance(ctx, stableNs(), to)
		},
		"refresh": func(ctx context.Context, cat advance.Advancer, to domain.Available) error {
			_, err := cat.RefreshToTarget(ctx, stableNs(), to)
			return err
		},
		"adopt": func(ctx context.Context, cat advance.Advancer, to domain.Available) error {
			return cat.Adopt(ctx, stableNs(), domain.SelectorPin, domain.Resolved{Ref: to.Ref, Commit: to.Commit}, nil, "ARROW.md")
		},
	}
	testCases := []struct {
		name    string
		row     string
		brought *domain.Arrow
		target  domain.Available
		moves   []string
		want    error
	}{
		{name: "it fits", row: "paint red", brought: extensionThat("paint blue"), target: target, moves: []string{"advance", "refresh", "adopt"}},
		{name: "it doesn't fit", row: "paint red", brought: extensionThat("rm -r x"), target: target, moves: []string{"advance", "refresh", "adopt"}, want: apperrors.ErrExtensionNotAccepted},
		{name: "it extends nothing any more", row: "paint red", brought: ordinary, target: target, moves: []string{"advance", "refresh", "adopt"}, want: apperrors.ErrExtensionNotAccepted},
		{name: "the same manifest isn't asked about", row: "rm -r x", brought: extensionThat("rm -r x"), target: target, moves: []string{"advance", "refresh", "adopt"}},
		{
			name: "the same manifest in a release a shell would read", row: "paint red", brought: extensionThat("paint red"),
			target: domain.Available{Ref: "v2$(id)", Commit: "c1"}, moves: []string{"advance", "refresh", "adopt"}, want: apperrors.ErrExtensionNotAccepted,
		},
		{name: "the installed release is put back", row: "paint red", brought: extensionThat("rm -r x"), target: installed, moves: []string{"refresh"}},
	}
	for _, tc := range testCases {
		for _, move := range tc.moves {
			t.Run(tc.name+"/"+move, func(t *testing.T) {
				ctx := context.Background()
				axArrow := newTestAsynxArrow(t)
				before := extensionThat(tc.row)
				_, err := axArrow.SendWait(ctx, arrowcmds.AddArrow{
					Namespace: stableNs(), ArrowMeta: before.ArrowMeta, Targets: before.Targets, Extending: domain.Extending{Extends: before.Extends},
					DirectInstall: true, Resolved: domain.Resolved{Ref: "v1", Commit: "c1"},
				})
				require.NoError(t, err)
				vault := &mocks.Vault{}
				m := &mocks.Manifold{ResolveArrowAtCommitResult: tc.brought, ParseArrowResult: tc.brought}
				cat := newTestable(libraryWithParent(), axArrow, vault, m)

				err = moves[move](ctx, cat, tc.target)

				require.ErrorIs(t, err, tc.want)
				row, err := axArrow.Get(ctx, stableNs().String())
				require.NoError(t, err)
				if tc.want == nil {
					assert.Equal(t, tc.brought.Name, row.Name)
					return
				}
				assert.Equal(t, tc.row, row.Name)
				assert.Empty(t, vault.PutArrowFiles)
			})
		}
	}
}

func TestAdopt_ANewRowThatIsNotAccepted_LeavesNoManifest(
	t *testing.T,
) {
	vault := &mocks.Vault{}
	cat := newTestable(libraryWithParent(), newTestAsynxArrow(t), vault, &mocks.Manifold{ParseArrowResult: extensionThat("rm -r x")})

	err := cat.Adopt(context.Background(), stableNs(), domain.SelectorPin, domain.Resolved{Ref: "v1", Commit: "c1"}, nil, "ARROW.md")

	require.ErrorIs(t, err, apperrors.ErrExtensionNotAccepted)
	assert.Empty(t, vault.PutArrowFiles)
}
