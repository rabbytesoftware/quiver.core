package deps

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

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
	d := l.deps()
	d.joining.extensions, d.installPlanner.extensions = record, record
	return d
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

func TestJoin_ARowThatIsNotWaitingIsLeftAlone(
	t *testing.T,
) {
	l, record := newLibrary(), &extensionRecord{}
	l.states[knownDep] = domain.ArrowStateInstalling
	d := l.depsWith(record)

	order, err := d.joining.joined(t.Context(), knownDep, domainRuntime.RunOrder{Namespace: knownDep})
	require.NoError(t, err)
	require.NoError(t, d.joining.join(t.Context(), knownDep))

	assert.Equal(t, domainRuntime.RunOrder{Namespace: knownDep}, order)
	assert.Empty(t, record.joined)
}

func TestPlanInstall_ANewestReleaseItsParentRefuses(
	t *testing.T,
) {
	refusal := apperrors.NewExtensionNotAccepted(rollingRow, nil)
	testCases := []struct {
		name string
		want error
	}{
		{"an older one fits", nil},
		{"none fits", refusal},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			l, record := newLibrary(), &extensionRecord{refusal: tc.want}
			ahead := &domain.Available{Ref: "v2", Commit: "c2"}
			l.arrow.GetFn = func(_ context.Context, ns domain.Namespace) (*domain.Arrow, error) {
				return &domain.Arrow{Namespace: ns, Resolved: recordedAt, Available: ahead}, nil
			}
			l.arrow.CheckAvailableFn = func(context.Context, domain.Namespace) (*domain.Available, error) { return ahead, nil }
			l.arrow.AdvanceFn = func(context.Context, domain.Namespace, domain.Available) error { return refusal }

			_, needed, err := l.depsWith(record).PlanInstall(t.Context(), rollingRow, nil)

			assert.Equal(t, tc.want == nil, needed)
			assert.ErrorIs(t, err, tc.want)
			require.Len(t, record.older, 1)
			assert.ErrorIs(t, record.older[0], refusal)
		})
	}
}
