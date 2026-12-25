package lifecycle

import (
	"context"
	"errors"
	"time"

	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/admission"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/answer"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/bracket"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/commits"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/deps"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/dropping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/ending"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/entrance"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/hold"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/holding"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/jobrunner"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/keeping"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/leftover"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/parentturn"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/removal"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/retarget"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/rowremoval"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/service"
	"github.com/rabbytesoftware/quiver.core/internal/app/repositories/lifecycle/internal/settle"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/downloadjob"
)

func New(
	arrow Arrow,
	runtime Runtime,
	graph Graph,
	folders Folders,
	ports Ports,
	queue Queue,
	library dropping.Library,
	names dropping.Names,
	downloadsRoot string,
	own OwnRow,
) (repository Lifecycle, isFree func(
	ctx context.Context,
	job downloadjob.Job,
) (bool, error),
) {
	platform := domain.CurrentOS()
	turned := newTurnedRuntime(runtime)
	targets := bracket.NewTargets()
	inFlight := commits.New()
	held := holding.New(downloadsRoot)
	holds, needs := hold.New(), hold.NewNeeds()
	entered := entrance.New(holds, graph)
	guarded := &enteredRuntime{Runtime: turned, names: holds}
	withdrawing := &withdrawer{runtime: runtime, queue: queue, holding: held, needs: needs, inTurn: turned.inTurn}
	turns := parentturn.New(arrow, graph)
	accepting := admission.New(arrow, runtime, graph, turns, platform)
	keeps := keeping.New(keeping.Sources{
		Marker: arrow, States: runtime, Kinship: graph, Library: library, Rows: arrow, Table: graph, HasJob: withdrawing.hasJob,
	}, platform)
	leaving := removal.New(runtime, guarded, guarded, graph, keeps, turns, withdrawing.Withdraw, withdrawing.requireNotInstalling)
	drops := dropping.New(dropping.Sources{
		Library: library, Rows: arrow, Runtime: runtime, Names: names, Keeping: keeps, Removal: leaving, Queue: queue, Manifests: held,
	}, platform)
	settler := settle.New(arrow, runtime, targets, inFlight, held, drops)
	withdrawing.restore = settler.RestoreInterrupted
	services := service.New(arrow, guarded, graph)
	ends := &ending.Ending{Settler: settler}
	dependencies := deps.New(arrow, guarded, graph, targets.Open, entered, services, deps.Family{
		Placing: accepting, Keeping: keeps, Leaving: keeps, Removal: leaving, Dropping: drops,
	}, ends.OnUpdateEnded)
	stranding := admission.NewStranding(arrow, runtime, graph, platform)
	updater := bracket.NewUpdater(
		arrow, turned, graph, targets, settler, dependencies, services, stranding, held, queue, entered, drops, drops, drops,
	)
	switching := retarget.New(
		arrow, turned, folders, ports, graph, dependencies, keeps, stranding, drops, drops, held, queue, holds, needs, entered, settler.Settling,
	)
	ends.Switching = switching
	performers := map[downloadjob.Verb]jobrunner.Performer{
		downloadjob.VerbInstall: dependencies,
		downloadjob.VerbUpdate:  updater,
		downloadjob.VerbSwitch:  switching,
	}
	left := leftover.New(runtime, dependencies)
	jobs := jobrunner.New(queue, runtime, performers, held, turns, left.Lives, settlingRows(runtime, drops), afterwards)
	withdrawing.abandon, withdrawing.running, withdrawing.letGo = jobs.Abandon, left.Running, switching.LetGo
	connect(drops, turns, jobs)
	enqueuing := &enqueuer{
		arrow: arrow, queue: queue, answer: answer.New(queue, runtime, jobs.AwaitEnd), holding: held, deps: dependencies, updater: updater,
	}
	ordinary := &switcher{enqueuer: enqueuing, retarget: switching}
	return &lifecycle{
		ownSwitcher: &ownSwitcher{switcher: ordinary, own: own, runtime: runtime, names: holds},
		withdrawer:  withdrawing,
		Entrance:    entered,
		arrow:       arrow,
		runtime:     runtime,
		queue:       queue,
		names:       holds,
		keeping:     keeps,
		rows:        rowremoval.New(arrow, graph, runtime, keeps, entered, withdrawing.Withdraw),
		removal:     leaving,
		targets:     targets,
		commits:     inFlight,
		settler:     settler,
		deps:        dependencies,
		updater:     updater,
		advancer:    bracket.NewAdvancer(arrow, runtime, graph, targets),
		jobs:        jobs,
	}, turns.IsFree
}

func connect(
	drops *dropping.Dropping,
	turns *parentturn.ParentTurn,
	jobs jobrunner.JobRunner,
) {
	drops.OnArmed(jobs.Wake)
	turns.OnChange(drops.Rearm)
	turns.DroppedBy(drops.DroppedBy)
}

func settlingRows(
	runtime Runtime,
	drops *dropping.Dropping,
) func(
	ctx context.Context,
) (hasSettled bool, err error) {
	return func(ctx context.Context) (hasSettled bool, err error) {
		hasSettled, err = runtime.ResumeRecovery(ctx)
		return hasSettled, errors.Join(err, drops.Look(ctx))
	}
}

func afterwards(
	pause time.Duration,
	then func(),
) {
	time.AfterFunc(pause, then)
}
