## 16:12Z
One point more, from golangci-lint on ef042e40: internal/api/v0/starting/starting.go:113, the switch over http.ConnState misses http.StateActive and http.StateIdle (exhaustive). Name them, or replace the switch by a question with a name.
The downloads part merges your result next: push as soon as it is green, and say FINISHED.

## 16:23Z
ef042e40 ran on a real Windows 11: 281 of 286 packages pass, no process was left behind. Two failed only because my copy lacked docs/. The other three:
W1 internal/engine/wizard/stop_test.go:67 TestStop_RunHasMoreSteps_NoneOfThemBegins: after the stop, rest.PIDs has one number (7952) where none is expected; rest.Started is empty as it should be. Find out what that number is: the first program announced twice, a child of it, or the second step's program begun without its start being told. If the product is wrong there on Windows, mend it; if a second announcement is right, the test says so. The rule holds everywhere: after a stop no step begins.
W2 lc runtime/internal/siderun/siderun_test.go:226: Stat on a closed file gives "The handle is invalid" on Windows, not os.ErrClosed. The test's fault: ask in a way that is the same on every system.
W3 internal/engine/manifold/resolver/resolvers: eight tests need the git program (constraint_test.go:290, 311, git_test.go:152 to 303) and fail where it isn't installed; adversarial_test.go:62 skips then. The eight do the same, through one function.

## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:30Z
Your question on runner/run.go:32: leave it, as you'd choose. The step is completed, the run Core cut short is cancelled, and what follows a run (exposing, recording the install) isn't known to have happened. One sentence about it where docs/spec describes a run's outcomes.

## 16:46Z
On 42e2580e, to be done:
- internal/engine/wizard/internal/runtime/internal/program/program.go:182-183: the guard inside the loop now has a body of two statements at the third level. Leave the loop with break, then Look and answer after it.
- commands/{clear_version_outdated,mark_version_outdated,record_preinstalled}_test.go (under internal/app/repositories/runtime/internal): the change of the import name touched these functions, so each now needs its parameter on a line of its own, and the comments above the changed ones go.
- internal/cli/daemon: `Say func(line string)` (daemon.go), `say func(line string)` (still_starting.go) and the function literals in their tests: one parameter a line. still_starting_test.go:32 is also one level too deep.

## 16:46Z
Your question on wizard_linux_test.go:59: mend it now, as you describe. The stand-in for the browser says that it runs, and the test waits for that. Look whether another test of this part waits for the parent to speak for its child in the same way.

## 17:16Z
A change to the protocol. After you wrote FINISHED or QUESTION, stay reachable: start one background command that fetches the -lead branch of this part once a minute and ends when its hash changes, or after three hours, and end your turn. When it ends with a change, read what was added to LEAD.md, set STATUS to WORKING and do it. (This loop is for the notes only; the rule against polling in tests stays.)

## 18:18Z
Points on f1d160b9.
1. base_process.go, `next`: when the process was killed the select may take the finished channel and answer nil. Answer `ctx.Err()` when `isKilled`, with a test that doesn't depend on which case is taken.
2. base_process.go:115: a program that can't be identified is ended by `cmd.Process.Kill` alone, and its children live on. End its group or job too.
3. internal/api/v0/starting/starting.go:113: the linter's finding (exhaustive).
Then FINISHED with the new hash.
Every fault that is found gets fixed, with a test, also a rare one. Nothing goes on a list of things known and left, except what the points here say to leave.

## 18:20Z
Point 3 of the last note is withdrawn: f1d160b9 already names all five states there. Points 1 and 2 stay.

## 18:27Z
On 114bc807: internal/engine/wizard/internal/runtime/internal/process/base_process_test.go:285, TestWait_ItsEndIsSeenBeforeItsTime_SaysWhetherWeEndedIt: the `if` inside `t.Run` inside `for` is one level too deep for a test. Cancel without the condition (a nil cause in the table can be its own case outside the loop, or a helper builds the context).

## 18:37Z
From a review of f1d160b9, on top of points 1 and 2. Fix each, with a test where it behaves.
4. base_process.go:261-276: after a kill, followAll follows with context.WithoutCancel and has no end. When one member can't be killed (a child run through sudo, one in uninterruptible sleep), `done` never closes, the goroutine and the job handle stay, Left() is nil when step/run/handler.go:71 reads it, and the output files of a program that still prints can be deleted. Bound the following after a kill with a patience that is handed in; when it is over, all.Present() is what is left.
5. engine/transcript/excerpt_test.go tests what is in transcript.go: put its four tests into transcript_test.go.
6. process/harness_unix_test.go holds two types: one file each.
Two more reviews are being read; their points may follow. Then FINISHED with the new hash.

## 18:38Z
From the second review of f1d160b9. Fix each, with a test.
7. engine/transcript/internal/archive/archive.go:174-176: when `nameLatest` fails during `Resume`, the run isn't held at all. printout.Resume only warns, so the program that still runs is followed with nothing trimming its file, reading and following answer "not recorded", NoteWriters gets ErrNoRun, and the sweep of the next start deletes files that may still be printed into. Hold the run in `latest` anyway, remember that it isn't named yet, and try to name it again on each Tick and Resume until it succeeds. A crash in between must still not lose the older run.
8. engine/transcript/internal/recording/trim.go, `noteDropped`: a note that failed is tried again only at the next trim. If the program then stays quiet and Core restarts, the answer says truncated:false for text that lost its start. Let Tick try again while something was dropped and the label doesn't say so.
One more review is being read (processes); its points may follow.

## 18:38Z
From the third review, read up to 53db9513 (points 1 and 2 are fixed there). Fix each, with a test. Paths under engine/wizard/internal/runtime/internal/ unless said.
9. process/base_process.go, `noteKilled` against `watchExit`: the kill race is still open. `isFirstOver` is stored only after awaitFirst returns, so when Core ends or the step's timeout fires between the exit and the store, everything left behind is killed: an installer that ended with 0 after starting the app has the app killed. In `noteKilled`, ask the system without waiting whether the first program has ended (waitid with WNOHANG|WNOWAIT, the zombie state on macOS, WaitForSingleObject with 0 on Windows). Test: a child that has exited and isn't reaped, with isFirstOver false.
10. command/launched.go, `launchesNothing`: a list of four words isn't enough. `echo firefox`, `which firefox`, `command -v firefox || ...; ./app` and `rm -rf chrome` still set IsBrowser, so nothing is spared and Stop can close the person's own browser. Decide by what is really launched: the word in the place of the command, after the wrappers that run another one, never an argument of something else. Not a longer list.
11. process/base_process.go, `watchExit`: a kill that failed is silent, its error goes only into the discarded result of cmd.Wait. Log it where it happens, with the program and the reason.
12. process/windows.go, `endUnidentified`: a grandchild whose parent has already ended is missed, and so is a child whose path can't be read, because List drops it. Hold the job before the program can start others, or find them in another way that misses neither.
13. app/repositories/runtime/internal/recovery_row.go `running` and commands/stop/begin.go: a row that an older Core wrote has a pid and no birth. An arrow that still runs after the update is recorded as detached; Stop without stop steps then answers ready while the program runs, and with a signal step it fails with "no process". Recognise such a program by what can be checked (it started before the row was written, and its program or folder is the arrow's) and take it back as running. When it can't be recognised, never signal it, and never say stopped while that pid still lives.
14. cli/daemon/stop.go, `holder`: with an older daemon that holds no core.lock, stopping when idle never stops it. Handle that daemon too, or say plainly why it wasn't stopped.
All three reviews are now in: points 4 to 14. Then FINISHED with the new hash.

## 18:51Z
One more, found while the download manager was tested.
15. When Core ends between the start of a program and the writing of its number, a program is left that nobody knows: it is never followed, stopped or shown. Close that window: a program does nothing before its number and birth are written. On Linux and macOS it can wait on a pipe that Core holds and end by itself when Core is gone before the word to go; on Windows it can be started suspended in a job that ends it when Core goes, and be let out of that rule once it is written. Choose the simplest way that works for `run`, services and background commands alike, and keep what a program sees (its descriptors, its parent, its group) as it is today. Test it by ending Core at that very point, on a signal and not on time.

## 18:56Z
On bf309385, to be done:
- internal/engine/wizard/internal/stopping/stopping.go, `whoeverHas`: every error of Identify is read as "nobody has the number". For a process that lives but can't be opened (Windows, access denied) the program is then empty and the stop says stopped while the pid lives. Only "not running" means gone; any other error keeps the number and fails the stop, with a test. `runtime.IsTaken` (runtime.go:147) reads the same error as free, so recovery does the same to such a row.
- internal/engine/wizard/internal/stopping/stopping_test.go:254: one level too deep for a test.
- internal/domain/arrow_test.go:41: the function you changed needs its parameter on a line of its own.

## 19:10Z
On 37aad7a6, to be done:
- internal/engine/wizard/internal/runtime/internal/process/leash_unix.go and leash_windows.go have no leash_unix_test.go and leash_windows_test.go beside them.
- process/base_process.go:161, `giveUp`: one level too deep.
- internal/engine/wizard/internal/models/execution_impl_test.go:176: one level too deep for a test.

## 19:41Z
From the first of three reviews of f7df2052; your points up to 15 are mended for this reader, the other two may add some. Begin with these.
16. internal/engine/transcript/internal/recording/trim.go:30-35: the older half is written before the current file is emptied. A Core that is killed in between serves the last half twice after its restart, without the oldest, and `truncated` can say false; when `empty` fails while Core lives, passage.go:132-136 answers the same text twice. Keep where the older half ends when it is written, so that reading and `Load` leave out what the current file still repeats. Tests: ended between the two, and `empty` that fails.
17. transcript.go, `cutToLimit`: naming a run and noting dropped text are tried on every tick, and each failure is logged, twice a second for as long as the disk is full. Say it once and again only after it worked in between, as `held.report` does.

## 19:43Z
From the second review of f7df2052, on processes. The new start holds on macOS and Linux as read: arguments, quoting, process id, exit code, a signal before the release, Core killed at each moment. The third review, of the rules, may add to it. Each with a test. P = internal/engine/wizard/internal/runtime/internal.
18. app/repositories/runtime/internal/recovery_row.go:28 with recovery_unidentified.go:88: `writtenAt` is the time of the row's last event, but `endBeside` runs first and writes one, so it is "now" and a number that was used again passes as the arrow's program. Take the time from the event that recorded the number.
19. (after 18) internal/engine/wizard/wizard.go:293, stopping/stranger.go: a process that began after the number was recorded can't be the arrow's program, but it is treated as one that can't be told, so after a restart of the machine the arrow stays `detached`, can't be stopped or updated, for as long as some service has that number. Such a number is free: the run was interrupted.
20. P/command/splitter.go knows no comments and no here documents: with `./app # opens in (firefox)`, or a line of a document that begins with `firefox`, Stop closes the person's own browser. Leave out what follows an unquoted `#` at the beginning of a word, and the bodies of here documents.
21. Windows, P/process/threads_windows.go:18: a Stop between the save and the resume makes the step report that it couldn't start. When the process has ended, go on to its exit as on the other systems.
22. Windows, P/process/base_process.go:146-148: when `Take` fails, the start fails; a warning isn't enough, because a Core killed before the resume leaves a suspended program that the recovery takes for a running one.
23. Your (a), a program that stays suspended when Core is killed before it is in its job. Windows can create a process inside a job: PROC_THREAD_ATTRIBUTE_JOB_LIST (0x0002000D, Windows 10 and later), with NewProcThreadAttributeList, Update and CreateProcess of the x/sys that go.mod has. Create it suspended in an unnamed job that ends with Core, put it in the named one (jobs nest), and take the flag away once its number is saved. The rest of the start stays as os/exec does it: command line, sorted environment block without doubles, only the handles that belong to it, the work folder, no window. In a file of its own with one job, tested for each of these. No search for suspended processes at the next start.
24. Your (b), a script run by an interpreter from elsewhere. A process belongs to the arrow too when an argument of its command line is an absolute path inside the arrow's own folders: `kern.procargs2` on macOS, NtQueryInformationProcess with ProcessCommandLineInformation on Windows, both in x/sys. For a script with a relative path the work folder decides: on macOS from the system as well; on Windows it needs the memory of another process, so there it stays a stated limit in docs/spec, and nothing is signalled that can't be told.
25. Your (c), a first process that ends between the question and the signal. Only where the program may go on without Core: end the first process alone, wait for it and read how it ended. Ended by itself: leave the rest. Ended by our signal: end the family. macOS and Linux by the status of its end, Windows by an exit code of our own.

## 19:44Z
From the third review of f7df2052, of the rules; with 16 to 25 this is all of it. Its point on comments and here documents is 20, for a shell; `cmd` has neither. W = internal/engine/wizard/internal.
26. W/sighting/belonging.go is new and imports two packages of one internal/ folder. `Belongs` and `isInside` go into sighting.go, which is named after its package, with their tests.
27. Four new test files have no source file beside them: in W/runtime/internal/process, dying_unix_test.go, quietly_over_test.go, undying_test.go and slow_to_die_unix_test.go. Their helpers go into process/mocks, one type in a file.
28. `Process.Started()` (process.go:10, base_process.go:231) has no caller outside the tests. It goes, from the interface, the implementation and docs/spec/runtime.md:86.
29. W/runtime/internal/process/leash_unix.go:19-48: what Core hands down has to reach the program as before. A program that is started without a shell now goes through /bin/sh: dash drops names a shell can't hold, macOS takes DYLD_* away, SHLVL and `_` appear, and an inherited QUIVER_GO is overwritten; with Config.Env the shell would also look the program up in another PATH than Go did. For a step, which had a shell before, let that one shell wait and then run the command, instead of a second one before it. For a program without a shell: if nothing in production starts one, say so and don't hold it that way; if something does, find a way that leaves the environment and the path alone. The word for the release is a line on the descriptor, not a variable. A test compares the environment with and without the wait.
30. Windows, process/base_process.go:164-175 with 127-128: `held.release()` closes the job before `endFirst`, which then ends a process that is ending already and answers "Access is denied", so the step says "can't be ended" beside the real reason. End first, then release.
31. internal/engine/transcript/internal/recording/trim.go, `noteDropped`: a run removed between `kept()` and its `Tick` gets its label written again and stays until the next start. A recording that was removed knows it, and `Tick` leaves it alone.
32. process/threads_windows.go:31: a named return instead of `var found`.
When 16 to 22 and 26 to 32 are done, push and write `WORKING 23 to 25 left <hash>`, so that they can be joined before the rest.

## 19:56Z
On a974d218, to be done:
- internal/app/repositories/runtime/internal/recorded_at.go:31, `recordedAt`: one level too deep.
- internal/engine/wizard/internal/stopping/stopping_test.go:327 and runtime/internal/command/document_test.go:29: one level too deep for a test.
- internal/engine/wizard/internal/stopping/nobody.go has no nobody_test.go.
- internal/engine/wizard/internal/runtime/runtime.go, `BeganAt`: an empty answer of Describe is read as `ErrNobody`, but Describe also answers empty when the system can't be read (windows.go: `table()` fails). `Recognise` then says nobody has the number and the run is ended as interrupted while the pid may live. Only "no such process" or an ended one means that.

## 20:03Z
On 3c198e0b, to be done:
- internal/app/repositories/runtime/internal/savednumber/savednumber_test.go:125 and internal/engine/wizard/internal/runtime/internal/command/arithmetic_test.go:29: one level too deep for a test.

## 20:07Z
On 70b7f314, depth over the limit (2, tests 3):
- internal/engine/wizard/internal/sighting/sighting.go:101 (isInside): a func literal inside a returned func literal, 3 levels. Name the inner comparison, or pass `own` as an argument instead of returning a closure.
- internal/engine/wizard/internal/sighting/sighting_test.go:127: placesOf built inside t.Run, 4 levels. Build it in a helper outside the loop.
- Still open: command/arithmetic_test.go:29 and repositories/runtime/internal/savednumber/savednumber_test.go:125, 4 levels.

## 20:24Z
From the review of what is kept, at 242fe0bd; two more reviews (code, processes) are being read. Paths under internal/engine/transcript/internal/. 33 to 35 have one cause: that text was copied is told by a label and by equal bytes. Before you mend them one by one, look for the plainest form that tells it by itself, for example the end of what was copied in the name of the older half, taken off again by a rename once the file is empty: a rename needs no space on a full disk, and nothing is guessed from equal lines.
33. recording/copied.go:19-23 reads the whole current file into memory when a `.tmp` is there. Core killed in a trim, a program that goes on printing untrimmed: the file can be gigabytes, and every later start loads it again. Never more than a block at a time in memory, and the `.tmp` is settled at the first start.
34. recording/trim.go:34: the label says `Dropped` false until after the first trim, so after a full disk (trim.go:66), or Core killed in `emptyThenKeep` (trim.go:75), text is gone and `truncated` says false. A trim always drops something: that is written before it, and where nothing can be written it is told from what is there.
35. recording/repeated.go:36: equal bytes stand for "copied from this file". With lines that repeat (a heartbeat) an older half from before matches, and what stands before the match is skipped, unique lines too. The same after the emptying when `Repeated` wasn't cleared and the program prints the same again.
36. recording/move.go:54: `isRemoved` is set before the files are gone. When removing the current one fails (Windows, a program that still holds it), nothing trims it any more, and it grows until the program ends. It is trimmed until it is really removed.
37. trim.go:34 writes and syncs the label after the size was measured and before the copy: what is printed meanwhile is emptied without being copied, and readers wait on the lock during the sync. Copy what came since just before the emptying, so that only the instant between the two is left, and hold no lock that a reader needs over a sync.
38. archive/archive.go:225-226: a tick without anything to trim counts as one that worked, so the warning about a folder that can't be written comes back about once a second. Only a trim or a note that succeeded clears it.
Tests: Core killed at each step of a trim, as a table over the steps, with a program that goes on printing the same line and one unique line; a full disk at each step; what a reader gets and `truncated` in each.

## 20:25Z
From the review of the processes at 242fe0bd; the review of the code still runs. The creation inside a job, the handles, the environment and the one waiting shell hold. Short paths are under internal/engine/wizard/internal/runtime/internal/.
39. The choice under "Not certain" 1: a row saved without a birth comes only from an older Core. On Linux its number is freed only when it was saved before this boot began (wizard.go:300), not when a process merely looks newer by the clock. A number that was used again within the same boot stays `detached` until that process ends; that is the lesser harm. Table test with the clock set forward, a restart, and both. docs/spec/runtime.md says so.
40. process/leash_windows.go:37-47, spawned_windows.go:27: a run that is over already still creates its program, on the probe path it even runs shortly. Ask the context first and answer its error, as os/exec does.
41. proclist/windows.go:20 and 217, `BeganAt`: opened with SYNCHRONIZE, which a Core that isn't elevated is refused for a service or another user's process, so the number counts as a stranger's and the arrow stays `detached` for as long as that service lives, the usual case of 19. Open it with QUERY_LIMITED_INFORMATION alone and read from the exit time whether it has ended.
42. process/base_process.go:157-167 with 195-212: when the start is given up, the program is collected and a cancel that waited then runs `noteKilled` on it. On unix the log says wrongly that it can't be ended alone; on Windows `endAlone` (windows.go:84) opens by number and could end a stranger. Mark the start as given up before `close(p.known)`, and `kill` returns at once then. On Windows end it by the handle that is held, not by its number.
43. process/linux.go:43, darwin.go:67: ended by us means ended by SIGKILL, not by any signal.
Tests for each; what only Windows can run is written so that the job of the pull request shows it.

## 20:26Z
From the review of the code at 242fe0bd; with 33 to 43 this is all of it. It found 33, 40 and 41 on its own too. Paths under internal/, W = engine/wizard/internal.
44. W/stopping/stopping.go:86: a program that was recognised is ended when the stop is cancelled or Core ends (macOS and Linux), for a row saved without a birth. `identified` gets req.Process as the old row had it, so at line 61 it counts as another program. Set req.Process to what was found before. A row with a birth is left alone in the same case. Test: recognised, context over, nothing ended.
45. W/sighting/sighting.go:84-94: the arrow's own folders are resolved through symlinks, the program and its folder too, but not the paths taken from its arguments, so with a symlink on the way `python3 <path>/server.py` is never recognised, the case of 24. Resolve each place first. Test through a symlink.
46. Only the file named after its package, container.go or wire.go puts siblings together. Three new files do too: app/repositories/runtime/internal/recovery_row.go (commands and savednumber: move whose(), folderOf and SavedAt to a file that needs only savednumber); W/runtime/internal/process/leash_windows.go (job, and models only for two parameters it doesn't use: don't pass them); W/runtime/internal/process/mocks/slow_to_die.go (name it mocks.go).
47. app/repositories/runtime/internal/savednumber/savednumber.go:28 returns `at` that is declared before: a named return.
48. The mending of a trim has outgrown its fault: `Repeated`, `olderEnd`, `isCut`, `trouble`, two orders of trimming, repeated.go and copied.go. With 33 to 35 it gets smaller: one order, one thing that says what was copied. For the double fault, where the label can't be written and Core is killed as well, it is enough to drop the leftover `.tmp` and to say that the text is cut.
Then the full checks, one reader who wrote nothing for all commits since 09067a4b, and FINISHED with the hash.

## 20:44Z
The checks of the pull request ran for b988305b, which holds your part up to 1aadf292. Build, quality and integration pass; the coverage job fails, and the jobs for macOS and Windows wait for it. It runs in `golang:<version>-alpine`, as root, with BusyBox:
`CGO_ENABLED=1 go test -race -p 1 -parallel 1 -buildvcs=false -coverprofile=... -covermode=atomic ./...` after `apk add git make bc gcc musl-dev` (.github/workflows/ci.yml, `test-coverage`).
49. Three tests fail there, all of them for what they take for granted, not for the code:
  a. engine/wizard/wizard_linux_test.go, `installBrowser`: `copyOf(t, "cat", …/browser)`. In Alpine `cat` is BusyBox, which looks at its own name and answers "applet not found", so the browser never runs. `TestExecute_OpensThePersonsBrowserAndEnds_IsOver` fails, and `TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds` hangs in `hear` until the ten minutes are over. The stand-in is the test binary itself, as elsewhere in this package. See whether other tests copy a program of the system (step/download/handler_test.go:400 does with `sleep`; it passes there, but look why).
  b. `hear` waits for ever when the one who should speak has ended. It ends when that program or its run ends, on that signal, and says so.
  c. engine/wizard/internal/runtime/internal/process/unix_test.go:102, `TestNew_WhatTheProgramSees_IsAsIfNothingHadHeldIt`: BusyBox's `ps` knows no `-p`. Let the test's own binary print its parent and its group.
  The hang ended the package, so what comes after it in engine/wizard hasn't run there yet. Run all of `./...` that way: in that image if you can have it, or else with BusyBox's applets first in PATH and as root. Say in STATUS.md which of the two.
Put it in before FINISHED.

## 21:06Z
From the review of the processes at 7c82d6d6, read while your checks run: 39 to 44 hold. Two more reviews are under way. Paths under internal/, W = engine/wizard/internal.
50. (45) W/sighting/sighting.go:101-112: a place is resolved to its end now, so a link inside the arrow's folder that points outside takes it out: `<arrow>/venv/bin/python app.py` with python linked to /usr/bin, or `<arrow>/data/x.conf` with data on another disk. Before 45 these matched. A place is inside when its resolved form is, or when its resolved parent joined with its name is, and so on upwards for a link in the middle. Test: a folder reached through a link, a file linked out, a folder linked out, each also with a program that has changed its folder.
51. W/runtime/internal/proclist/linux.go:82-90 and engine/wizard/wizard.go:310: in a container `btime` is the host's, and a container that is started again hands out the same small numbers, so an old row holds a stranger's number for ever, or Core's own. The time since which numbers count is when process 1 began, and `btime` when that can't be read. Core's own number is never an arrow's.
52. app/repositories/runtime/internal/recovery_row.go:82 and 110: only the recorded process is asked for. When a launcher ends while Core is down and its app runs on, the arrow reads `ready` and the app has no Stop; with Core alive the next member would have been recorded. On Linux and macOS, when nobody holds the number but its group has members that began after it since the start of the machine, and that are the arrow's as far as can be told, take them up as the watcher would. What can't be told is no reason to signal anything. On Windows the job is gone with Core's handle; say so in docs/spec/runtime.md. Test with a real launcher and Core ended in between.
53. W/runtime/internal/process/leash_unix.go:36: `isShellLine` takes `sh -c line name …` too, but the wait goes before the last argument. It goes before the line, the third. Test.

## 21:06Z
From the review of the code at 7c82d6d6. 33 to 49 hold, 48 as well: one order, one thing that says what was copied, nothing left for the double fault. It found 50 on its own too. The review of the text still runs.
54. engine/transcript/internal/recording/older.go:40, `takeCopy`: when nobody can tell whether the file was emptied, a failing `empty()` of `.old-<n>` makes `findOlder` and so `Load` fail, and the run isn't served until a later start. Log it and keep the run, with the text marked as cut; add the case to `TestLoad_WhatATrimLeftCannotBePutInOrder_IsReadAllTheSame`.
55. engine/wizard/admission_test.go:159-191: the tests of `Shutdown` and of `Probe` belong beside wizard.go. Put them back. `TestWizard_Shutdown_CancelledContext` asserts nothing: say what it is for and assert it.
56. recording/trim.go:41: `settleAlone` is `settleLocked`.
57. proclist/windows.go, `BeganAt`: Windows leaves the exit time undefined for a process that runs. Take whether it has ended from its exit code or its handle, with the limited rights it is opened with, not from a zero in that field.

## 21:07Z
From the review of the text at 7c82d6d6; with 50 to 57 this is all of it. The new trimming holds, 33 to 38 and 48 are done. Paths under internal/engine/transcript/internal/.
58. recording/trim.go:33-38: any error of `copyEnd` goes to `beginAfterNothing`, which drops the older half and empties the current file, at the first tick over half the limit: too many open files, a read error, or on Windows a scanner that holds the new `.tmp`. A failure that passes costs all the text. While the file is below the whole limit, return the error, keep everything and try again at the next tick; only at the whole limit it is dropped, which still holds on a full disk. docs/spec/architecture.md:89 and the cases in trim_test.go change with it.
59. Linux: the file is the program's stdout and stderr, so a script with `echo warn >/dev/stderr` or `tee /dev/stderr` opens it anew and empties it. That is how the system works, but nobody is told: `truncated` stays false, and a follower waits beyond the end of the file. When the file is shorter than what was known of it, the text is marked as cut and followers go on from where it is now. A test with a real script; a sentence in docs/spec.
60. reading/reading.go:75-86: when a trim passed a slow follower, `Read` answers from a later place and the stream goes on as if nothing was missing, though docs/spec/websocket.md promises no gap. End that connection without `ended`, so that the client asks again and learns that the text is cut. Test.
A move that is repeated, or ended in the middle, is mended in claude/atlantis-switch already (`Rename` clears only what it moves; `Move` links first and leaves the old names last). Leave leaving.go and move.go as they are; they are joined later.
Then the full checks, the job `test-coverage` as described at 49, one reader who wrote nothing, and FINISHED with the hash.

## 21:18Z
On 320edf90: internal/engine/wizard/internal/runtime/internal/process/base_process_test.go:259 (TestNew_TheStartIsGivenUpWhileTheRunEnds_AsksForNobody) is 4 levels deep, tests may have 3. Name that function outside, or in a helper.

## 21:54Z
From the review of the processes at 9afe2cad: 50, 51, 53 hold and 57 nearly. Two more reviews are under way. Paths under internal/engine/wizard/, P = internal/runtime/internal/proclist.
61. MAJOR: (52) wizard.go:354 asks `IsTaken(process.PID)`, but the number that can come round is the group's. When a launcher ended while Core lived, a later member is recorded, so the two differ; the whole group ends while Core is down, its number goes to a program of the person that runs in the arrow's folder, and that one is taken up and stopped with its group. Ask for `process.Group`. Test with PID and Group that differ and a living stranger that leads the group, and one where only the member's number was given anew.
62. (52) P/linux.go:105-115 with `beganAfter`: in a container that is started again "same boot, began after" is true for a stranger's group. As in 51: nobody succeeds a process that began before process 1 did. Test.
63. (52) P/linux.go:115 and darwin.go:104: the bound is the recorded process, which after a change of the leader isn't the oldest one, so older members that still run are left out and the arrow reads `ready`. The bound is the first process of the run (`FirstOne()`). Test.
64. (57) P/windows.go:76: a process that ended with 259 reads as running as long as somebody holds a handle. For that code look at the handle, or at the time it ended, too. Test with a program that ends with 259.

## 21:54Z
The review of the text agrees with 9afe2cad. Three rare ones go in with 61 to 64. Paths under internal/engine/transcript/internal/.
65. recording/passage.go:49 with view.go:39: when a program empties its file, the older half is shifted up by `seen`, above places that were taken earlier in the run. A step that printed, was looked at, emptied the output and then fails with fewer than 20 lines shows older lines, from before it began, as its own. Where `0 < part.From <= passed` nothing before `passed` is shown. Test.
66. recording/trim.go:63: at the whole limit the first failed copy drops the text already, for instance after a restart of Core whose program went on printing. One failure isn't enough there either: it is dropped when the next tick fails as well. Test both, and that a full disk still ends within two ticks.
67. docs/spec/architecture.md:91: the limit is wider than its sentence. Whatever is emptied before anyone looked isn't noticed, also between two looks and while Core is away.

## 21:56Z
The review of the code agrees with 9afe2cad too. Five rare ones, and with 61 to 67 that is all. Paths under internal/engine/.
68. (50) wizard/internal/sighting/sighting.go:111-118: a place with `..` is resolved to its end before the walk up, so `<arrow>/bin/../venv/bin/python`, which `$(dirname "$0")/../venv` gives, counts as outside; and when the whole path isn't there, `Clean` takes the `..` away as text, so `<arrow>/linkOut/../gone` counts as inside. Resolve what stands before each `..`, then go on with the rest. Test both.
69. transcript/internal/recording/trim.go:126-136, `beginAfterNothing`: the program empties its file in the moment between the failed copy and `begin`, and the new text goes too. After `look()` go back when the file is below the limit or `base` has moved, as `beginAfter` does since e29c7a75. Test.
70. transcript/internal/reading/reading.go:80 with 25: the older half ends within a letter, the program empties its file, and the follower begins below `passed` for the bytes it holds back: `ErrPassed` at each new connection until something is printed, and for a run that is over `ended` never comes. Held-back bytes aren't text that was passed. Test, also for a run that is over.
71. transcript/internal/recording/passage.go:47-50: a child that outlives its run empties the file; `r.end` stays, the older half lies behind it, and nothing of the finished run is shown. With 65: one rule for what moves when a file is emptied, for a run that goes on and for one that is over. Test.
72. transcript/internal/recording/older.go:44: when `.old-<n>` can be neither emptied nor removed, `settle` fails at every tick, `trim` never copies and the file has no limit any more. Go on without it. Test.
wizard's base_process.go has 494 lines: whatever is added there goes elsewhere.
Then the full checks, the job `test-coverage`, and FINISHED with the hash.

## 22:22Z
73. CI (ubuntu, -race) with the output at 7c82d6d6: `TestOutputIntegration/TestPrintsALotWithoutALine_KeepsTheEnd` failed once, at output_test.go:154 and 155: the follower was told "ended", but neither what it had heard nor the saved output read after that ended with `alast\n` (2.94 s; the run before passed with the same code). So "ended" was said, or the run counted as over, before the last of it was kept, or a trim dropped the end. Your later test connects again and waits for the end of the run, which wouldn't notice that.
- Find which of the two it was at 7c82d6d6 (a loaded machine, many runs), and say whether 33 to 60 mended it and by what.
- Keep it noticed: whenever a follower is told "ended", what it heard ends with `alast\n`, or it was marked as cut and the saved output, read right then, does. Only a connection that was cut without "ended" may connect again.
- 200 runs of it with busy loops beside, 0 failures, then FINISHED together with 61 to 72.

## 22:25Z
566e28a3 is reviewed for the processes: 61 to 72 hold. For 73 the reviewer has the likely cause, by reading:
73, cause. internal/engine/transcript/internal/recording/trim.go:128: the second copy takes `max(v.size()-half.to, r.half)` bytes with a size measured before the copy begins. When `half` or more came during the first copy, it stops at that old size, and what is printed meanwhile is emptied with the file. A flood that prints `last` then and exits loses it, for the follower and for the saved output. 566e28a3 still has it. Prove it with a test that writes at that point by a signal.
Mend: right before the emptying copy again what came since, pass by pass, until a pass brings less than one block; a bound on the passes, so that a flood without an end can't hold the lock.
The instant between the last read and the emptying stays: write it in docs/spec where the trimming is told, in one sentence. If your 200 runs under load still show it, say how often.
output_test.go:150 throws away what the first follower hears: it is checked as 73 says.
74. recording/older.go:30: which older half is the newest goes by the times of the files, wrong after a clock set back. Go by the number in the name.

## 22:25Z
The review of the code agrees with 61 to 72 at 566e28a3. Small ones to go with 73 and 74, then it is over (T = internal/engine/transcript/internal/recording):
75. T/trim.go:63-67: `hasFailed` outlives a tick that returns early, so much later one failure drops the text at once. Clear it when the file is at or below half.
76. proclist/linux.go:122: with /proc/1/stat unreadable (`hidepid`) the guard of 62 is off. Use the start of the machine from /proc/stat then, or take nothing up.
77. 71 has no case for a finished run read up to its own end (`{0,16}`).
78. `var` in bodies where named returns do: T/copied.go:36-37, T/older.go:115. The tests of trim.go sit in copied_test.go:44-137: into trim_test.go. wizard/wizard_unix_test.go:39 is four deep.

## 22:31Z
Answer to 74: yes, `.old-<count>-<place>`, the highest count is the newest, no times of files. One condition: "a copy gets `.old` only when no other copy is left" isn't true at 566e28a3, since `settle` in older.go renames even when removing an older copy has failed; that one would then count as newer than `.old` at the next start. So nothing is renamed to `.old` as long as an older copy is left: the newest stays under its counted name and is read from there, and the next trim or start tries again. The count goes on from the highest that is there. Test: removing fails once, Core starts again, the newest text is what a reader gets; and once with a clock set back.

## 22:40Z
CI on windows-latest with the output at 7c82d6d6, two failures that come now and then; mend both with 73 to 78.
79. Race in wizard/internal/runtime/internal/process: `TestKill_TheStartWasGivenUp_EndsNobodyAndSaysNothing` (base_process_test.go:457 there) reads the buffer it gave to slog, while the goroutine of leash_windows.go:47 (`watch` -> `kill`, base_process.go:190) of the test before, `TestWait_OneCannotBeKilled_IsLeftInTheEnd`, still writes a warning. Look whether 566e28a3 still can. A test ends only when what it began has ended, and in the product too nothing of a program goes on after `Wait` is through; no test reads the log of the whole process that another one writes.
80. `TestStart_TheDataIsBeingPrepared_SaysSoUntilItServes` (internal/notice_test.go:181): "runtime shutdown: aggregate: context deadline exceeded" 0.6 s after the shutdown was asked for. internal/core/shutdown `Split` gives each phase an equal share, and shares of shares (app, then 8 repositories, then 4 phases of the runtime) leave the aggregate, which has to write what is waiting, some tens of milliseconds, while all the time the phases before it didn't need is lost. On a slow or busy machine a person's last changes can be lost so. Each phase gets its share of what is left when it begins: the time left divided by the phases that are left. So nobody gets less than today, none can spend what a later one needs, and the whole still ends within the deadline; a context without a deadline and one that is over stay as they are. Tests in shutdown_test.go with testing/synctest: phases that end at once hand their time on, one that overruns takes only its own, the sum never goes past the deadline. The spec and the old comments on what you change follow the house rules.

## 22:51Z
On bb6f9892, depth over the limit (2, tests 3):
- internal/core/shutdown/shutdown.go:59 (sharesOf): the func literal returned inside the `if` is 3 levels. Name it outside.
- internal/core/shutdown/shutdown_test.go:222 (TestSplit_APhaseGetsItsShareOfWhatIsLeftWhenItBegins): 4 levels. Build the phases in a helper.

## 23:03Z
CI ran on macos-latest for the first time, with the output at 7c82d6d6. Two tests fail there, both by the test's own fault; mend them with the others:
81. `TestLeash_LetRun_GivesTheProgramWhatItHadWithoutIt` (leash_unix_test.go:55): the same lines in another order. macOS's sh puts `_=/usr/bin/env` elsewhere in what `env` prints once a line was read before. Compare the variables as a set and the line of `echo` on its own, so a variable that is missing, added or changed still fails.
82. `TestInstall_StartsTheAppItPutThere_IsNotHeldByIt` (wizard_unix_test.go:200): "nothing runs from .../bin/app". By reading: the step's shell forks and ends, and the child has not become the program yet when the list of what runs is read once; macOS looks at a program it never saw for a while before it starts it. The program says over a pipe that it runs, and only then is the list read; no wait on time and no reading again and again. Look whether other tests ask what runs right after a `&` in the same way (`requireRunningFrom`, `endOf`, `awaitProgram`).
The rest of the wizard and the process package passed there. The new rule of the owner, for everybody: never bring external libraries into Quiver's own code (no vendor folder, no copied or patched module).

## 23:08Z
On 9ac09190: internal/engine/wizard/wizard_linux_test.go, TestExecute_OpensThePersonsBrowserAndEnds_IsOver: `running.hear(t, t.Context().Done())` can wait for ever, since that context ends only after the test function has returned. If the browser never runs, the package hangs, which is what 49b mended. Give it a signal that the program has ended, as the install test does with `endOf(t, rec.Left)`.

## 23:38Z
6ea4305c is reviewed: the rules agree; the behaviour agrees with everything except 83. Two small points, then this part is through.
83. recording/anew.go, `addRest`: after the 16th pass it looks once more, sees text that isn't copied (`half.to` < size) and leaves it, and `begin` empties the file. So a program that prints all the time and ends during the last pass still loses its last lines, and a steady one has its followers cut without "ended" at each trim. After the loop, what the last look saw is copied once more when it is at most `r.half`: one bounded pass, so only what is printed between that look and the emptying can be lost. A larger rest is cut as now. A test that adds text in every pass, the 16th included, and finds the text seen last in the older half; one for a rest larger than the half. The spec's sentence on what is lost follows.
84. process/first_test.go:196, `TestCollectFirst_ItIsStillThere_HoldsNobodyUp` ends while its `go p.reap()` may still run. A test ends only when what it began has ended: give it a signal to wait for (the program collected, or the function that collects given from outside), and let it prove that the program is collected in the end too.
Checks: the changed packages with -race, the flood test 200 times under load, the full unit tests, vet for the three systems, lint. Then FINISHED with the hash.

## 00:08Z
85. The tests on Windows at ffc822eb: 79 to 82 pass there, but five tests of transcript/internal/recording fail with "truncate ...one.log: Access is denied": trim_test.go:134, :229, :262, :305 and the one that empties at :325. The handle `create` gives is opened with O_APPEND, and on Windows Go opens that with the right to append only, so nobody can empty a file through it. Core's own `openToEmpty` opens without it and is right. So it is the tests: empty the file through a handle of its own, opened by its path (a helper of the tests, used in all places, also where a test only runs on Linux today), and let them go on running on Windows. Then look through the tests you added since the last run on Windows for others that change a file through the recording's handle. Check with `go vet` for windows; the run on Windows is GitHub's, after the push.
Say in STATUS what this means for a program on Windows: it can't empty its output through what it was given, so the sentence in the documents about a program that empties its output should not promise more there.

## 00:15Z
86. macOS at ffc822eb: everything passes but TestInstall_StartsTheAppItPutThere_IsNotHeldByIt (wizard_unix_test.go:222, "nothing runs from /private/var/folders/..."), the same test as in the run before, so 82 wasn't its cause. The cause: proclist/darwin.go `pathOf` takes the first string of kern.procargs2, and that is the path the program was started with, links and all ("/var/folders/..."; on macOS /var is a link to /private/var). Linux gives the resolved path of the program itself (/proc/<pid>/exe), and the test asks for that.
Make macOS answer the same: the kernel's own path of the running program (proc_info, about one process, flavour 11 PROC_PIDPATHINFO, a buffer of 4096; `folderOf` in places_darwin.go already makes a call of this kind), and the path from kern.procargs2 only when the kernel has none (the program's file was deleted). Then read everybody who uses `Entry.Path` with macOS in mind and say for each in STATUS whether a home or a folder reached through a link would have been a fault: browser.go:106-109 (`Inside` with the paths of its own), sighting.go:90, program/look.go:168, wizard.go:426 and `EndProcess`. When one of them compares with a path that isn't resolved, mend that side as well.
Tests: one in darwin_test.go that starts a program through a link and finds its real path; it is run by GitHub. Go through the other tests that only run on macOS or on Unix for the same trap: `t.TempDir()` is behind a link there, so whoever compares a path the system tells with one the test made resolves it first.
85 and 86 together are one FINISHED.

## 00:16Z
To 86: the call for the path (flavour 11) answers 0 when it works and not a length, unlike flavour 9 in `folderOf` (xnu, bsd/kern/proc_info.c, proc_pidpathinfo; libproc takes strlen of the buffer). So: no error means it worked, and the path is what stands in the buffer up to the first zero byte. Taking the answer as a length would always fall back to kern.procargs2 without a word, and the test through a link has to catch exactly that.
