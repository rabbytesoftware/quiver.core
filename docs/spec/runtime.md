# Quiver — Runtime Module

## Overview

Runtime is a submodule of the Wizard. It is pure infrastructure for spawning and controlling OS processes — it has no knowledge of Asynx, namespaces, arrows, or domain concepts. The Wizard's step handlers (RunStep, SignalStep) call into Runtime; Runtime hands back a `Process` handle, and a `Program` handle for a program that was started earlier.

Runtime is **stateless**. It does not maintain a process table, does not assign keys, and does not track namespace-to-process mappings. Each `Start` call returns a fresh `Process` whose lifetime is owned entirely by the caller (the step handler). When a step ends, its process handle goes out of scope.

Saving is **not** Runtime's concern. The app layer (`internal/app/repositories/runtime/`) writes `Execution.PID` and `Execution.StartedAt` into the `ArrowRuntime` asynx aggregate via the `RecordPID` event-sourced command, and on startup hands them back through `Wizard.Resume`. Whether that program is still ours and still alive is decided here. See [PID Persistence and Crash Recovery](#pid-persistence-and-crash-recovery).

The internal layers under `internal/engine/wizard/internal/runtime/`:

| Layer | Path | Role |
|-------|------|------|
| Facade | `runtime.go` | Public `Runtime` interface — `Start`, `Take` |
| Process | `internal/process/` | Per-process lifecycle: pipes, output capture, Stop/Kill/Interrupt, Wait. `process.go` is the only way in, also to `Program` |
| Program | `internal/process/internal/program/` | A program known by its pid and start time: signal it, wait for it, follow it. Is handed the signalling by `process.go` |
| Start | `internal/process/internal/program/internal/start/` | Reads start times and compares them |
| Group | `internal/process/internal/program/internal/group/` | The members of a program's process group, and whether any of them runs |
| Tree | `internal/process/internal/tree/` | Windows only: ends a program and everything it started |

The `internal/models/` subpackage holds `Config`, `Status`, and process-level sentinel errors.

---

## Public API

The Runtime interface is intentionally minimal. The Wizard (and only the Wizard) imports it.

| Method | Purpose |
|--------|---------|
| `Start(ctx, *Config) → (Process, error)` | Spawn an OS process; returns a started handle (the constructor calls `cmd.Start` before returning). |
| `Take(ctx, pid, startedAt) → (Program, error)` | Take a program by its pid and start time. `ErrProgramGone` when it has ended or the pid is another program's, `ErrStartUnknown` when the pid is alive but no start time was saved. A look that fails for another reason (the system can't be read) says nothing about the program: it is taken, and every signal and wait looks again. |
| `NewConfig([]string) → *Config` | Helper that returns a `Config` with sensible defaults. |

There is no `Get` builder, no `GetByKey`, no `Shutdown`. The Wizard owns its own `Shutdown(ctx)` and uses the per-process `Stop` / `Kill` methods plus context cancellation to terminate work.

### Why `Take` exists

`Start` returns a `Process` whose `Stop`/`Kill`/`Interrupt` operate on an in-memory handle. A `_stop` is an execution of its own and holds no such handle, and after a Quiver restart the handle is gone although the program may still be alive. `Take` is the bridge: given the saved pid and start time it returns a `Program`.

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
| `BufferSize` | `int` | `200` (out) / `100` (err) | Channel sizes for `StreamOutput`/`StreamError`. |
| `ShellWrap` | `bool` | `false` | When true, command is wrapped in the platform shell — see [Shell Wrapping](#shell-wrapping). |

`Validate()` returns `ErrEmptyCommand` for an empty argv and `ErrInvalidTimeout` for any negative duration.

---

## Process Interface

Returned by `Runtime.Start` already in the `running` state — the constructor (`newProcess` → `startCommon`) calls `cmd.Start()` before returning. There is no separate `Start` method on `Process`.

| Method | Returns | Notes |
|--------|---------|-------|
| `ID()` | `string` | Random UUID v4 (`uuid.New()`), assigned in `newBaseProcess`. Opaque to callers. |
| `PID()` | `int` | `cmd.Process.Pid`; `0` if `cmd.Process` is nil. |
| `StartedAt()` | `string` | The start time read right after the start; empty if it could not be read. Opaque, only `Take` reads it. |
| `Status()` | `Status` | Current status — see table below. |
| `Done()` | `<-chan struct{}` | Closes when the wait goroutine finishes. |
| `Stop(ctx)` | `error` | SIGTERM (Unix) / `Process.Kill` (Windows). |
| `Kill(ctx)` | `error` | SIGKILL (Unix) / `Process.Kill` (Windows). |
| `Interrupt(ctx)` | `error` | SIGINT (Unix) / falls back to `Kill` (Windows). |
| `Wait(ctx)` | `error` | Blocks on `Done()` or `ctx.Err()`. |
| `Close()` | `error` | Closes the output handler's channels (idempotent). |
| `ExitCode()` | `int` | `-1` until the wait goroutine sets it from `cmd.ProcessState`. |
| `Output()` / `Error()` | `string` | Accumulated stdout / stderr. |
| `StreamOutput()` / `StreamError()` | `<-chan string` | Per-line streaming channels. |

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
    prepared --> [*]: pipe or Start error
    running --> stopping: Stop / Interrupt
    running --> killing: Kill
    running --> finished: process exits naturally
    stopping --> finished: SIGTERM honored / timeout
    killing --> finished: SIGKILL honored / timeout
    finished --> [*]: Close
```

The wait goroutine launched by `startCommon` is the single source of the `finished` transition. It calls `cmd.Wait()`, joins the stdout/stderr scanner goroutines, then under lock sets `exitCode` from `cmd.ProcessState.ExitCode()`, sets status to `finished`, closes the output handler, and closes the `done` channel.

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
| `Stop` | Ends the tree (below); status set to `stopping` to distinguish intent. |
| `Kill` | Ends the tree; status set to `killing`. |
| `Interrupt` | Falls back to `Kill`. |

If ending the tree fails, `cmd.Process.Kill()` ends the program alone.

### Ending a tree (`tree/tree.go`, build `windows`)

A shell-wrapped step is `cmd.exe /C <command>`: ending only `cmd.exe` would leave the program it launched running, with whatever it holds, such as an arrow's ui socket. Windows has no process groups, so `tree.Kill(pid)` walks from the top:

1. It ends the program and waits until it is gone. A program that is gone starts nothing any more.
2. Only then it lists the programs that name it as their parent, so the list is complete, and does the same with each of them.

`taskkill /T` lists first and ends afterwards, and misses what a shell starts in between. Every program is held open from before its end until its children are found, so its pid stays its own. A child counts only if it was started after its parent and before the list was made; otherwise its number, or its parent's, was given to another program. A program that can't be ended or opened doesn't keep the others from being ended.

A program whose parent ended by itself before (`start /b`) isn't reached: nothing links it to the tree any more. `taskkill /T` doesn't reach it either.

When a run's context is cancelled, the kill runs in a goroutine of `exec.CommandContext`. `Wait` therefore gives it up to 5 seconds before it returns: a Core that is shutting down must not exit while a tree is still being ended.

`isProcessGone(err)` recognises `os.ErrProcessDone`, `syscall.EINVAL`, and the strings "invalid argument" / "access is denied" / "process already finished" as benign races and converts them into a wait on `Done()` with the configured timeout.

---

## Shell Wrapping

`Config.ShellWrap` is a flag (not a builder method). When true, the command is rebuilt inside `newProcess` by joining the argv with spaces and re-wrapping:

| Build tag | Wrapper |
|-----------|---------|
| `darwin || linux` (`unix.go`) | `["sh", "-c", joined]` |
| `windows` (`windows.go`) | `["cmd.exe", "/C", joined]` |

The Wizard's run-step handler always sets `ShellWrap = true` so that `&&`, redirects, and other shell features in arrow commands work as authored.

---

## Program — a program known by its pid and start time

| Method | Behavior |
|--------|----------|
| `HasEnded(ctx)` | Whether the program has ended: on Unix once no member of its process group runs, on Windows once the process itself has ended. A zombie doesn't count as running. When the system can't be read, it hasn't ended. |
| `Signal(ctx, kind)` | Signals the program after checking that it is still the same one; `ErrProgramGone` otherwise, also when it ends between the check and the signal. On Windows a program of its tree that can't be ended is an error, even when the program itself has ended. On macOS a child that is being started in that very moment can miss the signal; it goes on, so the stop fails and can be repeated, and the signal is not sent again by itself. |
| `StopWithin(limit)` | Replaces the 30 seconds `AwaitStop` waits. The signal step passes its `timeout`. |
| `AwaitStop(ctx)` | Waits until the program has ended, looking every 100 ms; `ErrStillRunning` with the pid when the limit is over. |
| `AwaitEnd(ctx)` | Waits without a limit, looking once a second, also for a program that isn't Quiver's child. Returns the outcome `unknown` once it has ended, `cancelled` when `ctx` ended first. |

### Is it still the same program?

The system gives a pid to another program once the first is gone, so a pid alone says nothing. Start times are read with gopsutil, right after a start and at every look:

| OS | Saved start time | Same when |
|----|------------------|-----------|
| macOS, Windows | The system's own value in milliseconds | equal |
| Linux | `<boot id>/<seconds since the boot>` | same boot id, and at most 2 seconds apart |

On Linux gopsutil adds the time of the boot to the start, and that is computed from the clock and moves when the clock is set. The boot time gopsutil reports at the same moment is taken off again, so the clock cancels out; both values are rounded to seconds, hence the 2 seconds. Seconds since the boot repeat after a reboot, which the boot id (`host.HostID` of gopsutil, pointed at the boot id alone) rules out.

On Unix a look lists the members of the process group with their start times. The group is ours while at least one member is one that was seen before, at first only the saved leader. So a shell that ends before the program it started doesn't lose the program, and a group that merely has the same number is a stranger. When nothing proves that it is ours, it isn't: it is not signalled and does not count as alive. After a restart of Quiver a group whose leader has already gone can't be proven.

### Which programs run from a file

`Runtime.OpenedFrom(ctx, executables)` answers which of these files a program runs from, with the pid and start time `Take` needs. It is how the wizard finds an app that was opened without Quiver ([wizard.md](wizard.md#an-app-opened-without-quiver)).

A program that Quiver starts leads a process group of its own. One that something else started may be a member of a group it doesn't lead, such as that of a script or a desktop session. Then only the pid is signalled and looked at, never the group (`group.AddressOf`).

### Unix mapping (`unix.go`)

| `SignalKind` | `syscall.Signal` |
|--------------|------------------|
| `SignalKindGraceful` | `SIGTERM` |
| `SignalKindKill` | `SIGKILL` |
| `SignalKindInterrupt` | `SIGINT` |

Every program is started in a session of its own and so leads its process group. The signal goes to the group: the shell of a step and whatever it started.

Invalid PIDs (`pid <= 0`) and unknown kinds return errors before the syscall.

### Windows mapping (`windows.go`)

Windows has no SIGTERM equivalent. All three kinds (`Graceful`, `Kill`, `Interrupt`) end the whole tree (see "Ending a tree"), like the signal to the group on Unix. The graceful intent is lost on Windows.

---

## isAlive

Whether a pid is in use, without saying by whom. `Take` asks it only for a pid saved without a start time.

| Build tag | Implementation |
|-----------|----------------|
| `darwin || linux` (`unix.go`) | `syscall.Kill(pid, 0) == nil`, with `pid > 0` guard. |
| `windows` (`windows.go`) | `OpenProcess`, then `WaitForSingleObject` without waiting. |

---

## Output Capture

`outputHandler` (in `base_process.go`) owns:

- A `bytes.Buffer` for accumulated stdout, another for stderr.
- A bounded `chan string` for live stdout lines, another for stderr.
- A close gate (`closed` + `closeMu`) so concurrent writes after `close()` are dropped silently.

Buffer sizes default to 200 (out) / 100 (err); `Config.BufferSize`, when positive, overrides to `BufferSize` and `BufferSize / 2` respectively. When a channel is full, the line is dropped and a `slog.Warn` is logged — backpressure is never applied to the OS process.

The two scanner goroutines use `bufio.Scanner` with a 10 MiB max-token buffer, sufficient for long log lines without unbounded growth.

`Close()` closes the channels exactly once. The wait goroutine also calls `close()` on the handler when the process exits, so external `Close()` calls are usually redundant but always safe.

---

## Build-Tag Pattern

Platform-specific code lives in pairs of files:

| Pair | Unix file (`darwin || linux`) | Windows file |
|------|-------------------------------|--------------|
| Process struct & lifecycle ops | `process/unix.go` | `process/windows.go` |
| Ending a program with what it started | the process group, `process/unix.go` | `tree/tree.go` |
| `isAlive` and `signalPID` | same `process/unix.go` | same `process/windows.go` |
| The members of a program and whether any runs | `group/group_unix.go` | `group/group_windows.go` |

What a start time is, and when two are the same, is in `start/start_linux.go` and, for `darwin || windows`, in `start/start_other.go`. Linux and Darwin share `unixProcess`. The shared implementation lives in `process/base_process.go` (no build tag).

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
| `ErrProgramGone` | `Take`, `Program.Signal` | The program has ended, or its pid belongs to another program. |
| `ErrStartUnknown` | `Take` | The pid is alive but was saved without a start time. |
| `ErrStillRunning` | `Program.AwaitStop` | The program was still running when the wait was over. |
| `ErrUnsupportedOS` | facade `New` | `runtime.GOOS` not in `{darwin, linux, windows}`. |

Windows `signalPID` returns a free-form error for unknown kinds rather than `ErrInvalidSignal` — callers should not rely on `errors.Is` for that path on Windows.

---

## PID Persistence and Crash Recovery

Runtime itself does not persist anything. Saving is the app layer's, in `internal/app/repositories/runtime/`.

### Where the PID lives

The PID and its start time (`StartedAt`) are fields on `domainRuntime.Execution`, which is the in-flight execution embedded in the `ArrowRuntime` aggregate. That aggregate is owned by an asynx event store keyed on `domain.Namespace`. In a typical filesystem deployment, the asynx persistence layer writes events under the user data directory (e.g. `~/.quiver/asynx/...`). The exact path and format are asynx's concern — Runtime does not see them.

### How the PID is recorded

```mermaid
sequenceDiagram
    participant RunHandler as wizard run handler
    participant Runtime as runtime.Runtime
    participant Drain as app drainExecution
    participant Asynx as asynx[ArrowRuntime]

    RunHandler->>Runtime: Start(ctx, config)
    Runtime-->>RunHandler: Process (running, PID set)
    RunHandler->>RunHandler: Emit(EventKindPID, proc.PID(), proc.StartedAt())
    RunHandler->>Drain: event delivered via Execution.Events
    Drain->>Asynx: Send(RecordPID{Namespace, PID, StartedAt})
    Asynx-->>Asynx: persist event, update Execution.PID, StartedAt
```

`run.handler.Execute` calls `req.Emit` with `EventKindPID` immediately after `runtime.Start`. The wizard's `drainExecution` loop translates that into a `RecordPID` command on the asynx aggregate. From that moment the PID is durable.

### How recovery uses it

`runtimeRepository.Start(ctx)` (called once at app startup) invokes `RecoverTransients`, which:

1. Lists every persisted Arrow.
2. For each, preloads the `ArrowRuntime` aggregate from asynx.
3. Switches on `rt.State`:

| Saved state | What happens |
|-------------|--------------|
| `running` | The program of a method that ran beside the arrow is ended, and that run is `cancelled`. Then `Wizard.Resume` takes the arrow's program back, and its execution is drained like any other |
| `stopping` | `RecoverInterrupted` puts the run that was being stopped back (`running`), then as above; `ready` when no program was saved |
| `installing`, `uninstalling`, `updating` | The saved program is ended first, when it is still the same one by its start time (`Wizard.EndProgram`), then `RecoverInterrupted`: `absent`. One that can't be ended, or was saved without a start time, is named in the log |
| `draining` | `RecoverInterrupted`: `ready` |
| `absent`, `ready`, `detached`, `removed`, `outdated` | nothing |

What the resumed execution reports decides the rest:

- **The program lives** → nothing is written, the arrow stays `running` with the same program and can be stopped. When the program ends, the run ends with the outcome `unknown`: Quiver isn't its parent, so the exit code can't be known.
- **The program is gone** → the execution ends at once, with `unknown`, and the arrow is `ready`.
- **It can't be followed** (saved without a start time by an older Quiver, or a run with an interface) → `RecordDetached`. A stop ends its program like that of a running arrow, but never one without a start time: the pid may be another program's by now. That stop fails, says so, and the arrow stays `detached`.

### How a stop finds its program

`BeginStop` copies the pid and start time of the running execution to the stop, and keeps that execution in `Execution.Stopping`. The wizard asks the run for its program first ([wizard.md](wizard.md#which-program-a-stop-takes)) and uses these when this Core didn't start it. The signal steps and the wait after them work on that one handle.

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
    Wizard->>Wizard: shutdownOnce: cancel shutdownCtx
    Wizard->>ProcCtx: cancellation propagates
    ProcCtx-->>Wizard: per-step goroutines unwind
    Wizard->>Wizard: WaitGroup.Wait
    Wizard-->>RuntimeRepo: nil or ctx.Err()
    RuntimeRepo->>RuntimeRepo: drainWg.Wait
    RuntimeRepo->>RuntimeRepo: axRuntime.Shutdown
```

Cancellation reaches a live `Process` through Go's standard `exec.CommandContext` — that is what Runtime currently uses (`exec.CommandContext(ctx, ...)` in `newBaseProcess`). When the context cancels, Go's stdlib delivers `os.Kill` (SIGKILL on Unix) to the process. There is **no** SIGTERM-then-grace-then-SIGKILL escalation at the Runtime level today; graceful stop is opt-in via an explicit `Stop` call (e.g. through a `_stop` method's SignalStep) before shutdown.

The app layer's SIGTERM/SIGINT handler — which routes to `runtimeRepository.Shutdown` — is documented in [subscriptions.md § Shutdown](subscriptions.md#shutdown--app-layer-sigterm-handler).

---

## Cross-References

- **Wizard** ([wizard.md](wizard.md)) — Runtime's only consumer. The wizard's run-step handler builds `Config`, calls `Start`, emits the PID event, and waits. For a `_stop` and for `Resume` the wizard calls `Take`.
- **Subscriptions** ([subscriptions.md](subscriptions.md)) — App-layer SIGTERM/SIGINT handler that drives shutdown into `runtimeRepository.Shutdown` → `wizard.Shutdown`.
- **Domain** ([domain.md](domain.md)) — `ArrowRuntime`, `Execution.PID`, `ArrowStateDetached`, `ArrowStateRunning` and the state-machine transitions referenced by `RecordDetached` and `RecoverInterrupted`.
- **Step domain** (`internal/domain/runtime/step/`) — `SignalKind` constants (`Graceful`, `Kill`, `Interrupt`) consumed by `Program.Signal`.

---

## Summary

| Aspect | Reality |
|--------|---------|
| **Role** | Wizard submodule — process spawn, output capture, signal delivery. |
| **Domain awareness** | None. |
| **In-memory tracking** | None. No process table; the caller owns every handle. |
| **Process identity** | Random UUID v4 (`ID()`); outside the handle the OS pid with the start time. |
| **PID persistence** | Owned by app layer via asynx `RecordPID` event on `ArrowRuntime`. |
| **Crash recovery** | App layer hands the saved program to `Wizard.Resume`; Runtime decides whether it is ours and alive, and follows it. |
| **Platform support** | `darwin`, `linux` (shared `unixProcess`), `windows` (separate). |
| **Signal API** | Per-handle `Stop`/`Kill`/`Interrupt`; `Program.Signal` for a program known by pid and start time. |
| **Graceful shutdown** | Not built into Runtime. Step handlers receive context cancellation; orderly stop is achieved via an explicit Stop step in the arrow's `_stop` method. |
| **Shell wrapping** | `Config.ShellWrap` flag → `sh -c` (Unix) or `cmd.exe /C` (Windows) chosen by build tag. |
| **Output** | Buffered + per-line streaming channels with drop-on-full back-off. |
