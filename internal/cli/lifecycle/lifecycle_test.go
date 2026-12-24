package lifecycle_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apidto "github.com/rabbytesoftware/quiver.core/internal/api/v0/dto"
	"github.com/rabbytesoftware/quiver.core/internal/cli/lifecycle"
)

func rt(state string, active *apidto.RunRecordDTO, last *apidto.ReturnDTO) apidto.ArrowRuntimeDTO {
	return apidto.ArrowRuntimeDTO{
		Namespace:  "github.com/user/a",
		State:      state,
		ActiveRun:  active,
		LastReturn: last,
	}
}

func feed(events ...apidto.ArrowRuntimeDTO) <-chan apidto.ArrowRuntimeDTO {
	ch := make(chan apidto.ArrowRuntimeDTO, len(events))
	for _, e := range events {
		ch <- e
	}
	close(ch)
	return ch
}

// ─── MatchesMethod ───────────────────────────────────────────────────────────

func TestMatchesMethod_UnderscoreForm(t *testing.T) {
	assert.True(t, lifecycle.MatchesMethod("_install", "install"))
}

func TestMatchesMethod_RunAliasesExecute(t *testing.T) {
	assert.True(t, lifecycle.MatchesMethod("_execute", "run"))
}

func TestMatchesMethod_CustomExact(t *testing.T) {
	assert.True(t, lifecycle.MatchesMethod("backup", "backup"))
	assert.False(t, lifecycle.MatchesMethod("backup", "restore"))
}

// ─── Wait ────────────────────────────────────────────────────────────────────

func TestWait_ResolvesOnMatchingReturn(
	t *testing.T,
) {
	events := feed(
		rt("installing", &apidto.RunRecordDTO{Method: "_install"}, nil),
		rt("ready", nil, &apidto.ReturnDTO{Method: "_install", Outcome: "success"}),
	)

	res, err := lifecycle.Wait(context.Background(), events, "install", apidto.ArrowRuntimeDTO{}, nil)
	require.NoError(t, err)
	assert.Equal(t, "success", res.Outcome)
	assert.Equal(t, "ready", res.State)
}

func TestWait_FailedOutcome(
	t *testing.T,
) {
	failMsg := "fetch: 404"
	events := feed(
		rt("installing", &apidto.RunRecordDTO{Method: "_install"}, nil),
		rt("absent", nil, &apidto.ReturnDTO{
			Method:  "_install",
			Outcome: "failed",
			Steps:   []apidto.StepProgressDTO{{Index: 0, Status: "failed", Error: &failMsg, Type: "fetch"}},
		}),
	)

	res, err := lifecycle.Wait(context.Background(), events, "install", apidto.ArrowRuntimeDTO{}, nil)
	require.NoError(t, err)
	assert.Equal(t, "failed", res.Outcome)
	require.NotNil(t, res.FailedStep)
	assert.Equal(t, "fetch: 404", *res.FailedStep.Error)
}

func TestWait_IgnoresUnrelatedReturns(
	t *testing.T,
) {
	events := feed(
		rt("running", nil, &apidto.ReturnDTO{Method: "_install", Outcome: "success"}),
		rt("ready", nil, &apidto.ReturnDTO{Method: "_stop", Outcome: "success"}),
	)

	res, err := lifecycle.Wait(context.Background(), events, "stop", apidto.ArrowRuntimeDTO{}, nil)
	require.NoError(t, err)
	assert.Equal(t, "success", res.Outcome)
}

func TestWait_CallsObserverPerEvent(
	t *testing.T,
) {
	events := feed(
		rt("installing", &apidto.RunRecordDTO{Method: "_install"}, nil),
		rt("ready", nil, &apidto.ReturnDTO{Method: "_install", Outcome: "success"}),
	)
	seen := 0
	_, err := lifecycle.Wait(context.Background(), events, "install", apidto.ArrowRuntimeDTO{}, func(
		apidto.ArrowRuntimeDTO,
	) {
		seen++
	})
	require.NoError(t, err)
	assert.Equal(t, 2, seen)
}

func TestWait_ChannelClosedWithoutTerminalErrors(
	t *testing.T,
) {
	events := feed(rt("installing", &apidto.RunRecordDTO{Method: "_install"}, nil))

	_, err := lifecycle.Wait(context.Background(), events, "install", apidto.ArrowRuntimeDTO{}, nil)
	assert.Error(t, err)
}

func TestWait_ContextEnds_SaysSo(
	t *testing.T,
) {
	ch := make(chan apidto.ArrowRuntimeDTO)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := lifecycle.Wait(ctx, ch, "install", apidto.ArrowRuntimeDTO{}, nil)
	assert.ErrorIs(t, err, context.Canceled)
}

// ─── Wait: the previous run's return ─────────────────────────────────────────

func updateReturn(id, title string) *apidto.ReturnDTO {
	return &apidto.ReturnDTO{
		Method: "_update", Outcome: "success", ExecutionID: id,
		Steps: []apidto.StepProgressDTO{{Index: 0, Status: "completed", Title: title}},
	}
}

func TestWait_PreviousRunsReturn_IsNotThisRunsEnd(
	t *testing.T,
) {
	testCases := []struct {
		name      string
		previous  *apidto.ReturnDTO
		events    []apidto.ArrowRuntimeDTO
		wantState string
		wantTitle string
		wantErr   bool
	}{
		{
			name:     "replayed before this run ends",
			previous: updateReturn("e1", "previous"),
			events: []apidto.ArrowRuntimeDTO{
				rt("outdated", nil, updateReturn("e1", "previous")),
				rt("updating", &apidto.RunRecordDTO{Method: "_update"}, updateReturn("e1", "previous")),
				rt("ready", nil, updateReturn("e2", "current")),
			},
			wantState: "ready",
			wantTitle: "current",
		},
		{
			name:     "this run's return arrives without its begin",
			previous: updateReturn("e1", "previous"),
			events: []apidto.ArrowRuntimeDTO{
				rt("outdated", nil, updateReturn("e1", "previous")),
				rt("ready", nil, updateReturn("e2", "current")),
			},
			wantState: "ready",
			wantTitle: "current",
		},
		{
			name:     "only the previous return arrives",
			previous: updateReturn("e1", "previous"),
			events:   []apidto.ArrowRuntimeDTO{rt("outdated", nil, updateReturn("e1", "previous"))},
			wantErr:  true,
		},
		{
			name:     "previous return recorded before returns had ids",
			previous: updateReturn("", "previous"),
			events: []apidto.ArrowRuntimeDTO{
				rt("outdated", nil, updateReturn("", "previous")),
				rt("ready", nil, updateReturn("e2", "current")),
			},
			wantState: "ready",
			wantTitle: "current",
		},
		{
			name:     "a daemon recording no ids: this run's begin tells them apart",
			previous: updateReturn("", "previous"),
			events: []apidto.ArrowRuntimeDTO{
				rt("outdated", nil, updateReturn("", "previous")),
				rt("updating", &apidto.RunRecordDTO{Method: "_update"}, updateReturn("", "previous")),
				rt("ready", nil, updateReturn("", "current")),
			},
			wantState: "ready",
			wantTitle: "current",
		},
		{
			name:     "a daemon recording no ids and no begin seen",
			previous: updateReturn("", "previous"),
			events:   []apidto.ArrowRuntimeDTO{rt("ready", nil, updateReturn("", "current"))},
			wantErr:  true,
		},
		{
			name:     "another method's begin does not count as this run's",
			previous: updateReturn("", "previous"),
			events: []apidto.ArrowRuntimeDTO{
				rt("stopping", &apidto.RunRecordDTO{Method: "_stop"}, updateReturn("", "previous")),
				rt("outdated", nil, updateReturn("", "previous")),
			},
			wantErr: true,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			res, err := lifecycle.Wait(context.Background(), feed(tc.events...), "update", apidto.ArrowRuntimeDTO{LastReturn: tc.previous}, nil)

			assert.Equal(t, tc.wantErr, err != nil)
			assert.Equal(t, tc.wantState, res.State)
			assert.Equal(t, tc.wantTitle, titlesOf(res.Steps))
		})
	}
}

func TestResultOf_OnlyANewReturnOfTheMethodCounts(
	t *testing.T,
) {
	earlier, latest := updateReturn("exec-1", "earlier"), updateReturn("exec-2", "latest")
	running := &apidto.RunRecordDTO{Method: "_execute"}
	testCases := []struct {
		name    string
		runtime apidto.ArrowRuntimeDTO
		method  string
		want    lifecycle.Result
		ran     bool
	}{
		{"never ran", rt("ready", nil, nil), "update", lifecycle.Result{}, false},
		{"only the one before", rt("ready", nil, earlier), "update", lifecycle.Result{}, false},
		{"another method", rt("ready", nil, latest), "install", lifecycle.Result{}, false},
		{
			"a new one of an app that runs again", rt("running", running, latest), "update",
			lifecycle.Result{Outcome: latest.Outcome, State: "running", Steps: latest.Steps},
			true,
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, ran := lifecycle.ResultOf(tc.runtime, tc.method, apidto.ArrowRuntimeDTO{LastReturn: earlier})

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.ran, ran)
		})
	}
}

func titlesOf(
	steps []apidto.StepProgressDTO,
) string {
	titles := make([]string, len(steps))
	for i, step := range steps {
		titles[i] = step.Title
	}
	return strings.Join(titles, ", ")
}

func TestWait_MethodRunsBesideTheArrow_EndsWithItsOwnReturn(
	t *testing.T,
) {
	arrow := &apidto.RunRecordDTO{Method: "_execute"}
	older := &apidto.ReturnDTO{ExecutionID: "side-0", Method: "backup", Outcome: "success"}
	steps := []apidto.StepProgressDTO{{Status: "completed"}, {Index: 1, Status: "failed"}}
	events := feed(
		apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, LastSideReturn: older},
		apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, SideRun: &apidto.RunRecordDTO{Method: "backup"}, LastSideReturn: older},
		apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, LastSideReturn: &apidto.ReturnDTO{
			ExecutionID: "side-1", Method: "backup", Outcome: "failed", Steps: steps,
		}},
	)

	res, err := lifecycle.Wait(t.Context(), events, "backup", apidto.ArrowRuntimeDTO{LastSideReturn: older}, nil)

	require.NoError(t, err)
	assert.Equal(t, lifecycle.Result{Outcome: "failed", State: "running", Steps: steps, FailedStep: &steps[1]}, res)
}

func TestWait_StopDidNotEndTheArrow_IsAFailedStop(
	t *testing.T,
) {
	arrow := &apidto.RunRecordDTO{Method: "_execute"}
	why := "the program is still running"
	steps := []apidto.StepProgressDTO{{Status: "failed", Error: &why}}
	events := feed(
		apidto.ArrowRuntimeDTO{State: "stopping", ActiveRun: &apidto.RunRecordDTO{Method: "_stop"}},
		apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow, LastReturn: &apidto.ReturnDTO{
			ExecutionID: "stop-1", Method: "_stop", Outcome: "failed", Steps: steps,
		}},
	)

	res, err := lifecycle.Wait(t.Context(), events, "stop", apidto.ArrowRuntimeDTO{State: "running", ActiveRun: arrow}, nil)

	require.NoError(t, err)
	assert.Equal(t, lifecycle.Result{Outcome: "failed", State: "running", Steps: steps, FailedStep: &steps[0]}, res)
}

func TestRunOf_FindsTheRunOfTheMethod(
	t *testing.T,
) {
	arrow := &apidto.RunRecordDTO{Method: "_execute"}
	side := &apidto.RunRecordDTO{Method: "backup"}
	evt := apidto.ArrowRuntimeDTO{ActiveRun: arrow, SideRun: side}

	assert.Same(t, arrow, lifecycle.RunOf(evt, "run"))
	assert.Same(t, side, lifecycle.RunOf(evt, "backup"))
	assert.Nil(t, lifecycle.RunOf(evt, "stop"))
}

func TestStepTitle_NoTitle_HasAName(
	t *testing.T,
) {
	assert.Equal(t, "Copy", lifecycle.StepTitle(apidto.StepProgressDTO{Title: "Copy"}))
	assert.Equal(t, lifecycle.UntitledStep, lifecycle.StepTitle(apidto.StepProgressDTO{}))
}
