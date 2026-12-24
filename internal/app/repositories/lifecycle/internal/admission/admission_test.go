package admission

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/extensionfit"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

const (
	linkMaps       = "link github.com/acme/maps@stable to github.com/acme/server@stable"
	linkMapsOlder  = "link github.com/acme/maps@stable to github.com/acme/server@v1.*"
	walkMaps       = "walk the releases of github.com/acme/maps@stable"
	unlinkMaps     = "unlink github.com/acme/maps@stable"
	acceptedRun    = "./add map"
	notAcceptedRun = "./erase"
)

func serverTaking(
	run string,
	lastUsed time.Time,
) domain.Arrow {
	return domain.Arrow{
		Namespace: server,
		Extensions: []domain.ExtensionType{{
			Key: "map", Rules: map[string]domain.StepRule{domain.RuleInstall: {Run: []string{run}}},
		}},
		LastUsedAt: lastUsed,
	}
}

func extensionRunning(
	ns domain.Namespace,
	run string,
) domain.Arrow {
	return domain.Arrow{
		Namespace: ns,
		Extends:   &domain.Extends{Arrow: server.BareNamespace(), Type: "map"},
		Targets: map[domain.OS]domain.Target{domain.OSLinuxAMD64: {Lifecycle: domain.TargetLifecycle{
			Install: domainStep.StepList{domainStep.NewRunStep("add", run, false, "", true)},
		}}},
	}
}

func alsoStarting(
	extension domain.Arrow,
) domain.Arrow {
	target := extension.Targets[domain.OSLinuxAMD64]
	target.Lifecycle.Execute = target.Lifecycle.Install
	extension.Targets[domain.OSLinuxAMD64] = target
	return extension
}

func notAccepted(
	step int,
) []extensionfit.Problem {
	return []extensionfit.Problem{
		{Rule: extensionfit.RuleStepNotAllowed, Method: "install", Step: &step, Text: notAcceptedRun},
	}
}

func newAdmissionFamily() *family {
	yesterday := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	family := newFamily()
	family.rows[server] = serverTaking(acceptedRun, yesterday)
	family.rows[olderServer] = serverTaking(acceptedRun, yesterday.Add(time.Hour))
	family.rows[maps] = extensionRunning(maps, acceptedRun)
	family.rows[skins] = extensionRunning(skins, acceptedRun)
	family.rows[idle] = extensionRunning(idle, notAcceptedRun)
	return family
}

func withAvailable(
	extension domain.Arrow,
) domain.Arrow {
	extension.Available = &domain.Available{Ref: "v9", Commit: "c9"}
	return extension
}

func TestChoose(
	t *testing.T,
) {
	parentMissing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{server.BareNamespace()})
	fitting, refused := extensionRunning(maps, acceptedRun), extensionRunning(maps, notAcceptedRun)
	newer := alsoStarting(extensionRunning(maps, acceptedRun))
	newer.Targets[domain.OSLinuxAMD64] = extensionRunning(maps, acceptedRun).Targets[domain.OSLinuxAMD64]
	newer.Name = "newer"
	testCases := []struct {
		name     string
		change   func(family *family)
		want     []any
		wantWalk bool
		wantErr  error
	}{
		{"the installed version", func(*family) {}, []any{fitting, server}, true, nil},
		{
			"the version last used of two that take it",
			func(family *family) { family.states[olderServer] = domain.ArrowStateRunning },
			[]any{fitting, olderServer},
			true, nil,
		},
		{
			"the version that takes it, although the other was used last",
			func(family *family) {
				family.states[olderServer] = domain.ArrowStateReady
				family.rows[olderServer] = serverTaking("./old map", family.rows[olderServer].LastUsedAt)
			},
			[]any{fitting, server},
			true, nil,
		},
		{
			"a newer release that didn't fit before and isn't recorded",
			func(family *family) { family.releases = []domain.Arrow{newer, fitting} },
			[]any{newer, server},
			true, nil,
		},
		{
			"a newer release that fits",
			func(family *family) {
				family.rows[maps], family.releases = withAvailable(fitting), []domain.Arrow{refused, newer, fitting}
			},
			[]any{newer, server},
			true, nil,
		},
		{
			"the release it has, when none ahead fits",
			func(family *family) { family.rows[maps] = withAvailable(fitting) },
			[]any{withAvailable(fitting), server},
			true, nil,
		},
		{
			"the release it has, when the host is down",
			func(family *family) {
				family.rows[maps], family.errors[walkMaps] = withAvailable(fitting), assert.AnError
			},
			[]any{withAvailable(fitting), server},
			true, nil,
		},
		{
			"an older release",
			func(family *family) {
				family.rows[maps], family.releases = refused, []domain.Arrow{refused, fitting}
			},
			[]any{fitting, server},
			true, nil,
		},
		{
			"no version takes it",
			func(family *family) { family.rows[maps] = refused },
			[]any{domain.Arrow{}, domain.Namespace("")},
			true, apperrors.NewExtensionNotAccepted(maps, notAccepted(0)),
		},
		{
			"no version takes it, and the one that comes closest says why",
			func(family *family) {
				family.states[olderServer] = domain.ArrowStateReady
				older := domain.Arrow{Extensions: []domain.ExtensionType{{Key: "map"}}, LastUsedAt: family.rows[olderServer].LastUsedAt}
				family.rows[olderServer] = older
				family.rows[maps] = alsoStarting(extensionRunning(maps, acceptedRun))
			},
			[]any{domain.Arrow{}, domain.Namespace("")},
			true,
			apperrors.NewExtensionNotAccepted(maps, []extensionfit.Problem{{Rule: extensionfit.RuleMethodNotAllowed, Method: "execute"}}),
		},
		{
			"no release fits, and the newest says why",
			func(family *family) {
				family.rows[maps] = alsoStarting(extensionRunning(maps, acceptedRun))
				family.releases = []domain.Arrow{refused, family.rows[maps]}
			},
			[]any{domain.Arrow{}, domain.Namespace("")},
			true, apperrors.NewExtensionNotAccepted(maps, notAccepted(0)),
		},
		{
			"its releases cannot be read",
			func(family *family) { family.rows[maps], family.errors[walkMaps] = refused, assert.AnError },
			[]any{domain.Arrow{}, domain.Namespace("")},
			true, fmt.Errorf("look for a release of %s that fits: %w", maps, assert.AnError),
		},
		{
			"no version is installed",
			func(family *family) { family.states[server] = domain.ArrowStateAbsent },
			[]any{domain.Arrow{}, domain.Namespace("")},
			false, parentMissing,
		},
		{
			"the only version is leaving",
			func(family *family) { family.states[server] = domain.ArrowStateUninstalling },
			[]any{domain.Arrow{}, domain.Namespace("")},
			false, parentMissing,
		},
		{
			"it extends an arrow nobody added",
			func(family *family) {
				row := family.rows[maps]
				row.Extends = &domain.Extends{Arrow: "github.com/acme/gone", Type: "map"}
				family.rows[maps] = row
			},
			[]any{domain.Arrow{}, domain.Namespace("")},
			false, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/gone"}),
		},
		{
			"it is no extension",
			func(family *family) { family.rows[maps] = domain.Arrow{Namespace: maps} },
			[]any{domain.Arrow{}, domain.Namespace("")},
			false, fmt.Errorf("%s extends nothing: %w", maps, apperrors.ErrStateViolation),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)

			release, parent, err := family.admission().Choose(t.Context(), maps)

			assert.Equal(t, tc.wantErr, err)
			assert.Equal(t, tc.want, []any{release, parent})
			assert.Equal(t, tc.wantWalk, len(family.calls) == 1)
		})
	}
}

func TestChoose_WhatCannotBeReadIsAnError(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(family *family)
		want   error
	}{
		{"its own row", func(family *family) { delete(family.rows, maps) }, apperrors.ErrNotFound},
		{"the versions of the parent", func(family *family) { family.errors["versions"] = assert.AnError }, assert.AnError},
		{"the state of the parent", func(family *family) { family.errors["state"] = assert.AnError }, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)

			_, _, err := family.admission().Choose(t.Context(), maps)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, family.calls)
		})
	}
}

func TestJoin_CanBeUndone(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		before  map[domain.Namespace]domain.Namespace
		wantEnd string
	}{
		{"it had no parent", nil, unlinkMaps},
		{"it had another parent", map[domain.Namespace]domain.Namespace{maps: olderServer}, linkMapsOlder},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			family.parents = tc.before

			undo, err := family.admission().Join(t.Context(), maps, server)
			require.NoError(t, err)
			require.NoError(t, undo(t.Context()))

			assert.Equal(t, []string{linkMaps, tc.wantEnd}, family.calls)
		})
	}
}

func TestJoinAndLeave_AnError(
	t *testing.T,
) {
	unread, unwritten := newAdmissionFamily(), newAdmissionFamily()
	unread.errors["parent"] = assert.AnError
	unwritten.errors[linkMaps], unwritten.errors[unlinkMaps] = assert.AnError, assert.AnError

	_, notRead := unread.admission().Join(t.Context(), maps, server)
	_, notLinked := unwritten.admission().Join(t.Context(), maps, server)

	require.ErrorIs(t, notRead, assert.AnError)
	assert.Empty(t, unread.calls)
	require.ErrorIs(t, notLinked, assert.AnError)
	assert.ErrorIs(t, unwritten.admission().Leave(t.Context(), maps), assert.AnError)
}

func (f *family) uninstalling(
	t *testing.T,
	parents []domain.Namespace,
) {
	t.Helper()
	for _, parent := range parents {
		_, _, err := f.turns.TakeToUninstall(parent, nil)
		require.NoError(t, err)
	}
}

func TestChoose_AParentThatIsLeavingIsLeftOut(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		leaving []domain.Namespace
		want    domain.Namespace
		wantErr error
	}{
		{"none leaves", nil, olderServer, nil},
		{"the one used last leaves", []domain.Namespace{olderServer}, server, nil},
		{"both leave", []domain.Namespace{olderServer, server}, "", apperrors.ErrExtensionParentMissing},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			family.states[olderServer] = domain.ArrowStateReady
			family.uninstalling(t, tc.leaving)

			_, parent, err := family.admission().Choose(t.Context(), maps)

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, parent)
		})
	}
}

func TestJoin_AParentThatIsLeavingIsNotJoined(
	t *testing.T,
) {
	family := newAdmissionFamily()
	family.parents = map[domain.Namespace]domain.Namespace{maps: olderServer}
	_, _, err := family.turns.TakeToUninstall(server, nil)
	require.NoError(t, err)

	_, err = family.admission().Join(t.Context(), maps, server)

	assert.Equal(t, apperrors.NewFamilyBusy("install", server, domain.ArrowStateUninstalling), err)
	assert.Empty(t, family.calls)
}
