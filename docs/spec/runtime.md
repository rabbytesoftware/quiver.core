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
| Browser | `internal/browser/` | Tells whether a process is the person's default browser, which no arrow keeps or ends |
| Command | `internal/command/` | The program a command line names |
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
| `IsRunning(ProcessID) → bool` | Whether that very process runs. |
| `Identify(pid) → ProcessID` | Who has the number now. `ErrNobody` means that it is free; any other error is somebody who can't be read. |
| `BeganAt(pid) → (Time, error)` | When the process that has the number began, by the clock. `ErrNobody` only when the system says that there is none or that it has ended; an answer that can't be read is another error. |
| `TakenSince(pid) → (Time, error)` | A number that was saved before then has been given anew: the start of process 1 on Linux, which is that of the machine or the container, the start of the process elsewhere. |
| `Successors(Process) → ([]Entry, error)` | Who runs in the group of a process and began after the first one of its run. Nobody when that began before the machine started, on Linux before process 1 did, and nobody on Windows. On Linux it is an error, and nobody is taken up, when process 1 can't be read, as under `hidepid`. |
| `PlacesOf(pid) → []string` | The absolute paths a process can be known by: those among the arguments of its command line, and the folder it works in, which Windows doesn't say. |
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
| `Timeout` | `time.Duration` | `0` (none) | Not enforced here: the Wizard puts it on the context. |
| `Output` | `*os.File` | `nil` | Where the process prints, normal and error output alike. Nil drops it. See [Output](#output). |
| `Record` | `func(Process) error` | answers nil | Told who the program is before it runs. An error ends it. |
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
| `Left()` | `[]ProcessID` | Who still runs once the wait is over: whom the step goes on without, or who couldn't be killed. |

**In `_execute` a program is over when its first process has ended and nobody of its family is left.** A shell that leaves its program in the background (`server &`, `start /b`) and a launcher that ends once its program runs don't end the step: the arrow is running until the last of them has ended, a stop reaches them, and the exit code is still the one of the first process. When the first process ends and others go on, the row names one of those, so what Core has on record always runs.

One goroutine waits for all of it, sets the exit code and closes `Done`. It waits for the first process without taking its exit status away, so the number can't be used again while the family is read for the first time (`awaitFirst`, one file for each system). On macOS the note of an end can come before the list of processes shows it, so there `awaitFirst` also waits until the ended one has its status. What it is told is not asked again: from then on the first process doesn't count and isn't among those left, whatever the list says, and its exit code is always collected. After that it looks every 100 milliseconds whether a process it knows still runs, and asks the system for the family once a second, or as soon as none of them runs.

**Every other method waits for what a step left behind, but not without an end.** An uninstaller often hands over to a copy of itself, so ending with the first process would be too early. An installer may leave a service running for good, so waiting for all of them would never end. `Config.Patience` is the time a step waits after its first process has ended: 30 seconds, one constant in `wizard.go` that is handed down to the runner, and zero, which is no limit, for `_execute`. The step's own `timeout` still counts, so it never waits longer than that.

- What still runs after that is left alone. It isn't ended, it doesn't count, the log names its number and its name, and the method goes on with the exit code of the first process. That is so too when the `timeout` runs out during this wait. A `timeout` that runs out while the first process still runs is a failure and ends the program, as before.
- A person who cancels the run during this wait ends all of the program. Core that ends or updates itself leaves it alone, as the 30 seconds would have, and a step whose first process ended with 0 is recorded as completed. No further step begins, and the run itself is recorded as cancelled, also when that process ended with another code. The two are told apart by the cause of the context: `shutdown.Group` cancels with `shutdown.ErrEnding`.
- Whether the first process still runs is asked and then acted on, and it may end in between. So where the program may go on without Core, the first process is ended alone, and how it ended decides: by `SIGKILL`, and the whole program is ended; in any other way, and the rest is left alone. On macOS and Linux its status says so, which stays readable until it is collected. On Windows it is an exit code only Core ends programs with. Windows refuses to end one that is ending by itself, so after a refusal too it is waited for before anything is decided.
- An app the arrow has on the machine, and what that app started, doesn't hold the step at all (`Config.IsApart`). The shelf names it (`Expected`): the app it placed before, and each declared desktop entry whose program is there by then. An entry with `path: auto` is known only after it was placed, so the first install of such an arrow waits the 30 seconds when its installer opens the app. The app is found as a running one afterwards ([wizard.md](wizard.md)).

**A program does nothing before Core knows it.** `Start` identifies it, holds it and hands its number to `Config.Record`, and only when that has answered without an error the program may run. The run handler sends the number as an event and waits for `Event.Answer`, which the runtime repository gives once the row has it (`drain.go`, and `siderun` for a method beside the arrow). When the number can't be saved, or Core is gone before, the program ends without having run. A step's `timeout` begins when the program may run (`Config.Within`), so a Core that is busy saving takes nothing from it.

- On macOS and Linux the shell of the step waits for a line on a descriptor that Core holds, closes it and then runs the command. Number, parent, group, descriptors and environment are the ones the command would have had; only the arguments of the shell itself show the wait, and a line number in a message of the shell is one higher. When Core is gone the descriptor ends, and the shell with it. A program that is started without a shell isn't held: only tests start one.
- On Windows it is created suspended and inside a job without a name, which ends it when Core's handle is gone, so a Core that is killed at any moment leaves nothing behind. It is then put in its named job as well, which nests in the first. Once it is recorded it is resumed, and the job without a name lets it outlive Core. Everything else about its creation is what `os/exec` does: the command line, the environment sorted by name, only its own three handles, the work folder and no window. Only a program that is named without its ending isn't looked for, because a step always starts the shell.

When the context a program runs within ends, the process's own `kill` is called, which ends the whole program through the same `Program` that a stop uses. A signal step says how a program is asked to quit; a context that ends is not a question. A program that was killed is followed to its end for 5 seconds more (`killPatience`). A kill that fails is logged, and whoever is still there then is what is left. Waiting for a program is through only when its kill is. A first process whose end wasn't told by then is collected later, and its exit code stays unknown. A program that can't be identified after its start is ended too; it never ran.

---

## Program

A program is a process and what it started. `Program` answers for all of it.

- `Look()` reads the family anew, and once more when it found nobody: a process that starts another one and ends while the system's list is read leaves neither of them in it. A program that hands over again and again, faster than Core looks, can still be missed. So can one whose earlier process was collected before the second look, as happens to those Core found after a restart: nothing then says that the one in the group belongs to it. Apart from `NoteFirstOver` it is the only one that changes what is known: who belongs to the program, who is spared, whether it is the browser. Everything below only answers from the last look.
- `NoteFirstOver()` says that the end of the first process was told, so no look counts it any more.
- `Signal(ctx, kind)` signals what is left of the program, and says `ErrNotRunning` when nothing is. The context bounds it.
- `AwaitEnd(ctx, patience)` waits until nothing is left. After a `kill`, whoever a look still finds is killed again, because a process that was just being started may have missed the first one. That was seen on macOS. It says `ErrStillRunning` when the patience is over and the error of the context when that ended first.
- `Left()` is what is left: the process itself, or one of those that belong to it, and nil when the program is gone.
- `Linger(ctx, every, patience, moved)` follows the program like `Follow`, for `patience` at most.
- `Present()` is everybody who still runs, those that don't count too.
- `Rest()` describes who is left, and `Without(isApart)` is the same program without those processes and what they started.

The row keeps who the program is, not only which process runs (`domain/runtime.Family`): the group, the first process (`First`, set as soon as another one is named), what is the arrow's own (`Own`, its folder and the app it placed elsewhere, both compared with their links resolved), whether the arrow is the person's browser itself (`IsBrowser`) and which processes are left alone (`Spared`). A stop and a Core that was restarted open the program from the row, so they need all of it.

### macOS and Linux

A process Core starts leads a session of its own, and with it a group of its own, and what it starts is in both. The terminal Core was started from isn't theirs, so reading from it or writing to it can't stop them (`SIGTTIN`, `SIGTTOU`). Its first process can be gone while others of the group still run, so the group is what counts as the program.

A group's number can be used again as well, so it is signalled only under one rule: **a process of the group that Core has verified still runs and is still in it.** While one member lives, the system gives the group's number to nobody else. The list of verified members is read again before each signal and with every look while waiting, so a program that hands over from one process to the next stays known. When no verified member is left, nothing is signalled, also when a group with that number exists. Each process is known once, by number and birth, however often Core looks and also when the group isn't known, so each is signalled once.

An app the system opened may not lead a group. Then only the process itself is signalled.

A process that leaves the group on purpose, with `setsid` for example as a daemon does, isn't part of the program any more. Core doesn't see it: the step can end before it does, and a stop doesn't reach it. An arrow that starts such a process has to end it with steps of its own.

### The person's browser

An app that opens a web page starts the browser below itself when the browser wasn't running. Then the browser is in the app's group or job, and it would keep the arrow running and be ended with it. So **the person's default browser and everything it started don't count, and are never signalled**: not by a stop, not by recovery, not when Core ends. The others of the group are then signalled one by one, and Core looks again until nobody new is there. A program that starts others faster than that is not chased for ever: the rounds end with the patience of the stop or the step, 30 seconds unless the manifest says otherwise. What is left then counts as still running, and `End` goes on to `kill`, which has a limit of its own.

**Once left alone, always left alone.** Whoever was found to be the browser, and everybody seen below it, is kept with number and birth as `Spared` on the row. A person who changes their default browser meanwhile, or a viewer that outlives the browser that opened it, changes nothing about that, and neither does a restart of Core. A process that is new counts by what it is when it is first seen.

`internal/browser` owns the question and has one interface: `Is` this process the person's browser, is its program named in a command (`IsNamedIn`), and who `Among` these belongs to it. The system is asked for the default browser when a run starts and then at most once a minute, and all runs share the answer. Two exceptions keep an arrow whole:

- **The arrow is that browser.** It is decided when the run starts, from its command, or when the first process turns into it, and stays on the row. Only a program the command launches counts (`command.Launched`): the word in the place of the command, behind assignments, and behind the programs that run another one with their own options (`env`, `nohup`, `setsid --wait`, `timeout 10`, `flatpak run`, `start ""`), also behind `cd x &&`, out of a variable, and in a command handed to another shell. Comments and here documents of a Unix shell launch nothing. An argument of anything else never does, whatever it names: `echo firefox`, `which firefox`, `rm -rf chrome`, `./app --browser firefox`. A page that is only opened, with `xdg-open` or `start https://…`, names no program and doesn't make the arrow the browser.
- **It is the arrow's own.** A program in the arrow's folder, or the app the arrow placed, always counts, whatever it is called.

| System | How the browser is found |
|--------|--------------------------|
| macOS | Not needed. `open` hands the page to the system, which starts the browser outside the group |
| Windows | The program registered for `https` (`AssocQueryString`), by its whole path. A browser from the Store is started by the system, outside the job |
| Linux | The default for `x-scheme-handler/http` in the desktop's lists, see below |

On Linux the lists are read in the order of the specification: `$XDG_CURRENT_DESKTOP-mimeapps.list`, then `mimeapps.list`, in the folders for configuration and then in those for data. The first `.desktop` file that exists is the browser. When no list names one, the only one that says it opens web pages is taken. A process is that browser when one of these is true:

| Sign | Covers |
|------|--------|
| Its control group is the scope of that Flatpak or Snap (`X-Flatpak`, `X-SnapInstanceName`) | Browsers from a store, on a desktop with a systemd user session |
| It carries `GIO_LAUNCHED_DESKTOP_FILE` with that file, and its own number beside it | What GNOME's and GTK's own functions started |
| Its program is the one `Exec` names, links followed, or lies in the same folder, unless that folder is on `PATH` or one of the system's own (`/usr/lib`, `/usr/libexec`) | Browsers whose `Exec` or link leads to the program itself |
| `Exec` names a script, and its program has the same file name as the script. The name a process gives itself isn't asked | Distributions that start the browser through a script of the same name |

A shell or an interpreter (`sh`, `python3`, `cmd.exe`, `rundll32.exe` and the like) is never taken for the browser by its path or its name, on any system, when the browser's entry starts with one. Then only the two certain signs count.

The last sign is a guess, so the log names the number and the path once. `xdg-open` counts as part of the browser while the browser is all it started, unless it is the arrow's own command.

**What isn't covered on Linux:** a script that stays as the browser's parent, or that starts a program of another name; another helper that stays and waits for the browser (`kde-open`, `gio`); a browser that isn't the default. Those count as part of the arrow. **Without a desktop's lists, on a server or in a container, nobody can tell, and everything counts.**

### Windows

Windows has no groups. The program is the process, its descendants, and whoever is in its Job Object. The job is named after the first process and holds what that process starts, so a process stays known when the one between it and the first has ended. The row keeps the first process for this: whoever opens the program later finds the same job, also when the row names another process by then. A program can start something outside the job, and then it is found as a descendant. If the job can't be made, the log says so and descendants are all there is.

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

## Output

A process gets one file for both kinds of output, opened for appending. It is the file the runtime repository opened with the transcript engine ([architecture.md §2](architecture.md#2-engine-catalog)) and handed down as `RunRequest.Output`. Core holds no pipe, so a process that outlives Core goes on printing, and nothing is dropped because nobody read it.

---

## Files for One System

| Package | macOS and Linux | Windows |
|---------|-----------------|---------|
| `process/` | `unix.go`; `darwin.go` and `linux.go` for `awaitFirst`, `awaitEndByItself` and `hasEnded`; `leash_unix.go` holds a program back and lets it run | `windows.go`; `leash_windows.go` holds a program back and lets it run, `spawned_windows.go` creates it inside a job, with `environment_windows.go` and `streams_windows.go` for what it is given |
| `job/` | — | `job_windows.go` |
| `browser/` | `darwin.go`; `linux.go`, `defaults_linux.go`, `key_file_linux.go`, `launcher_linux.go` | `windows.go` |
| `command/` | `unix.go` | `windows.go` |
| `program/` | `unix.go` | `windows.go`, `tree_windows.go` |
| `proclist/` | `darwin.go`; `linux.go`, `linux_stat.go`; `places_darwin.go`, `places_linux.go` | `windows.go`, `family_windows.go`, `places_windows.go` |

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
    Runtime-->>RunHandler: Process (running, with its identity)
    RunHandler->>RunHandler: Emit(EventKindPID, proc.Identity())
    RunHandler->>Drain: event delivered via Execution.Events
    Drain->>Asynx: Send(RecordPID{Namespace, ExecutionID, Process})
    Asynx-->>Asynx: persist event, update Execution and Process
```

`run.handler.Execute` calls `req.Emit` with `EventKindPID` and the identity immediately after `runtime.Start`. The drain in the runtime repository turns that into a `RecordPID` command on the aggregate. From that moment it is durable. When the step is over, `AdvanceStep` takes the process away again, so a row never names a process that has ended while its run goes on.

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
    Same -->|no| Next{does somebody go on in its place?}
    Next -->|no| Interrupted[RecoverInterrupted]
    Next -->|yes| Named[the row names them, then as a running one]
    Same -->|yes, with an interface| EndIt[end it]
    Same -->|yes| Follow[follow it again, same run]
    SameStop -->|no| Next
    SameStop -->|yes, with an interface| EndIt
    SameStop -->|yes| Adopt[stop.TakeBack: running again, with the run that was being stopped]
    EndIt --> Interrupted
    Changing --> Interrupted
    Changing -->|it can't be ended| Failed[AdvanceStep and EndExecution: failed]
    Lost --> Interrupted
```

| What was going on | What happens |
|---|---|
| Running, no interface | Followed again with the same run. Its output goes on, the limit on it is kept again, and Stop reaches it. |
| Running, with an interface | The process is ended and the run recorded as interrupted. Nothing can show that interface again. |
| Stopping, no interface | If the arrow's process is still there, the arrow is running again with it, and Stop can be pressed again. What its stop steps started is left alone: it may be saving something. |
| Stopping, with an interface | The process is ended. The arrow is stopped. |
| Install or update | The process of the step that ran is ended, with an interface or without one: nobody follows it any more, and it would go on writing into the arrow's folder. The row keeps its state until then. Then it is interrupted: `absent` after an install, `ready` after an update, because the files and the person's data are still there. |
| Uninstall | The process of the step that ran is ended in the same way, and then it is interrupted. The arrow is `ready`, for the same reason. The exception is an arrow the person did not install (`UserInstalled` is false on its row), which is a dependency being taken away: it is `absent`, so the next arrow that needs it installs it anew. |
| A method beside the arrow | Recorded as cancelled, and its process is ended. |
| Running or stopping, the process is gone, nobody holds the number of its group, and others of the group go on | A launcher ended while Core was away. Those that began after the first process of the run, with one among them that is the arrow's by its program, its folder or its arguments, are the program: the row names the oldest and is treated like the others above. On macOS and Linux only. On Windows the job is gone with Core's last handle on it, so nobody can tell who belonged to it. |
| The process is gone, or is another one | Interrupted. Nothing is ended. |
| An install, an update or an uninstall whose steps had all ended | Core was killed before it wrote the end. It is concluded as the success it was, once every row was looked at: the catalogue is stamped and `EndExecution` sent. |
| The row can't be read just now, or what recovery found can't be written | Looked at again when the job runner wakes, and before any order for the arrow. |
| Nobody can decode the row | Logged and left as it is. A download job of that arrow says what to do ([usecases.md § Crash recovery](usecases.md#5-crash-recovery)). |
| Saved by a version without births, and the number is in use by the arrow's program | It gets its birth and is treated like the others above. It is the arrow's when it started before the event that saved the number, that event wasn't one of a stop step, and it, or one it started, is a program from the arrow's folder or the app placed elsewhere, works in one of those folders, or has an argument that is an absolute path inside them, also through a link into them or out of them, like a script that an interpreter from elsewhere runs. Windows tells nobody where another process works, so there a script with a relative path stays one that nobody can tell. |
| Saved by a version without births, and the number was certainly given anew since, to one that isn't the arrow's | The number is free: interrupted, like one whose process is gone. So is a `detached` row. On macOS and Windows the system keeps when a process began, so one that began after the number was saved has it anew. Linux counts from its start and follows the clock of the machine, so there the number has to be saved before numbers began to be given, which is when process 1 began: the start of the machine or of the container. A clock that is set forward by more than the time from that start to the saving can't be told from a restart; one that was given again without a restart stays `detached` until that process ends. |
| Saved by a version without births, and nobody can tell, the system can't be read, or a stop step may have written the number | Marked `detached`, with the number and the arrow's folder kept. |

A process that can't be ended is named in the log. A running or stopping arrow is then taken back, so Stop can be tried. An install, an update or an uninstall ends as `failed` instead of interrupted: its step holds the reason with the number of the process, in the row's last return, where the person sees why and can end that process and order it again. Until that process is gone every order for the arrow is refused (`program_left`, from `internal/remnant`). The state is the one a failed run leaves: `absent` after an install, `ready` otherwise, also for a dependency being taken away. A method beside the arrow fails in the same way.

Before an install, an update or an uninstall leaves its row in any of these ways, it is recorded whether the arrow has an app now, by the same rule as for a run that Core sees end ([commands.md § `RecordApp`](commands.md#recordapp-arrowapp_recorded)).

A row that was running and is taken back doesn't change, so no event follows. Clients read it when they connect.

### Ports and services after a restart

Recovering the rows comes first. Then two things follow:

- **Ports.** A row that is taken back keeps the names of the ports its run opens, so following its process asks for them again and they stay open. The renewal of open ports starts once that is settled, so a server that went on never loses its port in between. Its first round closes every port the last Core left open that no run of this process needs. The one exception is a program with an interface that couldn't be ended: it is followed only after the wait for its end, and its ports open again then. It doesn't look at the rows, so a port whose arrow is unknown is closed too. It happens beside the start of Core, which never waits for a router.
- **Services.** A row that is taken back is still known as a service. One that Quiver started for an arrow that has ended is stopped. That is looked at once after the rows, and again after each process that was ended later (`WithLateEnds`, handed to `lifecycle.OnEndedLate`), because only then its row says that nothing needs its services.

`RecordDetached` clears the execution, and with it the names of the ports and whether the arrow was started as a service. Only a row whose process has no recorded birth ends there, and those were written before ports and services were recorded. So the ports of a detached arrow are closed although it still runs: Core can't tell when it ends, and an open port must never outlive the program behind it. A detached service is left for the person to stop.

Stop asks once more whose the number is. When it is the arrow's, it is stopped like any other; when it was given to another program since, the arrow has ended. Otherwise its program is never signalled: Stop runs the stop steps of the manifest and then waits for the number to be free. When it is, the arrow is `ready`. When it isn't, or when a step would send a signal, the stop fails with `ErrNotRecognised` and the arrow is `detached` again.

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

A context that ends reaches a process Core started through `exec.CommandContext`, which ends the whole program at once. There is no question before it: a program is asked to quit by a stop, and a shutdown of Core leaves a running arrow alone.

The app layer's SIGTERM/SIGINT handler — which routes to `runtimeRepository.Shutdown` — is documented in [subscriptions.md § Shutdown](subscriptions.md#shutdown--app-layer-sigterm-handler).

---

## Cross-References

- **Wizard** ([wizard.md](wizard.md)) — Runtime's only consumer. The wizard's run-step handler builds `Config`, calls `Start`, emits the PID event, and waits. The signal handler signals the target of its run. `IsSameProcess`, `Attach`, `Detect` and `EndProcess` are its answers about processes Core didn't start.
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
| **After a restart** | The app layer asks `Living`, and `Successor` when nobody lives; a program that goes on is followed again, a lost one is `RecoverInterrupted`. |
| **Signals** | Only through `Program`, which verifies what it signals. |
| **Systems** | macOS, Linux and Windows. |
| **Shell** | `Config.ShellWrap`: `sh -c` or `cmd.exe /C`. |
| **Output** | Straight into the file it is given, or dropped. |
