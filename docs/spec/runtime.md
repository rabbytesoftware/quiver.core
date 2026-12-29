# Quiver — Runtime Module

## Overview

Runtime is a submodule of the Wizard. It starts processes, says which ones run and ends them. It knows nothing about Asynx, namespaces, arrows or any other idea of the domain, except the shapes that name a process: `domainRuntime.ProcessID`, `domainRuntime.Process` and its `domainRuntime.Family`.

Runtime is **stateless**. It keeps no table of processes and no keys. `Start` returns a `Process` that belongs to its caller, the step handler. Saving which process belongs to an arrow is the app layer's work. See [PID Persistence and Crash Recovery](#pid-persistence-and-crash-recovery).

Its layers under `internal/engine/wizard/internal/runtime/`:

| Layer | Path | Role |
|-------|------|------|
| Facade | `runtime.go` | The `Runtime` interface |
| Process | `internal/process/` | A program Core started: starting it, waiting for it, its exit code, and ending it when its context ends |
| Program | `internal/program/` | A program by its identity, whoever started it: signalling it, waiting for its end, and what is left of it. The only code that sends a signal |
| Job | `internal/job/` | Windows only: the named Job Object that holds what a program starts |
| Process list | `internal/proclist/` | What runs on this machine, who a number belongs to now, and which processes belong together. One file for each system |
| Ticker | `ticker.go` | The ticker that watching and ending a process wait on. Tests push it by hand |

`internal/models/` holds `Config` and its errors.

---

## Who a Process Is

A number doesn't name a process, because the system uses numbers again. A process is always named by a `ProcessID`: its number and its birth, read from the system in one answer.

| System | Birth |
|--------|-------|
| macOS | The start time in the kernel's own record, in microseconds |
| Linux | The boot id, then the ticks since that boot at which the process started |
| Windows | The creation time of the process |

A birth is text that is compared and never calculated with. None of the three follows the clock of the machine, so setting the clock changes nothing. On Linux the boot id keeps apart two processes that have the same number and the same ticks in two boots.

`ProcessID.IsIdentified()` says whether both parts are there. A `ProcessID` that isn't identified is nobody: it is never running and never signalled. That is the shape that keeps Core from ending a stranger's program: whatever acts on a process takes a `ProcessID`, and there is no call left that takes a number.

---

## Public API

Only the Wizard imports it.

| Method | Purpose |
|--------|---------|
| `Start(ctx, *Config) → (Process, error)` | Starts a program and reads its identity before anyone else can wait for it, so its number can't be used again in between. A program whose identity can't be read is ended and reported as not started. |
| `Program(Process) → Program` | A program by its identity: `Signal(kind)`, `AwaitEnd(ctx, patience)` and `Left()`. |
| `End(ctx, Process, patience) → error` | Asks a program to quit, waits, then ends it. See [Ending a program](#ending-a-program). |
| `Identify(pid) → ProcessID` | Who has the number now. `ErrNobody` means that it is free; any other error is somebody who can't be read. |
| `IsTaken(pid) → bool` | Whether the number is in use, by whomever, also by one that can't be read. Only for rows an older version saved without a birth. |
| `Running(ctx) → ([]Entry, error)` | One list of every program the user can see: identity, start time and path. The path is the real one, links resolved, however the program was started. On macOS a program whose file is gone has the path it was started with. |
| `NewConfig([]string) → *Config` | A `Config` with its defaults. |

There is no `Shutdown`. The Wizard owns it and ends work through contexts.

---

## Config

`Config` is the whole input of `Start`. The Wizard's run handler fills it from a `RunStep`.

| Field | Type | Default | Notes |
|-------|------|---------|-------|
| `Command` | `[]string` | required | `Validate` rejects an empty one. |
| `WorkDir` | `string` | `"."` | The folder the process runs in. |
| `Env` | `map[string]string` | empty | Added to Core's own environment. |
| `Timeout` | `time.Duration` | `0` (none) | Not enforced here. The Wizard leaves it empty and puts the timeout of a step on the context. |
| `Record` | `func(Process) error` | answers nil | Told who the program is right after its start. An error ends it. |
| `ShellWrap` | `bool` | `false` | The command runs in the shell of the system. See [Shell Wrapping](#shell-wrapping). |

`Validate()` returns `ErrEmptyCommand` or `ErrInvalidTimeout`.

---

## Process

`Start` returns it running.

| Method | Returns | Notes |
|--------|---------|-------|
| `Done()` | `<-chan struct{}` | Closes when the program is over. |
| `Wait(ctx, moved)` | `error` | Waits for that, or for the context, and calls `moved` when another process of the program has to be named from now on. When the context ends it waits a moment longer for the program that was just ended. |
| `ExitCode()` | `int` | `-1` until the program is over, then the code of its first process. |

**In `_execute` a program is over when its first process has ended and nobody of its family is left.** A shell that leaves its program in the background (`server &`, `start /b`) and a launcher that ends once its program runs don't end the step: the arrow is running until the last of them has ended, a stop reaches them, and the exit code is still the one of the first process. When the first process ends and others go on, the row names one of those, so what Core has on record always runs.

One goroutine waits for all of it, sets the exit code and closes `Done`. It waits for the first process without taking its exit status away, so the number can't be used again while the family is read for the first time (`awaitFirst`, one file for each system). On macOS the note of an end can come before the list of processes shows it, so there `awaitFirst` also waits until the ended one has its status. What it is told is not asked again: from then on the first process doesn't count and isn't among those left, whatever the list says, and its exit code is always collected. After that it looks every 100 milliseconds whether a process it knows still runs, and asks the system for the family once a second, or as soon as none of them runs.

**Every other method waits for what a step left behind, but not without an end.** An uninstaller often hands over to a copy of itself, so ending with the first process would be too early. An installer may leave a service running for good, so waiting for all of them would never end. `Config.Patience` is the time a step waits after its first process has ended: 30 seconds, one constant in `wizard.go` that is handed down to the runner, and zero, which is no limit, for `_execute`. The step's own `timeout` still counts, so it never waits longer than that.

- What still runs after that is left alone. It isn't ended, it doesn't count, the log names its number and its name, and the method goes on with the exit code of the first process. That is so too when the `timeout` runs out during this wait. A `timeout` that runs out while the first process still runs is a failure and ends the program, as before.
- A person who cancels the run during this wait ends all of the program. Core that ends or updates itself leaves it alone, as the 30 seconds would have, and a step whose first process ended with 0 is recorded as completed. No further step begins, and the run itself is recorded as cancelled, also when that process ended with another code. The two are told apart by the cause of the context: `shutdown.Group` cancels with `shutdown.ErrEnding`.
- Whether the first process still runs is asked and then acted on, and it may end in between. So where the program may go on without Core, the first process is ended alone, and how it ended decides: by `SIGKILL`, and the whole program is ended; in any other way, and the rest is left alone. On macOS and Linux its status says so, which stays readable until it is collected. On Windows it is an exit code only Core ends programs with. Windows refuses to end one that is ending by itself, so after a refusal too it is waited for before anything is decided.
- An app the arrow has on the machine, and what that app started, doesn't hold the step at all (`Config.IsApart`). The shelf names it (`Expected`): the app it placed before, and each declared desktop entry whose program is there by then. An entry with `path: auto` is known only after it was placed, so the first install of such an arrow waits the 30 seconds when its installer opens the app. The app is found as a running one afterwards ([wizard.md](wizard.md)).

**A program runs before Core has written down that it does.** `Start` starts it, identifies it, and hands its number to `Config.Record`. The run handler sends the number as an event and waits for `Event.Answer`, which the runtime repository gives once the row has it (`drain.go`, and `siderun` for a method beside the arrow). When the number can't be saved the program is ended with everything it started. A step's `timeout` begins when the number is saved (`Config.Within`), so a Core that is busy saving takes nothing from it. A Core that is killed in the moment between the two leaves a program it doesn't know after a restart.

On Windows the program is put in its named job right after its start. What it has started before that isn't in the job, and is found as a descendant.

When the context a program runs within ends, the process's own `kill` is called, which ends the whole program through the same `Program` that a stop uses. A signal step says how a program is asked to quit; a context that ends is not a question. A program that was killed is followed to its end for 5 seconds more (`killPatience`). A kill that fails is logged, and whoever is still there then is what is left. Waiting for a program is through only when its kill is. A first process whose end wasn't told by then is collected later, and its exit code stays unknown. A program that can't be identified after its start is ended too.

---

## Program

A program is a process and what it started. `Program` answers for all of it.

- `Look()` reads the family anew, and once more when it found nobody: a process that starts another one and ends while the system's list is read leaves neither of them in it. A program that hands over again and again, faster than Core looks, can still be missed. So can one whose earlier process was collected before the second look, as happens to those Core found after a restart: nothing then says that the one in the group belongs to it. Apart from `NoteFirstOver` it is the only one that changes what is known: who belongs to the program and who is apart. Everything below only answers from the last look.
- `NoteFirstOver()` says that the end of the first process was told, so no look counts it any more.
- `Signal(ctx, kind)` signals what is left of the program, and says `ErrNotRunning` when nothing is. The context bounds it.
- `AwaitEnd(ctx, patience)` waits until nothing is left. After a `kill`, whoever a look still finds is killed again, because a process that was just being started may have missed the first one. That was seen on macOS. It says `ErrStillRunning` when the patience is over and the error of the context when that ended first.
- `Left()` is what is left: the process itself, or one of those that belong to it, and nil when the program is gone.
- `Linger(ctx, every, patience, moved)` follows the program like `Follow`, for `patience` at most.
- `Present()` is everybody who still runs, those that don't count too.
- `Rest()` describes who is left, and `Without(isApart)` is the same program without those processes and what they started.

The row keeps who the program is, not only which process runs (`domain/runtime.Family`): the group and the first process (`First`, set as soon as another one is named). A stop and a Core that was restarted open the program from the row, so they need all of it.

### macOS and Linux

A process Core starts leads a session of its own, and with it a group of its own, and what it starts is in both. The terminal Core was started from isn't theirs, so reading from it or writing to it can't stop them (`SIGTTIN`, `SIGTTOU`). Its first process can be gone while others of the group still run, so the group is what counts as the program.

A group's number can be used again as well, so it is signalled only under one rule: **a process of the group that Core has verified still runs and is still in it.** While one member lives, the system gives the group's number to nobody else. The list of verified members is read again before each signal and with every look while waiting, so a program that hands over from one process to the next stays known. When no verified member is left, nothing is signalled, also when a group with that number exists. Each process is known once, by number and birth, however often Core looks and also when the group isn't known, so each is signalled once.

**A browser that a link of the arrow opened is part of it** when it wasn't running before and the system starts it below the app, as Linux and Windows do. It keeps the arrow running, and a stop ends it with the rest.

An app the system opened may not lead a group. Then only the process itself is signalled.

A process that leaves the group on purpose, with `setsid` for example as a daemon does, isn't part of the program any more. Core doesn't see it: the step can end before it does, and a stop doesn't reach it. An arrow that starts such a process has to end it with steps of its own.

### Windows

Windows has no groups. The program is the process, its descendants, and whoever is in its Job Object. The job is named after the first process and holds what that process starts, so a process stays known when the one between it and the first has ended. The row keeps the first process for this: whoever opens the program later finds the same job, also when the row names another process by then. A program can start something outside the job, and then it is found as a descendant. If the program can't be put into its job, it is ended with its descendants and the step fails.

Three kinds aren't seen. A program that leaves the job (`CREATE_BREAKAWAY_FROM_JOB`) and whose parent has ended; one that a service, the task scheduler or Explorer starts on request, because it was never below the arrow; and, after any restart of Core, a crash or an ordinary one, the siblings of the process on the row, because the job's name goes with the last handle on it, and Core held that. The process on the row itself, and what is below it, is followed as before.

Each one is verified: a process counts as a child only if it is younger than its parent, because Windows leaves the parent's number on a process after the parent has ended. Core opens a handle on each one, verifies it again through the list, ends it and waits for it. Windows refuses to end a program that is ending by itself, so one that refuses is waited for as well, and only one that is still there after that is a failure, with the refusal as its reason. While a handle is held its number can't be used again. It then looks for what was started in the meantime, until there is nothing new.

Windows has no way to ask a program to quit from outside, so all three kinds end it.

### Signals

| `SignalKind` | macOS and Linux | Windows |
|--------------|-----------------|---------|
| `graceful` | `SIGTERM` | The program is ended |
| `interrupt` | `SIGINT` | The program is ended |
| `kill` | `SIGKILL` | The program is ended |

Another kind is `ErrInvalidSignal`.

### Ending a program

`End(ctx, process, patience)` is for a program that must go: one left behind that nothing can take back, or one that started after it was stopped. It asks with `graceful`, waits for `patience`, and then ends what is left with `kill`. It reports a program that is still there after that. One that ended by itself before the `kill` reached it is what was asked for and no error.

Stopping an arrow doesn't use it. Core never ends an arrow by force on its own. See [wizard.md § Stopping an arrow](wizard.md#stopping-an-arrow).

---

## Shell Wrapping

`Config.ShellWrap` joins the command with spaces and hands it to the shell of the system.

| System | Shell |
|--------|-------|
| macOS, Linux (`unix.go`) | `sh -c` |
| Windows (`windows.go`) | `cmd.exe /C` |

The run handler always sets it, so `&&`, redirects and the other features of a shell work as the author wrote them.

On Windows a wrapped step hands its command line over whole (`SysProcAttr.CmdLine`). Without it Go would escape the command a second time, and `cmd` would look for a path with backslashes in it. A step that isn't wrapped starts a program directly, and Go's own escaping is right there. Every step is created without a console window: Core often has no console of its own, and Windows would open a visible one for each step.

---

## The Process List

`internal/proclist` reads the system itself and starts no other program for it.

| Question | macOS | Linux | Windows |
|----------|-------|-------|---------|
| `List` | `sysctl kern.proc.uid`, then `kern.procargs2` for the path | `/proc/<pid>/stat` and its `exe` link | A toolhelp snapshot, then the full image name |
| `Identify` | `kern.proc.pid` | `/proc/<pid>/stat` and the boot id | The times of the opened process |
| `IsRunning` | The same, without the dead ones nobody has waited for yet | The same | The same, and whether the process has ended |
| `Describe` | The parent, the name, the start and the path of the processes it is given | The same | The same |
| `Family` | `kern.proc.pgrp` | The group in `stat` | The parents in the snapshot, with births compared, and the members of the job |

`List` skips a program whose path can't be read. On macOS it also skips one whose path isn't absolute, because a program can write what it likes there. `Describe` skips neither, and a program asks it only about processes it hasn't settled: on Windows about each one once, on macOS and Linux with the first 60 looks at each, because a process there can turn into another program (`exec`). `Entry.StartedAt` is only for choosing the oldest of several, and for not taking a process for the child of a younger one; it follows the clock and identifies nobody.

---

## Files for One System

| Package | macOS and Linux | Windows |
|---------|-----------------|---------|
| `process/` | `unix.go`; `darwin.go` and `linux.go` for `awaitFirst`, `awaitEndByItself` and `hasEnded` | `windows.go` |
| `job/` | — | `job_windows.go` |
| `program/` | `unix.go` | `windows.go`, `tree_windows.go` |
| `proclist/` | `darwin.go`; `linux.go`, `linux_stat.go` | `windows.go`, `family_windows.go` |

Everything else has no build tag. `New` refuses a system it doesn't know with `ErrUnsupportedOS`; nothing asks for the system after that.

---

## Error Surface

| Error | Source | Meaning |
|-------|--------|---------|
| `ErrEmptyCommand` | `Config.Validate` | There is no command. |
| `ErrInvalidTimeout` | `Config.Validate` | The timeout is negative. |
| `ErrNotRunning` | `Program.Signal` | Nothing of the program is left to signal. |
| `ErrStillRunning` | `Program.AwaitEnd` | The program goes on after the patience was over. |
| `ErrInvalidSignal` | `Program.Signal` | An unknown `SignalKind`, on every system. |
| `ErrUnsupportedOS` | `New` | Not macOS, Linux or Windows. |

---

## PID Persistence and Crash Recovery

Runtime itself does not persist anything. PID durability and reconciliation are app-layer responsibilities, implemented in `internal/app/repositories/runtime/`.

### Where the PID lives

Number and birth are on `domainRuntime.Execution`, the run in flight inside the `ArrowRuntime` aggregate. The arrow's own process is also on the row, as `ArrowRuntime.Process`, with its group and whether it has an interface: a stop replaces the run, and a program a stop step starts has a number of its own, but the row keeps the arrow's process until it has ended. That aggregate is owned by an asynx event store keyed on `domain.Namespace`. In a typical filesystem deployment, the asynx persistence layer writes events under the user data directory (e.g. `~/.quiver/asynx/...`). The exact path and format are asynx's concern — Runtime does not see them.

### How the PID is recorded

```mermaid
sequenceDiagram
    participant RunHandler as wizard run handler
    participant Runtime as runtime.Runtime
    participant Drain as app drainExecution
    participant Asynx as asynx[ArrowRuntime]

    RunHandler->>Runtime: Start(ctx, config)
    Runtime->>RunHandler: config.Record(process), with its identity
    RunHandler->>Drain: event delivered via Execution.Events
    Drain->>Asynx: Send(RecordPID{Namespace, ExecutionID, Process})
    Asynx-->>Asynx: persist event, update Execution and Process
    Drain-->>RunHandler: Answer(err)
    Runtime-->>RunHandler: Process (running)
```

`runtime.Start` calls `Config.Record` with the identity as soon as the process runs. The run handler emits it as `EventKindPID` and waits for the answer of the drain in the runtime repository, which sends a `RecordPID` command to the aggregate. `Start` returns once it is durable, and an error ends the process. When the step is over, `AdvanceStep` takes the process away again, so a row never names a process that has ended while its run goes on. A step that ends before it has a process takes nothing away: the arrow's program stays on the row when the step of a stop could not start.

### After a restart

`runtimeRepository.Start(ctx)`, called once when Core starts, invokes `RecoverTransients`. It looks at every row that wasn't at rest and at the process on record. **A process counts only if its number and its birth are both the same**, and a program counts as long as one of its processes lives (`wizard.Living`). Rows are looked at eight at a time. Ending a process that was left behind can take half a minute, so it goes on after Core serves, and the row changes when the process has ended.

```mermaid
flowchart TD
    Start[Start ctx] --> Each[each row with a runtime]
    Each --> Side{a method beside it?}
    Side -->|yes| EndSide[end its process, record it as cancelled]
    Side -->|no| State
    EndSide --> State{rt.State?}
    State -->|running| Same{does the program live?}
    State -->|stopping| SameStop{does the program live?}
    State -->|install, update, uninstall| Changing[end the process of its step]
    State -->|draining| Lost[end the process if its step had an interface]
    State -->|at rest| Skip[nothing]
    Same -->|no| Interrupted[RecoverInterrupted]
    Same -->|yes, with an interface| EndIt[end it]
    Same -->|yes| Follow[follow it again, same run]
    SameStop -->|no| Interrupted
    SameStop -->|yes, with an interface| EndIt
    SameStop -->|yes| Adopt[TakeBack: running again, with the run that was being stopped]
    EndIt --> Interrupted
    Changing --> Interrupted
    Changing -->|it can't be ended| Failed[AdvanceStep and EndExecution: failed]
    Lost --> Interrupted
```

| What was going on | What happens |
|---|---|
| Running, no interface | Followed again with the same run. Stop reaches it. |
| Running, with an interface | The process is ended and the run recorded as interrupted. Nothing can show that interface again. |
| Stopping, no interface | If the arrow's process is still there, the arrow is running again with it, and Stop can be pressed again. What its stop steps started is left alone: it may be saving something. |
| Stopping, with an interface | The process is ended. The arrow is stopped. |
| Install, update or uninstall | The process of the step that ran is ended, with an interface or without one: nobody follows it any more, and it would go on writing into the arrow's folder. The row keeps its state until then. Then it is interrupted, and the arrow is `absent`. |
| A method beside the arrow | Recorded as cancelled, and its process is ended. |
| The process is gone, or is another one | Interrupted. Nothing is ended. |
| Its launcher ended while Core was away and left another program | On macOS and Linux the row names only the launcher, so nobody says whose the group is: interrupted, the arrow is `ready` and what was left goes on unknown. A placed app is found again by the look for apps. As long as the system still keeps the ended launcher as a zombie, the group counts as the arrow's and is followed again. |
| An install or an uninstall whose steps had all ended | Core was killed before it wrote the end. It is concluded as the success it was, once every row was looked at: the catalogue is stamped and `EndExecution` sent. An update isn't: the target it began toward was only in memory, so nobody could advance the row, and it is `absent`. |
| The row can't be read, or the end of a run can't be written | Logged, and left as it is. The next start puts it right. |
| Saved by a version without births, and the number is in use | Marked `detached`, with the number kept: a number alone doesn't say whose program it is. |
| Saved by a version without births, and the number is free | Interrupted, like one whose process is gone. So is a `detached` row. |

A process that can't be ended is named in the log. A running or stopping arrow is then taken back, so Stop can be tried. An install, an update or an uninstall ends as `failed` instead of interrupted: its step holds the reason with the number of the process, in the row's last return, where the person sees why and can end that process and order it again. Until that process is gone nothing begins on the arrow (`ErrProgramLeft`, from `internal/remnant`). The state is the one a failed run leaves: `absent` after an install, `ready` otherwise, also for a dependency being taken away. A method beside the arrow fails in the same way.

A row that was running and is taken back doesn't change, so no event follows. Clients read it when they connect.

The program of a detached row is never signalled: Stop runs the stop steps of the manifest and then waits for the number to be free. When it is, the arrow is `ready`. When it isn't, or when a step would send a signal, the stop fails with `ErrNotRecognised` and the arrow is `detached` again.

### Following a process Core didn't start

`wizard.Attach(ctx, process)` gives an `Execution` like `Start` does. It looks every second whether the process still runs and ends the run when it doesn't. How the process ended can only be read by the program that started it, so the outcome is `unknown`. If the person pressed Stop, the outcome is Stop's own. If the method had more steps, they aren't run.

When Core stops, the follower is released without an outcome and the row stays `running`, for the next start.

---

## Shutdown

Runtime has no `Shutdown` of its own. The Wizard owns shutdown:

```mermaid
sequenceDiagram
    participant App as app subscriptions
    participant RuntimeRepo as runtimeRepository
    participant Wizard as wizard
    participant ProcCtx as per-step contexts

    App->>RuntimeRepo: Shutdown(ctx)
    RuntimeRepo->>Wizard: Shutdown(ctx)
    Wizard->>Wizard: work.Stop: cancel what ends with the daemon
    Wizard->>ProcCtx: cancellation propagates
    ProcCtx-->>Wizard: per-step goroutines unwind
    Wizard->>Wizard: wait for all of them
    Wizard-->>RuntimeRepo: nil or ctx.Err()
    RuntimeRepo->>RuntimeRepo: drains.Stop (runs that end with Core, and followers)
    RuntimeRepo->>RuntimeRepo: axRuntime.Shutdown
```

A context that ends kills the whole program of a process Core started at once. There is no question before it: a program is asked to quit by a stop, and a shutdown of Core leaves a running arrow alone.

The app layer's SIGTERM/SIGINT handler — which routes to `runtimeRepository.Shutdown` — is documented in [subscriptions.md § Shutdown](subscriptions.md#shutdown--app-layer-sigterm-handler).

---

## Cross-References

- **Wizard** ([wizard.md](wizard.md)) — Runtime's only consumer. The wizard's run-step handler builds `Config`, calls `Start`, emits the PID event, and waits. The signal handler signals the target of its run. `Living`, `Attach`, `Detect` and `EndProcess` are its answers about processes Core didn't start.
- **Subscriptions** ([subscriptions.md](subscriptions.md)) — App-layer SIGTERM/SIGINT handler that drives shutdown into `runtimeRepository.Shutdown` → `wizard.Shutdown`.
- **Domain** ([domain.md](domain.md)) — `ArrowRuntime`, `Process`, and the state-machine transitions referenced by `AdoptProcess`, `RecordDetached` and `RecoverInterrupted`.
- **Step domain** (`internal/domain/runtime/step/`) — `SignalKind` constants (`Graceful`, `Kill`, `Interrupt`) consumed by `Program.Signal`.

---

## Summary

| Aspect | Reality |
|--------|---------|
| **Role** | Wizard submodule — process spawn, signal delivery, the list of running programs. |
| **Domain awareness** | None. |
| **In-memory tracking** | None. The caller owns every handle. |
| **Identity of a process** | Number and birth together, on every system. |
| **Persistence** | Owned by the app layer, through `RecordPID` on `ArrowRuntime`. |
| **After a restart** | The app layer asks `Living`; a program that goes on is followed again, a lost one is `RecoverInterrupted`. |
| **Signals** | Only through `Program`, which verifies what it signals. |
| **Systems** | macOS, Linux and Windows. |
| **Shell** | `Config.ShellWrap`: `sh -c` or `cmd.exe /C`. |
| **Output** | Dropped. |
