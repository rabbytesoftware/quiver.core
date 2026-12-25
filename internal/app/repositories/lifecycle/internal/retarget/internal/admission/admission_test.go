package admission_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models/manifest"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	stable  = domain.Namespace("github.com/user/app@stable")
	nightly = domain.Namespace("github.com/user/app@nightly")
	java    = domain.Namespace("github.com/user/java@v21")
	redis   = domain.Namespace("github.com/user/redis@v7")
)

type library struct {
	rows       map[domain.Namespace]*domain.Arrow
	runtime    *domainRuntime.ArrowRuntime
	needing    []domain.Namespace
	isSettling bool
	failing    map[string]error
	prepared   []domainRuntime.RunOrder
	judgements []string
}

func (l *library) Exists(
	_ context.Context,
	ns domain.Namespace,
) (bool, error) {
	return l.rows[ns] != nil, l.failing["exists"]
}

func (l *library) Get(
	_ context.Context,
	ns domain.Namespace,
) (*domain.Arrow, error) {
	return l.rows[ns], l.failing["get "+ns.Ref()]
}

func (l *library) GetRuntime(
	context.Context,
	domain.Namespace,
) (*domainRuntime.ArrowRuntime, error) {
	return l.runtime, l.failing["runtime"]
}

func (l *library) Prepare(
	_ context.Context,
	order domainRuntime.RunOrder,
) error {
	l.prepared = append(l.prepared, order)
	return l.failing["prepare"]
}

func (l *library) VersionDependents(
	context.Context,
	domain.Namespace,
) ([]domain.Namespace, error) {
	return l.needing, l.failing["dependents"]
}

func (l *library) Compare(
	context.Context,
	domainRuntime.DepSyncInfo,
	*domain.Arrow,
	*domain.Arrow,
) (added, retired []domain.Namespace, err error) {
	return []domain.Namespace{java}, []domain.Namespace{redis}, l.failing["compare"]
}

func (l *library) RequireAccepted(
	_ context.Context,
	ns domain.Namespace,
	version *domain.Arrow,
) error {
	return l.judged("accepted", ns, version)
}

func (l *library) RequireNoneStranded(
	_ context.Context,
	ns domain.Namespace,
	version *domain.Arrow,
) error {
	return l.judged("stranded", ns, version)
}

func (l *library) judged(
	call string,
	ns domain.Namespace,
	version *domain.Arrow,
) error {
	l.judgements = append(l.judgements, call+" "+ns.Ref()+" at "+version.Namespace.Ref())
	return l.failing[call]
}

func newLibrary(
	state domain.ArrowState,
) *library {
	return &library{
		rows:    map[domain.Namespace]*domain.Arrow{stable: {Namespace: stable}},
		runtime: &domainRuntime.ArrowRuntime{State: state},
		failing: map[string]error{},
	}
}

func (l *library) admit(
	ctx context.Context,
) (admission.Plan, error) {
	job := downloadjob.Job{ID: "a", Namespace: stable, SwitchTo: nightly, Target: domain.Available{Ref: "nightly", Commit: "c9"}}
	isSettling := func(domain.Namespace) bool { return l.isSettling }
	return admission.New(l, l, l, l, l, isSettling).Admit(ctx, job, manifest.Fetched{Arrow: &domain.Arrow{Namespace: nightly}})
}

func TestAdmit_WhatItWouldChange(
	t *testing.T,
) {
	full := admission.Plan{IsInstalled: true, Added: []domain.Namespace{java}, Retired: []domain.Namespace{redis}}
	order := domainRuntime.RunOrder{
		Namespace: stable, Method: domain.MethodUpdate, Manifest: &domain.Arrow{Namespace: nightly}, TargetRef: "nightly", JobID: "a",
	}
	tests := []struct {
		name     string
		state    domain.ArrowState
		want     admission.Plan
		prepared []domainRuntime.RunOrder
	}{
		{"it is installed", domain.ArrowStateReady, full, []domainRuntime.RunOrder{order}},
		{"a newer one is ahead", domain.ArrowStateOutdated, full, []domainRuntime.RunOrder{order}},
		{"nothing is installed", domain.ArrowStateAbsent, admission.Plan{}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary(tt.state)

			got, err := l.admit(t.Context())

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.prepared, l.prepared)
			assert.Equal(t, []string{"accepted stable at nightly", "stranded stable at nightly"}, l.judgements)
		})
	}
}

func TestAdmit_NothingEverRan_IsNotInstalled(
	t *testing.T,
) {
	l := newLibrary(domain.ArrowStateReady)
	l.runtime = nil

	got, err := l.admit(t.Context())

	require.NoError(t, err)
	assert.Equal(t, admission.Plan{}, got)
}

func TestAdmit_TheNewNameIsListed(
	t *testing.T,
) {
	tests := []struct {
		name  string
		state domain.ArrowState
		from  domain.Namespace
		want  error
	}{
		{"by the person", domain.ArrowStateAbsent, "", apperrors.ErrAlreadyExists},
		{"by a rename of this arrow that was cut off", domain.ArrowStateAbsent, stable, nil},
		{"and this arrow was installed since", domain.ArrowStateReady, stable, apperrors.ErrAlreadyExists},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary(tt.state)
			l.rows[nightly] = &domain.Arrow{Namespace: nightly, SwitchedFrom: tt.from}

			_, err := l.admit(t.Context())

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestAdmit_States(
	t *testing.T,
) {
	tests := map[domain.ArrowState]error{
		domain.ArrowStateRunning:      apperrors.ErrArrowRunning,
		domain.ArrowStateStopping:     apperrors.ErrArrowRunning,
		domain.ArrowStateDraining:     apperrors.ErrArrowRunning,
		domain.ArrowStateDetached:     apperrors.ErrArrowRunning,
		domain.ArrowStateInstalling:   apperrors.ErrStateViolation,
		domain.ArrowStateUpdating:     apperrors.ErrStateViolation,
		domain.ArrowStateUninstalling: apperrors.ErrStateViolation,
		domain.ArrowStateRemoved:      nil,
	}
	for state, want := range tests {
		t.Run(string(state), func(t *testing.T) {
			_, err := newLibrary(state).admit(t.Context())

			assert.ErrorIs(t, err, want)
		})
	}
}

func TestAdmit_Refusals(
	t *testing.T,
) {
	tests := []struct {
		name  string
		spoil func(
			l *library,
		)
		want error
	}{
		{"its update isn't settled", func(l *library) { l.isSettling = true }, apperrors.ErrStateViolation},
		{
			"a method runs beside it",
			func(l *library) { l.runtime.SideRun = &domainRuntime.Execution{Method: "backup"} },
			apperrors.ErrMethodRunning,
		},
		{"another arrow names this version", func(l *library) { l.needing = []domain.Namespace{java} }, apperrors.ErrVersionNeeded},
		{"the arrow it extends accepts it no longer", failingWith("accepted", apperrors.ErrExtensionNotAccepted), apperrors.ErrExtensionNotAccepted},
		{"what extends it would not fit any more", failingWith("stranded", apperrors.ErrExtensionNotAccepted), apperrors.ErrExtensionNotAccepted},
		{"a value is missing", failingWith("prepare", apperrors.ErrMissingVariable), apperrors.ErrMissingVariable},
		{"the new version needs itself", failingWith("compare", apperrors.ErrInvalidManifest), apperrors.ErrInvalidManifest},
		{"the runtime can't be read", failingWith("runtime", assert.AnError), assert.AnError},
		{"the dependents can't be read", failingWith("dependents", assert.AnError), assert.AnError},
		{"the library can't be read", failingWith("exists", assert.AnError), assert.AnError},
		{"the row can't be read", failingWith("get stable", assert.AnError), assert.AnError},
		{
			"the other row can't be read",
			func(l *library) { l.rows[nightly], l.failing["get nightly"] = &domain.Arrow{}, assert.AnError },
			assert.AnError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := newLibrary(domain.ArrowStateReady)
			tt.spoil(l)

			got, err := l.admit(t.Context())

			require.ErrorIs(t, err, tt.want)
			assert.Equal(t, admission.Plan{}, got)
		})
	}
}

func failingWith(
	name string,
	reason error,
) func(
	l *library,
) {
	return func(l *library) { l.failing[name] = reason }
}
