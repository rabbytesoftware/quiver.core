# Quiver — Runtime Module

## Overview

Runtime is a submodule of the Wizard. It is pure infrastructure for spawning and controlling OS processes — it has no knowledge of Asynx, namespaces, arrows, or domain concepts. The Wizard's step handlers (RunStep, SignalStep) call into Runtime; Runtime hands back a `Process` handle and a way to signal an arbitrary PID.

Runtime is **stateless**. It does not maintain a process table, does not assign keys, and does not track namespace-to-process mappings. Each `Start` call returns a fresh `Process` whose lifetime is owned entirely by the caller (the step handler). When a step ends, its process handle goes out of scope.

PID durability is **not** Runtime's concern. The app layer (`internal/app/repositories/runtime/`) writes `Execution.PID` into the `ArrowRuntime` asynx aggregate via the `RecordPID` event-sourced command. On startup, the same app layer compares what it saved with the processes that run, by number and start time. See [PID Persistence and Crash Recovery](#pid-persistence-and-crash-recovery).

Its layers under `internal/engine/wizard/internal/runtime/`:

| Layer | Path | Role |
|-------|------|------|
| Facade | `runtime.go` | Public `Runtime` interface |
| Process | `internal/process/` | Per-process lifecycle: Stop/Kill/Interrupt, Wait, and ending a process that was left behind |
| Program list | `internal/proclist/` | What runs on this machine: number, start time and path. One file for each system |
| Ticker | `ticker.go` | The ticker that watching and ending a process wait on. Tests push it by hand |

The `internal/models/` subpackage holds `Config`, `Status`, and process-level sentinel errors.

---

## Public API

The Runtime interface is intentionally minimal. The Wizard (and only the Wizard) imports it.

| Method | Purpose |
|--------|---------|
| `Start(ctx, *Config) → (Process, error)` | Spawn an OS process; returns a started handle (the constructor calls `cmd.Start` before returning). |
| `SignalPID(ctx, pid, SignalKind) → error` | Deliver a signal directly to a known PID, no handle required. |
| `ProcessAlive(pid) → bool` | Check whether a PID currently corresponds to a live OS process. |
| `StartedAt(pid) → time.Time` | When the process started; zero when it can't be read. |
| `IsSame(pid, startedAt) → bool` | Whether the process with that number is still the one that started then. |
| `Watch(pid, startedAt) → func() bool` | A check that says whether that process still runs. It reads one mark, so it can be asked every second. |
| `Programs(ctx) → ([]Program, error)` | One list of every running program the user can see. |
| `End(ctx, pid, patience) → error` | Ask a process to quit, wait, then end it. See [Ending a process that was left behind](#ending-a-process-that-was-left-behind). |
| `NewConfig([]string) → *Config` | Helper that returns a `Config` with sensible defaults. |

There is no `Get` builder, no `GetByKey`, no `Shutdown`. The Wizard owns its own `Shutdown(ctx)` and uses the per-process `Stop` / `Kill` methods plus context cancellation to terminate work.

### Why `SignalPID` exists

`Start` returns a `Process` whose `Stop`/`Kill`/`Interrupt` operate on an in-memory handle. After a Quiver process restart, the original handle is gone — but the spawned arrow process may still be alive. `SignalPID` is the bridge: given a persisted PID, deliver a signal via raw syscall. This is the SignalStep path during recovery.

---

## Config

`Config` is the entire input to `Start`. The Wizard's run-step handler builds it from a `RunStep`.

| Field | Type | Default | Notes |
|-------|------|---------|-------|
| `Command` | `[]string` | required | argv; `Validate` rejects empty. |
| `WorkDir` | `string` | `"."` | Process CWD. |
| `Env` | `map[string]string` | empty | Merged into `cmd.Environ()`; not replacing it. |
| `Timeout` | `time.Duration` | `0` (none) | Reserved; not enforced inside Runtime — the Wizard wraps `ctx` with `context.WithTimeout` before calling `Start`. |
| `KillTimeout` | `time.Duration` | `30s` | Bound on `Kill`'s wait for `<-Done()`. |
| `StopTimeout` | `time.Duration` | `30s` | Bound on `Stop` and `Interrupt`'s wait. |
| `Output` | `*os.File` | `nil` | Where the process prints, normal and error output alike. Nil drops it. See [Output](#output). |
| `ShellWrap` | `bool` | `false` | When true, command is wrapped in the platform shell — see [Shell Wrapping](#shell-wrapping). |

`Validate()` returns `ErrEmptyCommand` for an empty argv and `ErrInvalidTimeout` for any negative duration.

---

## Process Interface

Returned by `Runtime.Start` already in the `running` state — the constructor (`newProcess` → `startCommon`) calls `cmd.Start()` before returning. There is no separate `Start` method on `Process`.

| Method | Returns | Notes |
|--------|---------|-------|
| `ID()` | `string` | Random UUID v4 (`uuid.New()`), assigned in `newBaseProcess`. Opaque to callers. |
| `PID()` | `int` | `cmd.Process.Pid`; `0` if `cmd.Process` is nil. |
| `Status()` | `Status` | Current status — see table below. |
| `Done()` | `<-chan struct{}` | Closes when the wait goroutine finishes. |
| `Stop(ctx)` | `error` | SIGTERM (Unix) / `Process.Kill` (Windows). |
| `Kill(ctx)` | `error` | SIGKILL (Unix) / `Process.Kill` (Windows). |
| `Interrupt(ctx)` | `error` | SIGINT (Unix) / falls back to `Kill` (Windows). |
| `Wait(ctx)` | `error` | Blocks on `Done()` or `ctx.Err()`. |
| `ExitCode()` | `int` | `-1` until the wait goroutine sets it from `cmd.ProcessState`. |

### Status Values

| Status | Meaning |
|--------|---------|
| `prepared` | Returned by `newBaseProcess`; transitions to `running` inside `startCommon` after `cmd.Start()` succeeds. Callers do not observe this — `Start` returns when status is already `running`. |
| `running` | Live OS process. |
| `stopping` | `Stop` (or `Interrupt`) is in flight. |
| `killing` | `Kill` is in flight. |
| `finished` | Wait goroutine observed `cmd.Wait()` return; `ExitCode` is set; `Done()` is closed. |

`Status.IsActive()` returns true for `running`, `stopping`, `killing`. `Status.IsFinished()` returns true only for `finished`.

---

## Process Lifecycle

```mermaid
stateDiagram-v2
    [*] --> prepared: newBaseProcess
    prepared --> running: cmd.Start succeeds
    prepared --> [*]: Start error
    running --> stopping: Stop / Interrupt
    running --> killing: Kill
    running --> finished: process exits naturally
    stopping --> finished: SIGTERM honored / timeout
    killing --> finished: SIGKILL honored / timeout
    finished --> [*]
```

The wait goroutine launched by `startCommon` is the single source of the `finished` transition. It calls `cmd.Wait()`, then under lock sets `exitCode` from `cmd.ProcessState.ExitCode()` and the status to `finished`, and closes the `done` channel. The process prints straight into a file, so nothing has to be read to its end first: a run ends when its shell ends, also when a child it started lives on.

### Stop / Kill / Interrupt — Internal Pattern

All three share `stopWithTimeout(ctx, timeout, send, transitioning)`:

1. Call `send()` — the platform-specific signal delivery closure.
2. Set status to the `transitioning` value (`stopping` or `killing`).
3. If `timeout > 0`, wrap `ctx` with that deadline.
4. `select` on `<-Done()` versus `<-ctx.Done()`. Deadline → return `ErrKillTimeout` wrapped. Cancellation → return `ctx.Err()`.

`Stop` rejects calls when status is not `running` (returns `ErrInvalidState`). `Kill` does not — it can be issued even from `stopping` or `killing` to escalate.

### Unix Signal Map (`unix.go`, build `darwin || linux`)

| Method | Signal |
|--------|--------|
| `Stop` | `syscall.SIGTERM` |
| `Kill` | `cmd.Process.Kill()` (SIGKILL) |
| `Interrupt` | `syscall.SIGINT` |

`SysProcAttr{Setpgid: true}` is set so that signals reach descendants of shell-wrapped commands.

`Kill` treats `os.ErrProcessDone` as a benign race: it then waits on `Done()` or the kill timeout, returning nil either way.

### Windows Signal Map (`windows.go`, build `windows`)

| Method | Behavior |
|--------|----------|
| `Stop` | `cmd.Process.Kill()` (TerminateProcess); status set to `stopping` to distinguish intent. |
| `Kill` | `cmd.Process.Kill()`; status set to `killing`. |
| `Interrupt` | Falls back to `Kill`. |

`isProcessGone(err)` recognises `os.ErrProcessDone`, `syscall.EINVAL`, and the strings "invalid argument" / "access is denied" / "process already finished" as benign races and converts them into a wait on `Done()` with the configured timeout.

---

## Shell Wrapping

`Config.ShellWrap` is a flag (not a builder method). When true, the command is rebuilt inside `newProcess` by joining the argv with spaces and re-wrapping:

| Build tag | Wrapper |
|-----------|---------|
| `darwin || linux` (`unix.go`) | `["sh", "-c", joined]` |
| `windows` (`windows.go`) | `["cmd.exe", "/C", joined]` |

The Wizard's run-step handler always sets `ShellWrap = true` so that `&&`, redirects, and other shell features in arrow commands work as authored.

On Windows a wrapped step hands its command line over whole (`SysProcAttr.CmdLine`). Without it Go would escape the command a second time, and `cmd` would look for a path with backslashes in it. A step that isn't wrapped starts a program directly, and Go's own escaping is right there. Every step is created without a console window: Core often has no console of its own, and Windows would open a visible one for each step.

A process that has finished stays finished. The exit watcher can mark it so between the signal of a stop and the stop's own note that it is stopping, and that note doesn't undo it.

---

## SignalPID — Direct Signal to a PID

`SignalPID` lets the Wizard signal a process for which it holds no `Process` handle — typically because the PID was loaded from the persisted `ArrowRuntime.Execution.PID` after a crash, and the original handle is gone.

```mermaid
flowchart LR
    Wizard[wizard.SignalStep handler] --> RT[Runtime.SignalPID]
    RT -->|build constraint| UnixImpl[unix.go: syscall.Kill]
    RT -->|build constraint| WinImpl[windows.go: taskkill /F /PID]
```

### Unix mapping (`unix.go`)

| `SignalKind` | `syscall.Signal` |
|--------------|------------------|
| `SignalKindGraceful` | `SIGTERM` |
| `SignalKindKill` | `SIGKILL` |
| `SignalKindInterrupt` | `SIGINT` |

Invalid PIDs (`pid <= 0`) and unknown kinds return errors before the syscall.

A process Quiver started leads a group of its own, and the signal goes to the whole group. An app the system opened may not lead one. `signalTarget` looks first: only when the process leads its group is the group signalled, otherwise the process alone.

### Windows mapping (`windows.go`)

Windows has no SIGTERM equivalent. All three kinds (`Graceful`, `Kill`, `Interrupt`) shell out to `taskkill /F /PID <pid>`. The graceful intent is lost on Windows — this is documented at the call site.

---

## ProcessAlive

Whether a process with that number runs.

| Build tag | Implementation |
|-----------|----------------|
| `darwin \|\| linux` (`unix.go`) | `syscall.Kill(pid, 0) == nil`, with `pid > 0` guard. |
| `windows` (`windows.go`) | Opens the process and looks whether it is still unsignalled. A process that may not be opened counts as alive. |

A number alone doesn't name a process, because the system uses numbers again. Everything that acts on a saved number asks `IsSame` instead.

---

## The Program List

`internal/proclist` answers four questions about the programs of this machine: `List`, `StartedAt`, `Mark` and `SameStart`. It starts no other program for them.

| System | List and path | Start time |
|--------|---------------|------------|
| macOS | `sysctl kern.proc.all`, then `kern.procargs2` for the path | From the kernel's own record |
| Linux | `/proc/<pid>` and its `exe` link | Ticks since the machine started, added to the boot time |
| Windows | A toolhelp snapshot, then the full image name | `GetProcessTimes` |

`Mark` is the start as the system counts it, which doesn't move when the clock is set. `SameStart` compares two times Core saved or read, and allows what the system rounds. On Linux the boot time follows the clock, so a clock that is moved by more than that while Core is away makes a process look like another one: it is then left alone.

---

## Ending a Process That Was Left Behind

`End(ctx, pid, patience)` is for a process Core has no handle for.

- **macOS and Linux**: SIGTERM to the group, or to the process alone when it leads none. It waits until the whole group is gone, for `patience` at most, and then sends SIGKILL to whatever is left of it. The first process can be gone while others of its group still run, so the group is what it waits for.
- **Windows** has no such question, so the whole tree is ended at once.

It waits on the ticker and never past its context.

---

## Output

A process gets one file for both kinds of output, opened for appending. It is the file the runtime repository opened with the transcript engine ([architecture.md §2](architecture.md#2-engine-catalog)) and handed down as `RunRequest.Output`. Core holds no pipe, so a process that outlives Core goes on printing, and nothing is dropped because nobody read it.

---

## Build-Tag Pattern

Platform-specific code lives in two pairs of files:

| Pair | Unix file (`darwin || linux`) | Windows file |
|------|-------------------------------|--------------|
| Process struct & lifecycle ops | `process/unix.go` | `process/windows.go` |
| `ProcessAlive` and `SignalPID` impls | same `process/unix.go` | same `process/windows.go` |

Linux and Darwin share `unixProcess`. The shared implementation lives in `process/base_process.go` (no build tag). The program list is read in another way on each system, so `proclist/` has `darwin.go`, `linux.go` and `windows.go`.

The facade (`runtime.go`) does still carry an `os string` field and an `isSupportedOS` switch over `darwin|linux|windows`. This is **constructor-only validation**, not runtime dispatch — once `New()` returns, no code reads `r.os`. The dispatch is fully resolved at compile time by the build tags on `process/*.go`.

---

## Error Surface

Sentinel errors are defined in `runtime/internal/models/errors.go` and re-exported on the facade for callers using `errors.Is`.

| Error | Source | Meaning |
|-------|--------|---------|
| `ErrEmptyCommand` | `Config.Validate` | argv was empty. |
| `ErrInvalidTimeout` | `Config.Validate` | A timeout duration was negative. |
| `ErrInvalidState` | `Stop` (Unix), state guards | Operation requires `running`. |
| `ErrNoProcess` | Windows `Stop` / `Kill` | `cmd.Process` was nil. |
| `ErrKillTimeout` | `stopWithTimeout` | Wait deadline exceeded after sending the signal. |
| `ErrInvalidSignal` | `signalPID` (Unix) | Unknown `SignalKind`. |
| `ErrUnsupportedOS` | facade `New` | `runtime.GOOS` not in `{darwin, linux, windows}`. |

Windows `signalPID` returns a free-form error for unknown kinds rather than `ErrInvalidSignal` — callers should not rely on `errors.Is` for that path on Windows.

---

## PID Persistence and Crash Recovery

Runtime itself does not persist anything. PID durability and reconciliation are app-layer responsibilities, implemented in `internal/app/repositories/runtime/`.

### Where the PID lives

The PID and the start time are on `domainRuntime.Execution`, the run in flight inside the `ArrowRuntime` aggregate. The arrow's own process is also on the row, as `ArrowRuntime.Process`: a stop replaces the run, and a program a stop step starts overwrites the run's number, but the row keeps number, start time and whether the process has an interface until it has ended. That aggregate is owned by an asynx event store keyed on `domain.Namespace`. In a typical filesystem deployment, the asynx persistence layer writes events under the user data directory (e.g. `~/.quiver/asynx/...`). The exact path and format are asynx's concern — Runtime does not see them.

### How the PID is recorded

```mermaid
sequenceDiagram
    participant RunHandler as wizard run handler
    participant Runtime as runtime.Runtime
    participant Drain as app drainExecution
    participant Asynx as asynx[ArrowRuntime]

    RunHandler->>Runtime: Start(ctx, config)
    Runtime-->>RunHandler: Process (running, PID set)
    RunHandler->>RunHandler: Emit(EventKindPID, proc.PID())
    RunHandler->>Drain: event delivered via Execution.Events
    Drain->>Asynx: Send(RecordPID{Namespace, PID, StartedAt})
    Asynx-->>Asynx: persist event, update Execution and Process
```

`run.handler.Execute` calls `req.Emit` with `EventKindPID` and the start time immediately after `runtime.Start`. The wizard's `drainExecution` loop translates that into a `RecordPID` command on the asynx aggregate. From that moment the PID is durable.

### After a restart

`runtimeRepository.Start(ctx)`, called once when Core starts, invokes `RecoverTransients`. It looks at every row that wasn't at rest and at the process on record. **A process counts only if its number and its start time are both the same** (`wizard.IsSameProcess`).

```mermaid
flowchart TD
    Start[Start ctx] --> Each[each row with a runtime]
    Each --> Side{a method beside it?}
    Side -->|yes| EndSide[end its process, record it as cancelled]
    Side -->|no| State
    EndSide --> State{rt.State?}
    State -->|running| Same{same process?}
    State -->|stopping| SameStop{same process?}
    State -->|install, update, uninstall, draining| Lost[end the process if its step had an interface]
    State -->|at rest| Skip[nothing]
    Same -->|no| Interrupted[RecoverInterrupted]
    Same -->|yes, with an interface| EndIt[end it]
    Same -->|yes| Follow[follow it again, same run]
    SameStop -->|no| Interrupted
    SameStop -->|yes, with an interface| EndIt
    SameStop -->|yes| Adopt[RecoverInterrupted, then AdoptProcess: running again]
    EndIt --> Interrupted
    Lost --> Interrupted
```

| What was going on | What happens |
|---|---|
| Running, no interface | Followed again with the same run. Its output goes on, the limit on it is kept again, and Stop reaches it. |
| Running, with an interface | The process is ended and the run recorded as interrupted. Nothing can show that interface again. |
| Stopping, no interface | If the arrow's process is still there, the arrow is running again with it, and Stop can be pressed again. What its stop steps started is left alone: it may be saving something. |
| Stopping, with an interface | The process is ended. The arrow is stopped. |
| Install, update or uninstall | Interrupted: the arrow is `absent`. If the step that ran had an interface, its process is ended too. |
| A method beside the arrow | Recorded as cancelled, and its process is ended. |
| The process is gone, or is another one | Interrupted. Nothing is ended. |
| Saved by a version without start times, process alive | Marked `detached`, as that version did. Nothing new becomes detached. |

A process that can't be ended is named in the log. A running or stopping arrow is then taken back, so Stop can be tried; any other row is recorded as interrupted.

A row that was running and is taken back doesn't change, so no event follows. Clients read it when they connect.

### Following a process Core didn't start

`wizard.Attach(ctx, pid, startedAt)` gives an `Execution` like `Start` does. It looks every second whether the process still runs and ends the run when it doesn't. How the process ended can only be read by the program that started it, so the outcome is `unknown`. If the person pressed Stop, the outcome is Stop's own. If the method had more steps, they aren't run.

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

Cancellation reaches a live `Process` through Go's standard `exec.CommandContext` — that is what Runtime currently uses (`exec.CommandContext(ctx, ...)` in `newBaseProcess`). When the context cancels, Go's stdlib delivers `os.Kill` (SIGKILL on Unix) to the process. There is **no** SIGTERM-then-grace-then-SIGKILL escalation at the Runtime level today; graceful stop is opt-in via an explicit `Stop` call (e.g. through a `_stop` method's SignalStep) before shutdown.

The app layer's SIGTERM/SIGINT handler — which routes to `runtimeRepository.Shutdown` — is documented in [subscriptions.md § Shutdown](subscriptions.md#shutdown--app-layer-sigterm-handler).

---

## Cross-References

- **Wizard** ([wizard.md](wizard.md)) — Runtime's only consumer. The wizard's run-step handler builds `Config`, calls `Start`, emits the PID event, and waits. The signal-step handler calls `SignalPID` using the request's PID. `IsSameProcess`, `Attach`, `Detect` and `EndProcess` are its answers about processes Core didn't start.
- **Subscriptions** ([subscriptions.md](subscriptions.md)) — App-layer SIGTERM/SIGINT handler that drives shutdown into `runtimeRepository.Shutdown` → `wizard.Shutdown`.
- **Domain** ([domain.md](domain.md)) — `ArrowRuntime`, `Process`, and the state-machine transitions referenced by `AdoptProcess`, `RecordDetached` and `RecoverInterrupted`.
- **Step domain** (`internal/domain/runtime/step/`) — `SignalKind` constants (`Graceful`, `Kill`, `Interrupt`) consumed by `SignalPID`.

---

## Summary

| Aspect | Reality |
|--------|---------|
| **Role** | Wizard submodule — process spawn, signal delivery, the list of running programs. |
| **Domain awareness** | None. |
| **In-memory tracking** | None. No process table; the caller owns every handle. |
| **Process identity** | Random UUID v4 (`ID()`) and OS PID (`PID()`). No deterministic key. |
| **PID persistence** | Owned by app layer: number and start time, via the `RecordPID` event on `ArrowRuntime`. |
| **Crash recovery** | App layer asks `IsSameProcess`; the same process is followed again, a lost one is `RecoverInterrupted`. |
| **Platform support** | `darwin`, `linux` (shared `unixProcess`), `windows` (separate). |
| **Signal API** | Per-handle `Stop`/`Kill`/`Interrupt`; PID-only via `SignalPID`. |
| **Process identity after a restart** | Number and start time together, on every system. |
| **Graceful shutdown** | Not built into Runtime. Step handlers receive context cancellation; orderly stop is achieved via an explicit Stop step in the arrow's `_stop` method. |
| **Shell wrapping** | `Config.ShellWrap` flag → `sh -c` (Unix) or `cmd.exe /C` (Windows) chosen by build tag. |
| **Output** | Straight into the file it is given, or dropped. |
