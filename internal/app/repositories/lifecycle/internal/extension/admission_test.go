package extension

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
	wantServer     = "want github.com/acme/server@stable"
	linkMapsOlder  = "link github.com/acme/maps@stable to github.com/acme/server@v1.*"
	wantOlder      = "want github.com/acme/server@v1.*"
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

func TestJoinParent(
	t *testing.T,
) {
	parentMissing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{server.BareNamespace()})
	testCases := []struct {
		name      string
		change    func(family *family)
		wantCalls []string
		want      error
	}{
		{"the installed version", func(*family) {}, []string{linkMaps, wantServer}, nil},
		{
			"the version last used of two that take it",
			func(family *family) { family.states[olderServer] = domain.ArrowStateRunning },
			[]string{linkMapsOlder, wantOlder},
			nil,
		},
		{
			"the version that takes it, although the other was used last",
			func(family *family) {
				family.states[olderServer] = domain.ArrowStateReady
				family.rows[olderServer] = serverTaking("./old map", family.rows[olderServer].LastUsedAt)
			},
			[]string{linkMaps, wantServer},
			nil,
		},
		{
			"no version takes it",
			func(family *family) { family.rows[maps] = extensionRunning(maps, notAcceptedRun) },
			[]string{walkMaps},
			apperrors.NewExtensionNotAccepted(maps, notAccepted(0)),
		},
		{
			"no version takes it, and the one that comes closest says why",
			func(family *family) {
				family.states[olderServer] = domain.ArrowStateReady
				older := domain.Arrow{Extensions: []domain.ExtensionType{{Key: "map"}}, LastUsedAt: family.rows[olderServer].LastUsedAt}
				family.rows[olderServer] = older
				family.rows[maps] = alsoStarting(extensionRunning(maps, acceptedRun))
			},
			[]string{walkMaps},
			apperrors.NewExtensionNotAccepted(maps, []extensionfit.Problem{{Rule: extensionfit.RuleMethodNotAllowed, Method: "execute"}}),
		},
		{
			"no version takes it, but one takes an older release",
			func(family *family) {
				family.rows[maps] = extensionRunning(maps, notAcceptedRun)
				family.releases = []domain.Arrow{family.rows[maps], extensionRunning(maps, acceptedRun)}
			},
			[]string{walkMaps, linkMaps, wantServer},
			nil,
		},
		{
			"no release fits, and the newest says why",
			func(family *family) {
				family.rows[maps] = alsoStarting(extensionRunning(maps, acceptedRun))
				family.releases = []domain.Arrow{extensionRunning(maps, notAcceptedRun), family.rows[maps]}
			},
			[]string{walkMaps},
			apperrors.NewExtensionNotAccepted(maps, notAccepted(0)),
		},
		{
			"its older releases cannot be read",
			func(family *family) {
				family.rows[maps] = extensionRunning(maps, notAcceptedRun)
				family.errors[walkMaps] = assert.AnError
			},
			[]string{walkMaps},
			fmt.Errorf("look for an older release of %s: %w", maps, assert.AnError),
		},
		{
			"no version is installed",
			func(family *family) { family.states[server] = domain.ArrowStateAbsent },
			nil, parentMissing,
		},
		{
			"the only version is leaving",
			func(family *family) { family.states[server] = domain.ArrowStateUninstalling },
			nil, parentMissing,
		},
		{
			"it extends an arrow nobody added",
			func(family *family) {
				row := family.rows[maps]
				row.Extends = &domain.Extends{Arrow: "github.com/acme/gone", Type: "map"}
				family.rows[maps] = row
			},
			nil, apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/gone"}),
		},
		{
			"an ordinary arrow has no parent any more",
			func(family *family) { family.rows[maps] = domain.Arrow{Namespace: maps} },
			[]string{unlinkMaps},
			nil,
		},
		{
			"the link cannot be written",
			func(family *family) { family.errors[linkMaps] = assert.AnError },
			[]string{linkMaps},
			assert.AnError,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)

			err := family.extensions().JoinParent(t.Context(), maps)

			assert.Equal(t, tc.want, err)
			assert.Equal(t, tc.wantCalls, family.recorded())
		})
	}
}

func TestJoinWithOlder(
	t *testing.T,
) {
	refusal := apperrors.NewExtensionNotAccepted(maps, notAccepted(0))
	older := extensionRunning(maps, acceptedRun)
	testCases := []struct {
		name      string
		change    func(family *family)
		wantCalls []string
		want      error
	}{
		{"a release fits", func(family *family) { family.releases = []domain.Arrow{older} }, []string{walkMaps, linkMaps, wantServer}, nil},
		{"none fits", func(*family) {}, []string{walkMaps}, refusal},
		{
			"its parent is gone", func(family *family) { family.states[server] = domain.ArrowStateAbsent }, nil,
			apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{server.BareNamespace()}),
		},
		{"it is no extension", func(family *family) { family.rows[maps] = domain.Arrow{Namespace: maps} }, nil, refusal},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)

			err := family.extensions().JoinWithOlder(t.Context(), maps, refusal)

			assert.Equal(t, tc.want, err)
			assert.Equal(t, tc.wantCalls, family.recorded())
		})
	}
}

func TestJoinParent_WhatCannotBeReadLinksNothing(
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

			err := family.extensions().JoinParent(t.Context(), maps)

			require.ErrorIs(t, err, tc.want)
			assert.Empty(t, family.recorded())
		})
	}
}

func TestJoinParent_AParentThatCannotBeKeptIsAnError(
	t *testing.T,
) {
	family := newAdmissionFamily()
	family.errors[wantServer] = assert.AnError

	assert.ErrorIs(t, family.extensions().JoinParent(t.Context(), maps), assert.AnError)
}

func TestRequireNoneStranded(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		change func(family *family)
		takes  string
		want   error
	}{
		{"all still fit", func(*family) {}, acceptedRun, nil},
		{"one that isn't installed is not asked", func(family *family) { family.linked = []domain.Namespace{idle} }, "./other", nil},
		{
			"one that is being installed is asked too",
			func(family *family) {
				family.linked = []domain.Namespace{idle}
				family.states[idle] = domain.ArrowStateInstalling
			},
			acceptedRun,
			&StrandedError{[]string{idle.String()}, notAccepted(0)},
		},
		{
			"one no longer fits",
			func(family *family) { family.rows[skins] = extensionRunning(skins, notAcceptedRun) },
			acceptedRun,
			&StrandedError{[]string{skins.String()}, notAccepted(0)},
		},
		{
			"none fits any more",
			func(family *family) {
				family.rows[maps] = extensionRunning(maps, notAcceptedRun)
				family.rows[skins] = extensionRunning(skins, notAcceptedRun)
			},
			acceptedRun,
			&StrandedError{[]string{maps.String(), skins.String()}, append(notAccepted(0), notAccepted(0)...)},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			family := newAdmissionFamily()
			tc.change(family)
			target := serverTaking(tc.takes, time.Time{})
			target.Namespace = ""

			err := family.extensions().RequireNoneStranded(t.Context(), server, &target)

			assert.Equal(t, tc.want, err)
			assert.Empty(t, target.Namespace)
		})
	}
}

func TestRequireNoneStranded_WhatCannotBeReadIsAnError(
	t *testing.T,
) {
	for _, unreadable := range []string{"extensions", "state"} {
		t.Run(unreadable, func(t *testing.T) {
			family := newAdmissionFamily()
			family.errors[unreadable] = assert.AnError
			target := serverTaking(acceptedRun, time.Time{})

			assert.ErrorIs(t, family.extensions().RequireNoneStranded(t.Context(), server, &target), assert.AnError)
		})
	}
}
