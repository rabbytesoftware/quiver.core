package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/app/models"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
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

type extensionRecord struct {
	Extensions

	joined  []domain.Namespace
	older   []error
	refusal error
}

func (r *extensionRecord) JoinParent(
	_ context.Context,
	ns domain.Namespace,
) error {
	r.joined = append(r.joined, ns)
	return r.refusal
}

func (r *extensionRecord) JoinWithOlder(
	_ context.Context,
	_ domain.Namespace,
	refusal error,
) error {
	r.older = append(r.older, refusal)
	return r.refusal
}

func extending(
	ns domain.Namespace,
) *domain.Arrow {
	return &domain.Arrow{Namespace: ns, Resolved: recordedAt, Extends: &domain.Extends{Arrow: "github.com/acme/server", Type: "map"}}
}

func (l *library) depsWith(
	record *extensionRecord,
) *deps {
	return New(l.arrow, l.runtime, l.graph, bracket.NewTargets(), nil, record, nil, nil).(*deps)
}

func TestOrders_ADependencyThatIsAnExtensionJoinsItsParent(
	t *testing.T,
) {
	added := unknownDep + "@stable"
	testCases := []struct {
		name       string
		change     func(l *library)
		refusal    error
		wantJoined []domain.Namespace
		wantErr    error
	}{
		{"none is one", func(*library) {}, nil, nil, nil},
		{"one with a row", func(l *library) {
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(ns), nil }
		}, nil, []domain.Namespace{knownDep}, nil},
		{"one without a row is added first", func(l *library) {
			l.arrow.ResolveManifestFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(added), nil }
			l.arrow.AddDependencyFn = func(context.Context, domain.Namespace) (domain.Namespace, error) { return added, nil }
		}, nil, []domain.Namespace{added}, nil},
		{"one its parent refuses", func(l *library) {
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(ns), nil }
		}, apperrors.ErrExtensionParentMissing, []domain.Namespace{knownDep}, apperrors.ErrExtensionParentMissing},
		{"one that cannot be added", func(l *library) {
			l.arrow.ResolveManifestFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) { return extending(added), nil }
			l.arrow.AddDependencyFn = func(context.Context, domain.Namespace) (domain.Namespace, error) { return "", assert.AnError }
		}, nil, nil, assert.AnError},
		{"one that cannot be read", func(l *library) {
			l.arrow.GetFn = func(context.Context, domain.Namespace) (*domain.Arrow, error) { return nil, assert.AnError }
		}, nil, nil, assert.AnError},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &extensionRecord{refusal: tc.refusal}
			tc.change(l)

			orders, err := l.depsWith(record).Orders(t.Context(), installJob())

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.wantErr == nil, len(orders) == 3)
			assert.Equal(t, tc.wantJoined, record.joined)
		})
	}
}
