# Quiver — Runtime Module

## Overview

Runtime is a submodule of the Wizard. It is pure infrastructure for spawning and controlling OS processes — it has no knowledge of Asynx, namespaces, arrows, or domain concepts. The Wizard's step handlers (RunStep, SignalStep) call into Runtime; Runtime hands back a `Process` handle, and a `Program` handle for a program that was started earlier.

Runtime is **stateless**. It does not maintain a process table, does not assign keys, and does not track namespace-to-process mappings. Each `Start` call returns a fresh `Process` whose lifetime is owned entirely by the caller (the step handler). When a step ends, its process handle goes out of scope.

Saving is **not** Runtime's concern. The app layer (`internal/app/repositories/runtime/`) writes `Execution.PID` and `Execution.StartedAt` into the `ArrowRuntime` asynx aggregate via the `RecordPID` event-sourced command, and on startup hands them back through `Wizard.Resume`. Whether that program is still ours and still alive is decided here. See [PID Persistence and Crash Recovery](#pid-persistence-and-crash-recovery).

The internal layers under `internal/engine/wizard/internal/runtime/`:

| Layer | Path | Role |
|-------|------|------|
| Facade | `runtime.go` | Public `Runtime` interface — `Start`, `Take` |
| Process | `internal/process/` | Per-process lifecycle: Stop/Kill/Interrupt, Wait, and in `internal/hold` the file a program prints into. `process.go` is the only way in, also to `Program` |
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
| `OutputPath` | `string` | empty | The file the program prints into, normal and error output alike. Empty throws it away. |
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

The wait goroutine launched by `startCommon` is the single source of the `finished` transition. It waits until nobody holds the output any more, calls `cmd.Wait()`, then under lock sets `exitCode` from `cmd.ProcessState.ExitCode()`, sets status to `finished`, and closes the `done` channel. The shell of a step is only reaped then, so its pid can't be given to a stranger while a signal may still go to its group.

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

What such a program prints isn't Quiver's to read. `Resume` takes up the output of the run before only for a run that has steps, so an open app never makes old output look live.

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

## What a Program Prints

A program prints into a file, both kinds of output alike, and Core holds no end of it. With a pipe of Core's, a program that prints would be ended by its next line once Core is gone, and couldn't be taken back after a restart.

**The file** is the wizard's (`wizard/internal/output`), in `<logs dir>/output`. Every run of a method has one of its own, `<12 hex of the namespace>.<12 hex of the method>.<offset>.log`, the hash as in the socket names of [surface.md](surface.md), and all steps of the run print into it. The file of the run before is removed then. On Windows that is refused while a program that was left behind still has it open; the two don't meet, and the file goes with the next run or with the arrow. Forgetting the runtime removes all files of the arrow. A switch to another version moves them to the new name before that, and goes on with it when it is done again; what can't be noted or renamed then (a full disk, or on Windows a file that somebody has open) is lost with the old name; of an arrow that isn't installed they are removed, like its last run.

Beside it lies a note, `<namespace>.<method>.json`: which file is the newest run's, the id of that run (none in a note from before the id was kept), the offset it begins at, and the values that are secret in it. The offset goes on from run to run and over a cut, so an offset a client has means one place or none. The secrets are the run's own, so they are known as long as its text is, whatever the row says by then: a stop or a crash of Core changes nothing. If the manifest can't be read when a run begins, the values of all its variables are taken for secrets.

A method that runs beside its arrow has an output of its own, with the secrets of both runs.

Files are 0600 in a folder of 0700: what a program prints is kept as it is, and `events.db` holds the same values.

**A step lasts as long as anybody holds its output** (`process/internal/hold`). So `server &` keeps the step open until the server ends, and `server >/dev/null 2>&1 &` doesn't. On Windows a program that is left behind holds it in either case, as it would a pipe: it inherits what its shell had, wherever it prints itself. How that is known:

| System | How |
|---|---|
| Linux, macOS | The file is locked with `flock` before the program gets it. Such a lock belongs to the opening, and everybody who inherited it shares it. Core closes its own and waits for the lock on a second opening. When the lock can't be had, it is printed all the same and the step ends with its shell |
| Windows | Core asks every 250 ms to open the file without allowing others to write, which Windows refuses while somebody has it open for writing |

Who only reads the file holds nothing.

**The limit** (`limit`, 8 MB). While a run is on, also one that was taken back after a restart, the wizard looks every second (`lookEvery`) and cuts a file above the limit in place down to its last 1 MB (`tail`), from the start of a line on, and never from within a secret on. A program that prints a lot within a second is over the limit for that long. What is kept counts, not the size of the file. On Linux and macOS the program appends, so the file is emptied and the tail put back at its end; a line that is printed in the very moment of the cut may be lost or come before older ones. On Windows the old part of the file is freed where it is (a sparse file, `FSCTL_SET_ZERO_DATA`), and the note says how much (`freed`): a program can't be given append access there, since those of Git and MSYS fail with it, so each one writes on at its own position. The size the file shows only grows then; what it takes on disk doesn't, except on a file system without sparse files. The reader begins where the kept part does. The note is written before the file is cut and never put back: should Core be killed in between, or the cut fail, the old text is still there, but the note doesn't turn an offset back and no zeros are read. Only a cut that is broken off between the emptying and the putting back, on Linux and macOS, loses the tail and gives its offsets out again. Nobody looks while Core is down, or at a program Core couldn't take back (`detached`).

**Reading** (`wizard.ReadOutput`) opens the file anew each time, from an offset on, and holds nothing in between. A caller may let it wait: it then looks four times a second, until there is something new, the run ended or the caller left. The secrets of the run are taken out here, also where a part begins or ends within one. The contract is in [http-api.md](http-api.md).

**Without the file the program runs all the same.** When it can't be made or opened (no rights, a full disk), what is printed is thrown away, Core's log says so, and the step ends with its shell. A probe (`preinstalled`) has no file at all.

On Linux a script that writes to `/dev/stderr` or `/dev/stdout` by path opens the file anew and empties it. `>&2` doesn't.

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
| **Role** | Wizard submodule — process spawn, signal delivery. |
| **Domain awareness** | None. |
| **In-memory tracking** | None. No process table; the caller owns every handle. |
| **Process identity** | Random UUID v4 (`ID()`); outside the handle the OS pid with the start time. |
| **PID persistence** | Owned by app layer via asynx `RecordPID` event on `ArrowRuntime`. |
| **Crash recovery** | App layer hands the saved program to `Wizard.Resume`; Runtime decides whether it is ours and alive, and follows it. |
| **Platform support** | `darwin`, `linux` (shared `unixProcess`), `windows` (separate). |
| **Signal API** | Per-handle `Stop`/`Kill`/`Interrupt`; `Program.Signal` for a program known by pid and start time. |
| **Graceful shutdown** | Not built into Runtime. Step handlers receive context cancellation; orderly stop is achieved via an explicit Stop step in the arrow's `_stop` method. |
| **Shell wrapping** | `Config.ShellWrap` flag → `sh -c` (Unix) or `cmd.exe /C` (Windows) chosen by build tag. |
| **Output** | A file for each method, which the program holds itself. |
