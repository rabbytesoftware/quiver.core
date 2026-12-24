package keepusage

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/diskusage"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
)

const ran = domain.Namespace("github.com/u/ran@stable")

var usage = diskusage.Usage{Bytes: 10, Files: 1, MeasuredAt: time.Date(2026, 12, 23, 14, 5, 0, 0, time.UTC)}

type record struct {
	ns    domain.Namespace
	usage diskusage.Usage
}

type catalog struct {
	measureErr error
	recordErr  error
	recorded   chan record
}

func (c *catalog) MeasureUsage(
	_ context.Context,
	_ domain.Namespace,
) (diskusage.Usage, error) {
	return usage, c.measureErr
}

func (c *catalog) RecordUsage(
	_ context.Context,
	ns domain.Namespace,
	usage diskusage.Usage,
) error {
	c.recorded <- record{ns: ns, usage: usage}
	return c.recordErr
}

func TestKeepUsage_StoresWhatTheRunLeft(
	t *testing.T,
) {
	cat := &catalog{recorded: make(chan record)}

	KeepUsage(cat)(context.Background(), domainRuntime.ArrowRuntime{Ref: ran, LastReturn: &domainRuntime.Return{
		Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess,
	}})

	assert.Equal(t, record{ns: ran, usage: usage}, <-cat.recorded)
}

func TestKeep_StoresOnlyWhatWasMeasured(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		measureErr error
		recordErr  error
		want       int
	}{
		{name: "measured", want: 1},
		{name: "not measured", measureErr: errors.New("measuring has stopped")},
		{name: "not stored", recordErr: errors.New("the store is closing"), want: 1},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			cat := &catalog{measureErr: tc.measureErr, recordErr: tc.recordErr, recorded: make(chan record, 1)}

			keep(context.Background(), cat, ran)

			assert.Len(t, cat.recorded, tc.want)
		})
	}
}

func TestChangedItsFolder(
	t *testing.T,
) {
	testCases := []struct {
		name string
		last *domainRuntime.Return
		want bool
	}{
		{name: "never ran"},
		{name: "an install", last: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeSuccess}, want: true},
		{name: "an update", last: &domainRuntime.Return{Method: domain.MethodUpdate, Outcome: domainRuntime.ExecutionOutcomeSuccess}, want: true},
		{name: "a failed install", last: &domainRuntime.Return{Method: domain.MethodInstall, Outcome: domainRuntime.ExecutionOutcomeFailed}},
		{name: "a cancelled update", last: &domainRuntime.Return{Method: domain.MethodUpdate, Outcome: domainRuntime.ExecutionOutcomeCancelled}},
		{name: "an uninstall", last: &domainRuntime.Return{Method: domain.MethodUninstall, Outcome: domainRuntime.ExecutionOutcomeSuccess}},
		{name: "a start", last: &domainRuntime.Return{Method: domain.MethodExecute, Outcome: domainRuntime.ExecutionOutcomeSuccess}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, changedItsFolder(tc.last))
		})
	}
}
