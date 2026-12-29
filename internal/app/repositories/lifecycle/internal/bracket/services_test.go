package bracket

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const (
	consumer = domain.Namespace("github.com/acme/shop@stable")
	database = domain.Namespace("github.com/acme/database@v2")
)

func withService(
	log *[]string,
) *harness {
	record := func(verb string, ns domain.Namespace) error {
		*log = append(*log, verb+" "+ns.String())
		return nil
	}
	rt := &mocks.MockRuntime{
		GetRuntimeFn: func(_ context.Context, ns domain.Namespace) (*domainRuntime.ArrowRuntime, error) {
			return &domainRuntime.ArrowRuntime{Ref: ns, State: domain.ArrowStateReady}, nil
		},
		BeginServiceFn: func(_ context.Context, ns domain.Namespace) error { return record("service", ns) },
		BeginExecutionFn: func(_ context.Context, ns domain.Namespace, method string, _ map[string]string) error {
			return record(method, ns)
		},
		BeginStopFn:   func(_ context.Context, ns domain.Namespace) error { return record("stop", ns) },
		ForgetFn:      func(_ context.Context, ns domain.Namespace) error { return record("forget", ns) },
		ServiceRunsFn: func(context.Context) ([]domain.Namespace, error) { return []domain.Namespace{database}, nil },
	}
	g := &mocks.MockGraph{ServicesFn: func(_ context.Context, ns domain.Namespace) ([]domain.Namespace, error) {
		return map[domain.Namespace][]domain.Namespace{consumer: {database}}[ns], nil
	}}
	return newUC(&mocks.MockArrow{}, rt, g)
}

func TestUpdater_Execute_OnlyAStartTakesItsServicesAlong(
	t *testing.T,
) {
	testCases := []struct {
		method string
		want   []string
	}{
		{method: domain.MethodExecute, want: []string{"service " + database.String(), "_execute " + consumer.String(), "stop " + database.String()}},
		{method: "backup", want: []string{"backup " + consumer.String()}},
	}
	for _, tc := range testCases {
		t.Run(tc.method, func(t *testing.T) {
			var log []string

			require.NoError(t, withService(&log).Execute(t.Context(), consumer, tc.method, nil))

			assert.Equal(t, tc.want, log)
		})
	}
}

func TestUpdater_Reset_StopsTheServicesOfTheRun(
	t *testing.T,
) {
	var log []string

	require.NoError(t, withService(&log).Reset(t.Context(), consumer))

	assert.Equal(t, []string{"forget " + consumer.String(), "stop " + database.String()}, log)
}
