package sequence

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/mocks"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/models"
	wizrt "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/runtime"
	"github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/shelf"
	wizstep "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step"
	stepexpose "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/expose"
)

const (
	works   domainstep.StepType = "works"
	fails   domainstep.StepType = "fails"
	unknown domainstep.StepType = "unknown"
)

var errStep = errors.New("the step failed")

type fakeShelf struct {
	shelf.Shelf
	app    string
	appErr error
}

func (s fakeShelf) AppEntry(
	context.Context,
	string,
) (string, error) {
	return s.app, s.appErr
}

func (s fakeShelf) Apply(
	context.Context,
	domain.Namespace,
	string,
	domain.Expose,
	domain.ArrowMedia,
) (shelf.Applied, error) {
	refused := shelf.Refusal{Kind: domain.ExposeKindCLI, Index: 1, Name: "taken"}
	return shelf.Applied{Refused: []shelf.Refusal{refused}}, nil
}

func newWalker(
	t *testing.T,
	sh shelf.Shelf,
) *walker {
	t.Helper()
	rt, err := wizrt.New()
	require.NoError(t, err)
	w := New(rt, sh, stepexpose.NewHandler(sh), fns.NewLine(), nil, 0).(*walker)
	w.dispatch[works] = func(context.Context, wizstep.Request, domainstep.Step) error { return nil }
	w.dispatch[fails] = func(context.Context, wizstep.Request, domainstep.Step) error { return errStep }
	return w
}

func a(
	kind domainstep.StepType,
	isFatal bool,
) domainstep.Step {
	return mocks.Step{TypeVal: kind, ExitOnFailureVal: isFatal}
}

func kindsOf(
	exec *models.ExecutionImpl,
) []models.EventKind {
	exec.Finish("")
	var kinds []models.EventKind
	for ev := range exec.Events() {
		kinds = append(kinds, ev.Kind)
	}
	return kinds
}

func TestRun_TakesTheStepsInTurn(
	t *testing.T,
) {
	const (
		started   = models.EventKindStepStarted
		completed = models.EventKindStepCompleted
		failed    = models.EventKindStepFailed
		ended     = models.EventKindEnded
	)
	entry := domainstep.NewExposeStep("cli", "tool", "tool")
	testCases := map[string]struct {
		steps []domainstep.Step
		want  domainRuntime.ExecutionOutcome
		kinds []models.EventKind
	}{
		"nothing to do":          {want: domainRuntime.ExecutionOutcomeSuccess, kinds: []models.EventKind{ended}},
		"each succeeds":          {steps: []domainstep.Step{a(works, true), a(works, true)}, want: domainRuntime.ExecutionOutcomeSuccess, kinds: []models.EventKind{started, completed, started, completed, ended}},
		"a failure that may be":  {steps: []domainstep.Step{a(fails, false), a(works, true)}, want: domainRuntime.ExecutionOutcomeSuccess, kinds: []models.EventKind{started, failed, started, completed, ended}},
		"a failure that ends it": {steps: []domainstep.Step{a(fails, true), a(works, true)}, want: domainRuntime.ExecutionOutcomeFailed, kinds: []models.EventKind{started, failed, ended}},
		"entries in one pass":    {steps: []domainstep.Step{entry, entry, a(works, true)}, want: domainRuntime.ExecutionOutcomeSuccess, kinds: []models.EventKind{started, completed, started, failed, started, completed, ended}},
	}
	for name, tc := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			exec := models.NewExecution()

			got := newWalker(t, fakeShelf{}).Run(context.Background(), models.RunRequest{Steps: tc.steps}, nil, exec)

			assert.Equal(t, tc.want, got)
			assert.Equal(t, tc.kinds, kindsOf(exec))
		})
	}
}

func TestRun_CancelledOrHalted_StartsNoFurtherStep(
	t *testing.T,
) {
	testCases := map[string]func(cancel context.CancelFunc, exec *models.ExecutionImpl){
		"cancelled": func(cancel context.CancelFunc, _ *models.ExecutionImpl) { cancel() },
		"halted":    func(_ context.CancelFunc, exec *models.ExecutionImpl) { exec.Halt() },
	}
	for name, end := range testCases {
		for _, stepErr := range []error{nil, errStep} {
			t.Run(name, func(
				t *testing.T,
			) {
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				exec, calls := models.NewExecution(), 0
				w := newWalker(t, fakeShelf{})
				w.dispatch[works] = func(context.Context, wizstep.Request, domainstep.Step) error {
					calls++
					end(cancel, exec)
					return stepErr
				}

				got := w.Run(ctx, models.RunRequest{Steps: []domainstep.Step{a(works, false), a(works, false)}}, nil, exec)

				assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, got)
				assert.Equal(t, 1, calls)
			})
		}
	}
}

func TestRun_CancelledDuringItsLastStep_IsNoSuccess(
	t *testing.T,
) {
	ctx, cancel := context.WithCancel(context.Background())
	w := newWalker(t, fakeShelf{})
	w.dispatch[works] = func(context.Context, wizstep.Request, domainstep.Step) error {
		cancel()
		return nil
	}

	got := w.Run(ctx, models.RunRequest{Steps: []domainstep.Step{a(works, true)}}, nil, models.NewExecution())

	assert.Equal(t, domainRuntime.ExecutionOutcomeCancelled, got)
}

func TestStep_WithoutAHandlerForIt_IsAnError(
	t *testing.T,
) {
	w := newWalker(t, fakeShelf{})

	require.ErrorIs(t, w.Step(context.Background(), models.RunRequest{}, a(unknown, true)), models.ErrUnknownStepType)
	assert.ErrorContains(t, w.Step(context.Background(), models.RunRequest{}, a(domainstep.StepTypeRun, true)), "step type mismatch")
}

func TestStep_ARunThatNamesTheApp_GetsIt(
	t *testing.T,
) {
	testCases := map[string]struct {
		shelf   fakeShelf
		command string
		want    map[string]string
		wantErr error
	}{
		"it is exposed":  {shelf: fakeShelf{app: "/apps/tool"}, command: "${ARROW_APP} --hidden", want: map[string]string{"PORT": "1", domain.VarArrowApp: "/apps/tool"}},
		"there is none":  {shelf: fakeShelf{appErr: shelf.ErrNoApp}, command: "${ARROW_APP}", wantErr: shelf.ErrNoApp},
		"it isn't named": {shelf: fakeShelf{appErr: shelf.ErrNoApp}, command: "tool", want: map[string]string{"PORT": "1"}},
	}
	for name, tc := range testCases {
		t.Run(name, func(
			t *testing.T,
		) {
			given := map[string]string{"PORT": "1"}
			var got map[string]string
			w := newWalker(t, tc.shelf)
			w.dispatch[domainstep.StepTypeRun] = func(_ context.Context, req wizstep.Request, _ domainstep.Step) error {
				got = req.Vars
				return nil
			}

			err := w.Step(context.Background(), models.RunRequest{Variables: given}, domainstep.NewRunStep("start", tc.command, false, "", true))

			require.ErrorIs(t, err, tc.wantErr)
			assert.Equal(t, tc.want, got)
			assert.Equal(t, map[string]string{"PORT": "1"}, given)
		})
	}
}
