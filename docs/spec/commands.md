# Quiver — Command Catalog

## Overview

Commands are the only way state changes in this system. Each command is a pure struct that satisfies the Asynx `Command[T]` contract. The contract is purely behavioural — every command must:

- Identify the aggregate it targets (`AggregateID`).
- Validate the current aggregate snapshot against the command's intent (`Validate`). Validation must be a pure function of the input plus the current state — no I/O, no side effects, no cross-aggregate reads.
- Produce the next aggregate value (`EmitEvent`). The function must also be pure, returning a fresh value rather than mutating in place.
- Declare its event name (`EventName`) and whether the projection should write a snapshot afterwards (`ShouldSnapshot`).

All real work — git fetch, manifest parse, dependency resolution, port allocation, process launch, variable resolution, vault writes — happens in the app layer (services, use cases, reactions) before `asynx.Send()`. Commands are inert records of intent; the event log is the source of truth, and projections read events back to populate query stores.

Aggregate removal does not always require a command. The Asynx kernel exposes a `Forget(aggregateID)` operation that emits a tombstone via the projection's `OnForget` hook. Both `arrow.Remove` and `collection.Unfollow` flow through `Forget`, not through dedicated commands. Commands therefore cover state transitions inside the lifetime of the aggregate; removal is a separate kernel-level mechanism that fires `OnForget` subscribers for downstream cleanup.

### Naming Convention

Event names use dot notation: `aggregate.action`. Several runtime commands share an event family — for example, every `Begin*` command emits a `runtime.begun.<namespace>` event so subscribers can listen with one regex. Commands that target a single aggregate instance suffix the namespace string to the event name (`arrow.added.github.com/org/repo@v1.0.0`), enabling per-instance `Listen` semantics. Aggregate-wide subscribers use wildcard topics (`arrow.added.*`).

| Pattern | Example |
|---|---|
| Aggregate-wide subscribe | `arrow.added.*`, `runtime.begun.*` |
| Per-instance subscribe | `runtime.ended.github.com/org/repo@v1.0.0` |
| Cross-aggregate subscribe (collection / port) | `collection.followed`, `port.Allocated` |

### Snapshot Policy

`ShouldSnapshot()` controls whether Asynx writes a snapshot row after applying the event. Snapshots speed up replay by giving projections a fast-forward starting point. The current policy is:

- **Snapshot on every command.** `ShouldSnapshot()` returns `true` unconditionally. Under asynx v1 a snapshot is one row upserted per aggregate (O(1) read, constant storage), so there is no cost tier left to optimise for — high-frequency commands such as step advances, PID records and port allocations snapshot too (see AGENTS.md §4.3).
The command flow is shown below; the `ShouldSnapshot` branch always takes `yes` today.

```mermaid
flowchart LR
    A[App layer: parse, resolve, prepare] --> B[Build command struct]
    B --> C[asynx.Send command]
    C --> D{Validate against current aggregate}
    D -- error --> E[Return ErrValidation to caller]
    D -- ok --> F[EmitEvent returns next aggregate]
    F --> G[Append event to event store]
    G --> H{ShouldSnapshot}
    H -- yes --> I[Write snapshot row]
    H -- no --> J[Skip snapshot]
    I --> K[Publish event on bus]
    J --> K
    K --> L[Projections, reactions, hub broadcasts]
```

---

## Arrow Commands

`Arrow` is the catalog aggregate. It carries the parsed manifest fields (meta, variables, netbridge ports, target binaries, readme), installation flags (`UserInstalled`, `InstalledAt`, `LastUsedAt`), and version state: the stored `SelectorKind`, what is installed (`Resolved{Ref, Commit, Fingerprint}`), what is ahead (`Available`, nil when current) and whether an app was placed (`AppPlaced`, nil when not known). Arrows have no execution state — that lives on `ArrowRuntime`. The aggregate identity is the namespace string `host.tld/org/repo@selector`; the selector never changes for the life of the aggregate, so an update is an in-place `AdvanceArrow`, never a new aggregate. See [manifests/v0/versioning.md](manifests/v0/versioning.md).

Removal is performed via `axArrow.Forget(namespace)`, not a dedicated command. The repository checks `Exists` first and returns `ErrNotFound` if the aggregate is unknown. Forget triggers `OnArrowRemoved` reactions: graph dependency cleanup, runtime forget, and vault work-dir deletion.

| Command | Event Name | Snapshot | Validates | Aggregate Identity |
|---|---|---|---|---|
| `AddArrow` | `arrow.added.<ns>` | yes | `current == nil` (aggregate must not exist) | namespace |
| `Retarget` | `arrow.retargeted.<new ns>` | yes | `current == nil` (the new version has no row yet) | the new version's namespace |
| `SetUserInstalled` | `arrow.user_installed.<ns>` | yes | `current != nil` | namespace |
| `MarkDropped` | `arrow.dropped.<ns>` | yes | `current != nil` | namespace |
| `MarkNeeded` | `arrow.needed.<ns>` | yes | `current != nil` | namespace |
| `MarkInstalled` | `arrow.installed.<ns>` | yes | `current != nil` | namespace |
| `MarkUninstalled` | `arrow.uninstalled.<ns>` | yes | `current != nil` | namespace |
| `MarkLastUsed` | `arrow.last_used.<ns>` | yes | `current != nil` | namespace |
| `RecordAvailable` | `arrow.available_checked.<ns>` | yes | `current != nil` and `current.Resolved` equals the `Resolved` the answer was judged against | namespace |
| `RecordStars` | `arrow.stars_checked.<ns>` | yes | `current != nil` and the stars were not asked for later than by this one | namespace |
| `RecordUsage` | `arrow.measured.<ns>` | yes | `current != nil`, installed, with another number of bytes or files than this one, not measured later than this | namespace |
| `RecordApp` | `arrow.app_recorded.<ns>` | yes | `current != nil` | namespace |
| `RefreshManifest` | `arrow.manifest_refreshed.<ns>` | yes | `current != nil` | namespace |
| `AdvanceArrow` | `arrow.advanced.<ns>` | yes | `current != nil` | namespace |

### `AddArrow` (`arrow.added`)

Triggered when the app layer has resolved the selector against the remote, fetched the manifest at the target commit, and parsed it into the domain model — or, for an adoption, parsed manifest bytes it already holds. The command writes a fresh `Arrow` aggregate carrying meta, variables, netbridge port definitions, the per-OS targets map, what it extends, the types of extension it accepts, the readme, the user-install flag, the `SelectorKind`, the initial `Resolved`, and the stars already known with the time they were checked (another row of the repository has them, or a search found them). It rejects re-adding an existing aggregate; if the aggregate already exists the repository instead emits `SetUserInstalled` so a transitive dependency that the user later requests directly is promoted in place.

### `MarkDropped` / `MarkNeeded` (`arrow.dropped`, `arrow.needed`)

Set and end `Dropped`, which says that an update dropped this dependency, or brought it and isn't recorded yet, and that it may go when nothing needs it ([usecases.md](usecases.md), "The turn of a parent"). The first is sent by the update, the second when something turns out to need the row, or when an installed arrow that names it is added, advanced or stamped as installed (`arrow/internal/cataloguing/dropping.go`). `MarkInstalled` sets `Brought` on a row that is marked already, which tells what an update brought from what it dropped. A row with `UserInstalled` is never marked, and `SetUserInstalled` and `MarkUninstalled` end the mark too.

### `Retarget` (`arrow.retargeted`)

Writes the row of another version of an arrow that is already in the library. `Arrow.Retarget(from, to, release)` sends it as the step of a switch that comes after the folder was given to the new name ([vault.md §7.2](vault.md)). The old row stays until the repository's `Remove`, so at every moment one of the two is there.

| On the new row | From |
|---|---|
| Manifest fields | `release.Manifest`, the bytes the switch was accepted with. They become the vault's copy too, under `release.Filename` |
| `Resolved` | `release.Target`, the release the switch was asked for, even when the selector stands at another one by now |
| `SelectorKind` | `release.SelectorKind`, classified when the switch was accepted |
| `UserInstalled`, `InstalledAt`, `LastUsedAt` | The old row |
| `Stars`, `StarsCheckedAt` | The old row: both versions are of one repository |
| `Usage` | The old row, until the folder is measured again after the last move |
| `Available` | Nil: nothing newer was looked for |
| `SwitchedFrom` | The old row's namespace |

A `models.Release` holds all that is needed from the host, so whoever runs the switch reads it before the folder is given away and keeps it. Nothing after that needs a network.

Asking again for a switch that already wrote its row changes nothing and succeeds, also once the old row is gone: `SwitchedFrom` and `Resolved` say it is the same one. Any other row under the new name is `ErrAlreadyExists`. A target without a commit, the same version, another repository, or a commit selector in capitals is `ErrInvalidNamespace`; a manifest that can't be read, or without a file name, is `ErrInvalidManifest`; an old row that isn't there is `ErrNotFound`. A new field of `domain.Arrow` has to be given a row in this table, and a test fails until it is.

### `ForgetSwitch` (`arrow.switch_forgotten`)

Clears `SwitchedFrom`. Before a row is written under a name, and when the arrow that has it already is added or installed again, every row that was switched away from that name forgets it (`advance.ReleaseName`): the name belongs to a new arrow from then on. So `SwitchedFrom` names a row that is in the library only while a switch between the two isn't finished, and the next start can finish it ([usecases.md §8.2](usecases.md)).

### `SetUserInstalled` (`arrow.user_installed`)

Promotes an existing arrow to user-installed status without mutating any other field. Used when a user explicitly adds an arrow that was previously pulled in only as a transitive dependency, and when an adoption lands on such a row. Validation requires the aggregate to exist.

### `MarkInstalled` / `MarkUninstalled` (`arrow.installed` / `arrow.uninstalled`)

<<<<<<< HEAD
Stamp and clear `InstalledAt`. Neither names a version: which version is on disk is `Resolved`. Fired from the post-execution hook after a successful `_install` or `_uninstall` run. Validation only requires the aggregate to exist; the lifecycle layer is responsible for ordering. An uninstall also forgets `Usage`, since there is nothing left to measure, and `AppPlaced`, since nothing is placed any more. It leaves everything else: `UserInstalled` records the wish to keep the arrow in the catalog, which an uninstall doesn't take back.
=======
Stamp and clear `InstalledAt`. (An adoption stamps it itself, with the `InstalledAt` of its `AddArrow` or `AdvanceArrow`.) Neither names a version: which version is on disk is `Resolved`. Fired from the post-execution hook after a successful `_install` or `_uninstall` run. Validation only requires the aggregate to exist; the lifecycle layer is responsible for ordering. An uninstall also forgets `Usage`, since there is nothing left to measure. It leaves everything else: `UserInstalled` records the wish to keep the arrow in the catalog, which an uninstall doesn't take back.
>>>>>>> 0bde1c23

### `MarkLastUsed` (`arrow.last_used`)

Stamps `LastUsedAt` after an `_execute` run completes successfully.

### `RecordAvailable` (`arrow.available_checked`)

Records what a version check found ahead of the row (`Available`), or clears it (nil) when the row is current. The command carries the `Resolved` the check judged against, and validation refuses it when the row has moved since — an update committed between the check and the write — so an answer about a version the row has already left is never recorded. The repository re-reads and re-judges a refused write a bounded number of times, and never sends one when the answer is unchanged.

### `RecordStars` (`arrow.stars_checked`)

Records what a version check learned of the stars (`Stars`) and when (`StarsCheckedAt`). One is sent for each row of the repository, so every version shows the same number. A check that got no answer sends the old number with its own time, which is what keeps a host that refuses from being asked again the same day. Validation refuses an answer older than the one the row has.

### `RecordUsage` (`arrow.measured`)

Records how much space the arrow's own folder takes (`Usage`: bytes, files, and when they were counted). Sent after an install or an update that ended well. Validation refuses three things, and a refusal is not an error for the sender:

- A number that didn't change. Measuring the same folder twice is one event.
- A number whose count began before the one the row has.
- A number for a row that isn't installed: the arrow may have been uninstalled while its folder was being counted.

Every other command keeps the number, except `MarkUninstalled`.

### `RecordApp` (`arrow.app_recorded`)

Records whether the arrow has an app that can be started (`AppPlaced`), or that it isn't known (nil). Sent while a run ends, before the run's own end, and only when the answer changed. The wizard is asked (`HasApp`), and it looks for the app the way a start does:

| The run | The app is there | It isn't |
|---|---|---|
| An install or update that succeeded | true | false |
| An update or uninstall that failed, was cancelled, or was cut off by the end of Core | as it was; true if it was false | false |
| An install that failed, was cancelled, or was cut off by the end of Core | true | not known, nothing is installed |
| A start that failed because it found no app | | false |

What was cut off is recorded when Core starts again, before the row leaves its state. A run whose steps had all ended counts as one that succeeded. An uninstall of a dependency that was cut off is stamped as uninstalled afterwards, so nothing is known of its app.

### `RefreshManifest` (`arrow.manifest_refreshed`)

Replaces meta, variables, netbridge port definitions, per-OS targets, what it extends, the types of extension it accepts and the readme in place, leaving `Resolved`, `Available` and every installation flag untouched. Sent by the update bracket to stage the target manifest before `BeginUpdate` (so the target's own `update:` steps run), and by an adoption whose manifest changed while its `Resolved` did not.

### `AdvanceArrow` (`arrow.advanced`)

Moves the row to a new version in place: replaces the manifest fields with the manifest at the target commit, sets `Resolved` to the target, and clears `Available`. With `KeepNewerAvailable`, which an update and a catalog advance send, `Available` is cleared only when it names what was just installed, so a release found while the update ran is kept; an adoption declares state nobody judged and always clears it. Identity, runtime aggregate and workdir are untouched. Sent when an update's steps succeeded and the target is confirmed unmoved, when `PATCH /v0/arrow/{ns}` advances a row nothing is installed from, and when an adoption records a different `Resolved`. The vault manifest cache for the identity is replaced before the command is sent.

---

## ArrowRuntime Commands

`ArrowRuntime` carries the live execution context for an Arrow: the current `State` (one of `absent`, `installing`, `ready`, `running`, `stopping`, `detached`, `uninstalling`, `updating`, `outdated`, `draining`, `removed`), an optional `Execution` block (method name, step progress array, variables, the process of the step that runs, work directory), the most recent `LastReturn` (method, outcome, completed steps, variables snapshot), the arrow's own `Process`, an optional `SideRun` beside the arrow with its `LastSideReturn`, and an optional `PendingDepSync`: the dependencies an update touches, until it is settled (see [below](#carrying-pendingdepsync)).

Lifecycle methods are constants in the `domain` package: `MethodInstall`, `MethodUninstall`, `MethodUpdate`, `MethodStop`, plus the user-supplied method name passed to `BeginExecution`. Each `Begin*` command produces the event `runtime.begun.<ns>` so subscribers can observe execution start uniformly regardless of method.

Every command builds the next row from the current one (`carried`), so the run beside the arrow and the arrow's process stay on it.

| Command | Event Name | Snapshot | Validates |
|---|---|---|---|
| `BeginInstall` | `runtime.begun.<ns>` | yes | `current == nil` OR `Execution == nil` AND state is `absent`/`removed` |
| `BeginUninstall` | `runtime.begun.<ns>` | yes | state is `ready` or `outdated`, `Execution == nil`, no `SideRun` |
| `InheritState` | `runtime.inherited.<new ns>` | yes | the old row is installed and at rest; the new name has nothing installed |
| `BeginExecution` | `runtime.begun.<ns>` | yes | `Execution == nil`; state matches `AvailableIn` (default `ready` when empty); for a custom method, no `SideRun` |
| `stop.Begin` | `runtime.begun.<ns>` | yes | state is `running` or `detached`; not already stopping |
| `BeginUpdate` | `runtime.begun.<ns>` | yes | state is `outdated` or `ready`, no `SideRun` |
| `EndExecution` | `runtime.ended.<ns>` | yes | `Execution` is the run it names |
| `stop.EndRun` | `runtime.stopped.<ns>` | yes | a stop holds the row, and the run it names is the one being stopped |
| `stop.TakeBack` | `runtime.recovered.<ns>` | yes | state is `stopping`, with an `Execution` and a `Process` |
| `AdvanceStep` | `runtime.step_advanced.<ns>` | yes | the run it names is the row's, or the one being stopped |
| `RestartExecution` | `runtime.step_advanced.<ns>` | yes | `Execution != nil` and its id is the current one |
| `RecordPID` | `runtime.pid_recorded.<ns>` | yes | the run it names is the row's, or the one being stopped |
| `RecordDetached` | `runtime.detached.<ns>` | yes | current state has a transition to `detached` |
| `AdoptProcess` | `runtime.begun.<ns>` | yes | the arrow is at rest: `ready`, `detached`, or `outdated` without a `PendingDepSync` |
| `side.Begin` | `runtime.side_begun.<ns>` | yes | state is `running`, no `SideRun`, and none of its steps opens an interface |
| `side.Advance` | `runtime.side_advanced.<ns>` | yes | `SideRun` is the run it names |
| `side.End` | `runtime.side_ended.<ns>` | yes | `SideRun` is the run it names |
| `RecoverInterrupted` | `runtime.recovered.<ns>` | yes | current state is transient (`installing`, `uninstalling`, `updating`, `running`, `stopping`, `draining`) |
| `MarkOutdated` | `runtime.outdated.<ns>` | yes | aggregate absent OR state is `ready` or `outdated` |
| `badge.Clear` | `runtime.outdated_cleared.<ns>` | yes | state is `outdated`, `Execution == nil`, no dependency left to install |
| `needs.Settle` | `runtime.deps_settled.<ns>` | yes | the aggregate exists |
| `needs.Take` | `runtime.needs_taken.<ns>` | yes | `NeedsLeft` is set |
| `RecordUnended` | `runtime.unended_recorded.<ns>` | yes | the row exists |

### `BeginInstall` (`runtime.begun`)

`BeginInstall` and `BeginUpdate` carry the id and the holding folder of the download job they belong to; `EndExecution` keeps the id on `LastReturn` and the whole return on `LastJobReturn`, which is how a restart knows whether a job's run ended.

Starts the install lifecycle. Sent by the lifecycle repository after the assembler resolved variables, expanded steps from the manifest, and produced a work directory. Validation accepts a fresh aggregate (first install) or an existing one whose state is `absent` or `removed` and which has no in-flight execution. The emitted aggregate sets `State = installing` and seeds `Execution` with method `_install`, the pre-resolved steps marked `pending`, the variable map, and the work directory.

### `BeginUninstall` (`runtime.begun`)

Starts the uninstall lifecycle. Validation requires `State == ready` and no in-flight execution. The emitted aggregate sets `State = uninstalling`, replaces `Execution` with the uninstall method block, and preserves `LastReturn` from the prior run for diagnostic continuity.

### `BeginExecution` (`runtime.begun`)

Starts a custom or built-in `_execute`-style method from `ready` (or another whitelist supplied via the `AvailableIn` field). Validation rejects nil aggregates and any in-flight execution. When `AvailableIn` is empty the only allowed source state is `ready`; otherwise the current state must appear in the list — the use case layer populates `AvailableIn` from `method.AvailableIn` in the manifest. The emitted aggregate sets `State = running` and seeds `Execution` with the requested method.

It also records `Ports`, the names of the ports this run opens, and `Service`, which is true only when Quiver started the arrow because another one needs it (`runtime.BeginService`). A stop replaces the execution but carries both along: its ports stay open until the arrow has stopped, and the stop of a service is still the stop of a service.

### `stop.Begin` (`runtime.begun`)

Signals intent to halt a running or detached arrow. Validation requires `State == running` or `State == detached` and forbids re-entry while a stop is already in progress. The emitted aggregate sets `State = stopping`, and replaces `Execution` with the `_stop` method block, which carries the run it ends in `Stops`. It has the stop's own variables, or those of the run it stops when the stop has none, as one without steps does. `StepsSkipped` says that the arrow has stop steps and they couldn't be run ([vault.md §7](vault.md)); the program is asked to quit instead, as one without stop steps is. A method that runs beside the arrow is left to finish or fail. The repository tries the send up to five times on `ErrPipelineFailed`, then surfaces `ErrStateViolation`. The only conflict comes from a second process writing to the same store; any other pipeline failure is retried too. The running execution's own `AdvanceStep`/`RecordPID` never conflict with it, because Asynx runs the commands of an aggregate one at a time.

### `BeginUpdate` (`runtime.begun`)

Starts the update lifecycle. Validation requires `State == outdated` or `State == ready` (an opportunistic update is allowed even before `MarkOutdated` fires). The emitted aggregate sets `State = updating`, seeds `Execution` with the `_update` method block, preserves `LastReturn`, and moves every name in `PendingDepSync` but the kept ones to `RemovedDeps`: what had to be installed is, and all of them are looked at once the update is settled.

### `EndExecution` (`runtime.ended`)

Terminates whatever execution is in progress and records its outcome (`success`, `failed`, `cancelled`, or `unknown` when Core couldn't see how the process ended). Validation requires `Execution != nil`. The emitted aggregate clears `Execution`, packs the just-finished method, outcome, steps, whether they were skipped, and variable snapshot into `LastReturn`, and chooses the next state via a method-and-outcome lookup: install success → `ready`, install non-success → `absent`, uninstall success → `absent`, uninstall non-success → `ready`, all other methods → `ready`. When an `_update` succeeded, every name in `PendingDepSync` moves to `KeptDeps` in the same event: the files on disk are the target's from then on. A `_stop` that didn't end the program carries what still runs in `Left`: the row is then `running` again with the run that was being stopped, and `LastReturn` is the failed stop.

### `AdvanceStep` (`runtime.step_advanced`)

Records that one step inside the active execution changed status (`pending → running`, `running → completed`, `running → failed`). Carries an optional error string and the last lines of its output for a failed `run` step, and an optional note for completed ones. Fires many times per execution; this is the real-time progress feed for the WebSocket hub. It snapshots like every command: a snapshot is one upserted row, so frequency costs nothing.

### `RestartExecution` (`runtime.step_advanced`)

Replaces the active execution's steps with fresh ones, all `pending`, and clears its PID; the execution's id, method, variables, work directory, `Ports` and `Service`, the state and `LastReturn` stay. Sent by the drain goroutine when an install or update failed on a checksum mismatch and the manifest, refreshed from its host, produced different steps (see [usecases.md](./usecases.md#drain-goroutine--wizard--asynx-bridge)). It carries the `runtime.step_advanced` event name so the step-progress subscribers, and through them the WebSocket hub, republish the reset snapshot. A stale execution id is rejected with `ErrExecutionSuperseded`, like every other progress command.

### `RecordPID` (`runtime.pid_recorded`)

Records the identity of a process the wizard launched, on the run it names. When the run is the arrow's own it is also the arrow's `Process`; a program that a stop step starts changes only the run. `AdvanceStep` takes it away when that step is over.

### `stop.EndRun` (`runtime.stopped`)

The run that a stop ends is over. It is marked so inside the `_stop` (`Stops.IsOver`), and its process is taken off the row. The state doesn't change: the stop decides how it ends.

### `RecordUnended` (`runtime.unended_recorded`)

Adds a program that couldn't be ended to `Unended` and changes nothing else. It is written the moment the wizard tells of it, whatever the row's run is by then, so a Core that dies before the run ends still knows it.

### `stop.TakeBack` (`runtime.recovered`)

Core was killed while an arrow was being stopped, and the arrow's process still runs. The row is `running` again with the run that was being stopped, so its output and its id stay the same.

### `AdoptProcess` (`runtime.begun`)

Makes a resting arrow `running` with a process Core didn't start: an app that was opened outside Quiver. The run is an `_execute` with no steps. The reaction attaches to the process and starts nothing.

### `side.Begin`, `side.Advance`, `side.End` (`runtime.side_*`)

The run of a method beside a running arrow, one at a time. They change `SideRun` and `LastSideReturn` and nothing else: not the state, not `Execution`, not `LastReturn`. Their events have names of their own, so what reacts to an arrow starting or ending never hears them.

### `RecordDetached` (`runtime.detached`)

Marks a row that an earlier version saved without births as `detached` when its number is in use by a program that isn't recognised as the arrow's. No row saved by this version becomes detached: its process is followed again. Validation defers to the domain state machine's `CanTransitionTo(detached)`; the emitted aggregate clears `Execution` (Quiver no longer monitors the process) but keeps the number in `Process`, so that a stop never says stopped while it is in use, and `LastReturn` for diagnostics. The user must explicitly stop and restart the arrow to bring it back under Quiver's supervision.

### `RecoverInterrupted` (`runtime.recovered`)

Resets an arrow caught in a transient state at startup back to a stable state. Mapping: `installing` → `absent`, since nothing was installed before it; everything else → `ready`. An update or an uninstall that was cut off is `ready` as a failed one is: the files and the person's data are still there, and `absent` would offer to install over them or to remove them. An uninstall of an arrow that is only a dependency (`IsDependency`, read from the catalogue by recovery) is `absent` instead: nobody asked to keep it, and the next arrow that needs it installs it anew. For `running`/`stopping`/`draining` the process is gone or was ended; one that still runs is followed again. Validation rejects stable states (`absent`, `ready`, `detached`, `removed`, `outdated`) so recovery is idempotent; a `detached` row that still has a number without a birth is taken to `ready`, for when that number is free.

### `MarkOutdated` (`runtime.outdated`)

Records which dependencies an update changes, before it installs any. Validation accepts a fresh aggregate, `ready` and `outdated`: an arrow a version check already moved to `outdated` is installed and idle too. The emitted aggregate sets `State = outdated` and replaces `PendingDepSync` with the lists it was given, which the caller has joined with what an earlier update left. `KeptDeps` stay.

### `badge.Clear` (`runtime.outdated_cleared`)

Takes the badge away once nothing newer is ahead. It is refused while dependencies wait to be installed. Dependencies that only wait to be taken away hold nothing up, and stay in `PendingDepSync`.

### `InheritState` (`runtime.inherited`)

Writes the runtime of the name an arrow was switched to. `Runtime.Inherit(from, to)` sends it with the old runtime and then forgets that one. Everything is carried over: the last returns, the process on record, and which programs were left running. Only `Ref`, `State` (`ready`) and `PendingDepSync` are new. Of that only the `KeptDeps` stay, so they are still there when the switch has to be taken back; one that is done clears them with its last move. The heir has the last run of the old one, and that is how a repeated `Inherit` finds that only the forgetting is left. An heir that is installed and has another last run is another arrow: `ErrAlreadyExists`.

### `needs.Settle` (`runtime.deps_settled`)

Sent when an update or a switch is over and what it touched was looked at. Its `Pending` replaces `PendingDepSync`: empty, which clears it, or with what stays: `LeftDeps` that couldn't be taken away yet, and `KeptDeps` when no release was committed.

### Carrying `PendingDepSync`

It has four lists:

| List | What is in it | When it goes |
|---|---|---|
| `AddedDeps` | What the target needs and isn't installed yet | When the update begins |
| `RemovedDeps` | What to look at once the update is over | When it is settled |
| `LeftDeps` | What nothing needs and couldn't be taken away yet, such as one that is running without Quiver | When it could be: at the next start of Core, or with the next update or uninstall |
| `KeptDeps` | What the files on disk may need, because the steps of an update or a switch succeeded and no release was committed for them. Nothing takes one away while the arrow is installed, a person included ([usecases.md §2.4](usecases.md)) | When an update of the arrow commits, a switch of it is done, or it is installed again |

Every other runtime command keeps `PendingDepSync` as it is, so a crash, a stop or a run in between can't lose it. `BeginInstall` moves all four lists to `RemovedDeps`. A test runs through all of them.

---

## Collection Commands

`Collection` is the followed-quiver aggregate. It carries the namespace, the parsed `COLLECTION.md` markdown manifest, the list of arrows that failed to materialise during follow, and a `FollowedAt` timestamp. The aggregate identity is the collection namespace string. Like Arrow, removal flows through `Forget` rather than a command — `Unfollow` calls `axCollection.Forget(namespace)`, which fires `OnCollectionUnfollowed` subscribers and triggers vault cleanup.

| Command | Event Name | Snapshot | Validates |
|---|---|---|---|
| `FollowCollection` | `collection.followed` | yes | `current == nil` |

### `FollowCollection` (`collection.followed`)

Triggered when the user follows a collection through the API. The use case layer fetches and parses the markdown manifest, attempts to install each declared arrow (recording failures in `failedArrows`), and then sends this command. Validation rejects already-followed namespaces with `ErrAlreadyExists`. The emitted aggregate stamps the current time as `FollowedAt`. The event name carries no namespace suffix — the kernel routes by `AggregateID` and projections subscribe with the bare event name.

---

## Download Queue Commands

`downloadjob.Queue` is one aggregate, named `local`, in its own database. It holds the waiting jobs in order, the one whose files are downloading, the ones whose steps run, and the finished ones. "One download at a time" is a check inside a command, so two requests at once can't break it. A command that loses a write race is sent again.

| Command | Event Name | Snapshot | Refused when |
|---|---|---|---|
| `Enqueue` | `download.enqueued.local` | yes | that arrow has a job that isn't finished |
| `AdvanceStage` | `download.advanced.local` | yes | the change isn't one a job can make. `downloading` is also refused while another job downloads or the queue is paused, and `installing` while the job that downloads is paused |
| `Replan` | `download.replanned.local` | yes | its steps started |
| `RecordSteps` | `download.stepped.local` | yes | its steps don't run |
| `RecordFailure` | `download.failing.local` | yes | its steps don't run |
| `AwaitClosing` / `EndWait` | `download.waiting.local` / `download.continued.local` | yes | its steps don't run |
| `Pause` / `Resume` | `download.paused.local` / `download.resumed.local` | yes | the job isn't at the front, or its steps started |
| `Move` | `download.moved.local` | yes | its steps started |
| `Cancel` | `download.cancelled.local` | yes | its steps started |
| `Finish` | `download.finished.local` | yes | it is finished already |
| `ClearFinished` | `download.cleared.local` | yes | never |

- **Pause belongs to the queue.** It stays when the paused job is cancelled or another one is moved ahead of it, and ends when no job is waiting. Moving a job to position 0 is "Download now", and ends it too.
- **Finished jobs** are kept up to `downloads.history` (50).
- **What is stored.** The queue is stored as `paused`, `line` (the ids of the jobs that haven't ended, in their order) and `jobs` by id. An event holds only the difference between two states, so a job that ends stores itself and its place, and nothing of the others. The finished ones are ordered by when they ended. asynx never folds old events, so this is what keeps the file small.
- **Bytes** aren't facts. The repository keeps them in memory (`internal/meter`) and lays them over the queue it answers.

---

## PortAllocation Commands

`PortAllocation` is the netbridge engine's aggregate. Each port number is one aggregate, identified by that number. It carries the protocol, the owner, the name the manifest gives the port, and whether it should be open on the router. Every command snapshots (see Snapshot Policy).

| Command | Event Name | Snapshot | Validates |
|---|---|---|---|
| `AllocatePort` | `port.Allocated` | yes | the number is not allocated |
| `OpenPort` | `port.Opened` | yes | allocated, and closed |
| `ClosePort` | `port.Closed` | yes | allocated, and open |
| `ReassignPort` | `port.Reassigned` | yes | allocated |
| `DeallocatePort` | `port.Deallocated` | yes | allocated |

`AllocatePort` gives a number to an owner under a name, closed. `OpenPort` is recorded before the router is asked and `ClosePort` after it, so a port the router may have open is always recorded as open. `ReassignPort` changes the owner, gives a name to a port that has none, or takes the name off a number that was given up while the router may still have it open; whether it is open stays. `DeallocatePort` emits the zero value, which counts as free for the next `AllocatePort`. The rules around them are in [netbridge.md](netbridge.md).

---

## Cross-References

- `domain.md` defines `Arrow`, `ArrowRuntime`, `Collection`, `Namespace`, `OS`, `Target`, lifecycle methods, and the runtime state machine that command validation relies on.
- `subscriptions.md` enumerates which projections, reactions, and hub broadcasts listen to each event topic.
- `usecases.md` describes the orchestration layer that resolves manifests, runs the assembler, calls dependency resolution, and finally sends the commands documented here.
- `runtime.md` and `arrow/lifecycle.md` walk through the install / execute / stop / uninstall / update flows command by command.
- `netbridge.md` explains the port allocation engine that wraps the `PortAllocation` aggregate.
