package program_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/runtime/internal/program"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	wizardPkg "github.com/rabbytesoftware/quiver.core/internal/engine/wizard"
	"github.com/rabbytesoftware/quiver.core/internal/mocks"
)

type said struct {
	wizardPkg.Execution
	events chan wizardPkg.Event
}

func (s said) Events() <-chan wizardPkg.Event {
	return s.events
}

func endOf(
	run *domainRuntime.Execution,
	events ...wizardPkg.Event,
) ([]wizardPkg.RunRequest, error) {
	var asked []wizardPkg.RunRequest
	w := &mocks.Wizard{StartFn: func(_ context.Context, req wizardPkg.RunRequest) wizardPkg.Execution {
		asked = append(asked, req)
		exec := said{events: make(chan wizardPkg.Event, len(events))}
		for _, evt := range events {
			exec.events <- evt
		}
		close(exec.events)
		return exec
	}}
	err := program.End(context.Background(), w, domainRuntime.ArrowRuntime{Ref: "github.com/u/r@v1", Execution: run})
	return asked, err
}

func TestEnd_WithoutAProgram_AsksNothing(
	t *testing.T,
) {
	for name, run := range map[string]*domainRuntime.Execution{
		"no run":                nil,
		"a run without one":     {ID: "run"},
		"a stop of one without": {ID: "stop", PID: 7, Stopping: &domainRuntime.Execution{ID: "run"}},
	} {
		t.Run(name, func(
			t *testing.T,
		) {
			asked, err := endOf(run)

			assert.NoError(t, err)
			assert.Empty(t, asked)
		})
	}
}

func TestEnd_StopsTheRunThatHasTheProgram(
	t *testing.T,
) {
	run := domainRuntime.Execution{ID: "run", PID: 42, StartedAt: "1/1"}

	asked, err := endOf(&domainRuntime.Execution{ID: "stop", PID: 7, Stopping: &run})

	assert.NoError(t, err)
	assert.Len(t, asked, 1)
	assert.Equal(t, domain.MethodStop, asked[0].Method)
	assert.Equal(t, "run", asked[0].Stops)
	assert.Equal(t, 42, asked[0].PID)
	assert.Equal(t, "1/1", asked[0].StartedAt)
}

func TestEnd_SaysWhyTheProgramGoesOn(
	t *testing.T,
) {
	refused := errors.New("refused")
	failed := wizardPkg.Event{Kind: wizardPkg.EventKindStepFailed, Err: refused}
	still := wizardPkg.Event{Kind: wizardPkg.EventKindStillRunning}
	run := &domainRuntime.Execution{ID: "run", PID: 42}

	_, err := endOf(run, failed, still)
	assert.ErrorIs(t, err, refused)
	assert.ErrorContains(t, err, "42")

	_, err = endOf(run, still)
	assert.ErrorContains(t, err, "still runs")

	_, err = endOf(run, failed)
	assert.NoError(t, err, "a program that is already gone has ended")
}
