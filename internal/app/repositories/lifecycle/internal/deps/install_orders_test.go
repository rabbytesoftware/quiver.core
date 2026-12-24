package deps

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	knownDep   = domain.Namespace("github.com/user/known@v1")
	readyDep   = domain.Namespace("github.com/user/ready@v1")
	unknownDep = domain.Namespace("github.com/user/unknown")
)

var (
	recordedAt     = domain.Resolved{Ref: "nightly-latest", Commit: "c1"}
	recordedTarget = domain.Available{Ref: "nightly-latest", Commit: "c1"}
)

type library struct {
	arrow   *mocks.MockArrow
	runtime *mocks.MockRuntime
	graph   *mocks.MockGraph
	states  map[domain.Namespace]domain.ArrowState
}

func newLibrary() *library {
	l := &library{states: map[domain.Namespace]domain.ArrowState{readyDep: domain.ArrowStateReady}}
	l.arrow = &mocks.MockArrow{
		ExistsFn: func(_ context.Context, ns domain.Namespace) (bool, error) { return ns != unknownDep, nil },
		GetFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns, Resolved: recordedAt}, nil
		},
		ResolveManifestFn: func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
			return &domain.Arrow{Namespace: ns + "@stable"}, nil
		},
	}
	l.runtime = &mocks.MockRuntime{
		GetStateFn: func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) { return l.states[ns], nil },
	}
	l.graph = &mocks.MockGraph{ResolveFn: func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: knownDep}, {Namespace: readyDep}, {Namespace: unknownDep}}, nil
	}}
	return l
}

func (l *library) deps() *deps {
	return newUC(l.arrow, l.runtime, l.graph).deps
}

func installJob() downloadjob.Job {
	return downloadjob.Job{
		ID: "job-1", Namespace: rollingRow, Verb: downloadjob.VerbInstall, Holding: "/held",
		Target: recordedTarget, Variables: map[string]string{"PORT": "1"},
	}
}

func TestOrders_EachMissingArrowInOrder_ThenTheArrowItself(
	t *testing.T,
) {
	l := newLibrary()
	order := func(ns domain.Namespace) domainRuntime.RunOrder {
		return domainRuntime.RunOrder{Namespace: ns, Method: domain.MethodInstall, JobID: "job-1", Holding: "/held"}
	}
	unknown, own := order(unknownDep+"@stable"), order(rollingRow)
	unknown.Manifest = &domain.Arrow{Namespace: unknownDep + "@stable"}
	own.Variables = map[string]string{"PORT": "1"}

	orders, err := l.deps().Orders(t.Context(), installJob())
	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.RunOrder{order(knownDep), unknown, own}, orders)

	l.states[rollingRow] = domain.ArrowStateReady
	orders, err = l.deps().Orders(t.Context(), installJob())
	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.RunOrder{order(knownDep), unknown}, orders)
}

func TestOrders_WhatAnotherJobIsInstalling_IsNotFetchedAgain(
	t *testing.T,
) {
	l := newLibrary()
	l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) {
		return models.Plan{{Namespace: knownDep}}, nil
	}
	l.states[knownDep] = domain.ArrowStateInstalling

	orders, err := l.deps().Orders(t.Context(), installJob())

	require.NoError(t, err)
	assert.Equal(t, []domainRuntime.RunOrder{orderFor(installJob(), rollingRow, installJob().Variables)}, orders)
	l.states[rollingRow] = domain.ArrowStateInstalling
	orders, err = l.deps().Orders(t.Context(), installJob())
	require.NoError(t, err)
	assert.Empty(t, orders)
}

func TestOrders_Unreadable(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		arrange func(l *library)
	}{
		{"the dependencies", func(l *library) {
			l.graph.ResolveFn = func(context.Context, domain.Namespace) (models.Plan, error) { return nil, assert.AnError }
		}},
		{"the library", func(l *library) {
			l.arrow.ExistsFn = func(context.Context, domain.Namespace) (bool, error) { return false, assert.AnError }
		}},
		{"the manifest of a dependency", func(l *library) {
			l.arrow.ResolveManifestFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
		}},
		{"the state of a dependency", func(l *library) { l.runtime.GetStateFn = failingFor(knownDep) }},
		{"the state of the arrow", func(l *library) { l.runtime.GetStateFn = failingFor(rollingRow) }},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLibrary()
			tc.arrange(l)

			orders, err := l.deps().Orders(t.Context(), installJob())

			require.ErrorIs(t, err, assert.AnError)
			assert.Empty(t, orders)
			require.ErrorIs(t, l.deps().Refresh(t.Context(), installJob()), assert.AnError)
		})
	}
}

func failingFor(
	unreadable domain.Namespace,
) func(context.Context, domain.Namespace) (domain.ArrowState, error) {
	return func(_ context.Context, ns domain.Namespace) (domain.ArrowState, error) {
		if ns == unreadable {
			return "", assert.AnError
		}
		return domain.ArrowStateAbsent, nil
	}
}

type kinRecord struct {
	stands  bool
	release domain.Arrow
	refusal error
	joinErr error
	calls   []string
	marked  []domain.Namespace
	markErr error
	needed  bool
}

func (r *kinRecord) Choose(
	context.Context,
	domain.Namespace,
) (release domain.Arrow, parent domain.Namespace, err error) {
	r.calls = append(r.calls, "choose")
	return r.release, "github.com/acme/server@stable", r.refusal
}

func (r *kinRecord) Stands(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return r.stands, nil
}

func (r *kinRecord) Join(
	context.Context,
	domain.Namespace,
	domain.Namespace,
) (undo func(ctx context.Context) error, err error) {
	r.calls = append(r.calls, "join")
	return func(context.Context) error {
		r.calls = append(r.calls, "undo")
		return nil
	}, r.joinErr
}

func (r *kinRecord) Leave(
	context.Context,
	domain.Namespace,
) error {
	r.calls = append(r.calls, "leave")
	return nil
}

func (r *kinRecord) MarkParent(
	_ context.Context,
	extension domain.Namespace,
) error {
	r.marked = append(r.marked, extension)
	return r.markErr
}

func (r *kinRecord) NeedsParent(
	context.Context,
	domain.Namespace,
) (bool, error) {
	return r.needed, r.refusal
}

func extending(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{Namespace: ns, Resolved: recordedAt, Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}
}

func (l *library) depsWith(
	record *kinRecord,
) *deps {
	d := l.deps()
	d.family.Choosing, d.family.Joining, d.family.Keeping = record, record, record
	d.installPlanner.family = d.family
	return d
}

func TestOrders_ADependencyThatIsAnExtensionIsRefused(
	t *testing.T,
) {
	missing := apperrors.NewAffectedArrows(apperrors.ErrExtensionParentMissing, []domain.Namespace{"github.com/acme/server"})
	testCases := []struct {
		name   string
		change func(l *library)
		want   error
	}{
		{"none is one", func(*library) {}, nil},
		{"one with a row", func(l *library) {
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(ns), nil }
		}, missing},
		{"one without a row", func(l *library) {
			l.arrow.ResolveManifestFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(ns), nil }
		}, missing},
		{"one that is installed", func(l *library) {
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(ns), nil }
			l.states[knownDep] = domain.ArrowStateReady
		}, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &kinRecord{}
			tc.change(l)

			_, err := l.depsWith(record).Orders(t.Context(), installJob())

			assert.Equal(t, tc.want == nil, err == nil)
			assert.ErrorIs(t, err, errors.Unwrap(tc.want))
			assert.Empty(t, record.calls)
		})
	}
}

func TestOrders_ADependencyThatCannotBeReadIsAnError(
	t *testing.T,
) {
	l := newLibrary()
	l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }

	_, err := l.deps().Orders(t.Context(), installJob())

	assert.ErrorIs(t, err, assert.AnError)
}
