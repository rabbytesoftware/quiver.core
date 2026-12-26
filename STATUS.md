STOPPED b35b83b0 (claude/atlantis-corejoin-read); TEST b35b83b0 on a Mac; CHECKED before: b2233c69
2026-12-26T02:02:21Z

| Level | Branch | Hash | State |
|---|---|---|---|
| 1 | claude/atlantis-misc | ee20b205 | **CHECKED**: `make fmt`, build, vet (three systems, each with the integration tag too), lint 0, gosec 0 in 831 files, docs: clean. Unit tests 237 packages, 0 failed, plain and with -race; integration with -race 19, 0 failed; coverage 97.2 %. Nobody left behind |
| 2 | claude/atlantis-up-usage | 84096541 | **CHECKED**: `make fmt`, build, vet (three systems, each with the integration tag too), lint 0, gosec 0 in 855 files, docs: clean. Unit tests 246 packages, 0 failed, plain and with -race; integration with -race 19, 0 failed; coverage 97.2 %. Nobody left behind |
| 3 | claude/atlantis-up-internet | 9e614983 | merged, **not checked** (no round of its own any more), the round was ended: static checks clean (gosec 937 files), unit tests without -race 256 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered (no IPv6 here); -race with coverage was ended half way, integration not begun |
| 4 | claude/atlantis-corejoin | e8fd3679 | merged with claude/atlantis-ends 847943a5, **not checked** (no round of its own any more): only the packages I changed and vet ran before the last merges |
| 5 | claude/atlantis-corejoin-switch | c0d71893 | **CHECKED**, with origin/develop 746c35c8 in it: `make fmt`, build, vet (three systems, each with the integration tag too), lint 0, gosec 0 in 1530 files, docs: clean. Unit tests plain and with -race: 333 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered, no IPv6 here; integration with -race 25, 0 failed; coverage 97.3 % (97.1 % before). Nobody left behind. Not run on macOS or Windows |

CHECKED claude/atlantis-misc ee20b205

CHECKED claude/atlantis-up-usage 84096541

CHECKED claude/atlantis-corejoin-switch c0d71893

## Open questions

None.

## Stopped at 01:57

On your note. Everything is committed and pushed, no work tree holds a change, every run is ended, and I don't wait for notes any more.

## An open app on macOS, your note of 01:56

- The tests open the app where Core has put it (`kit.PlacedProgram`, the one program of that name under the home), and what a step opens on macOS is `${ARROW_APP}`. Linux and Windows are as before.
- I laid the shelf out as on macOS on Linux, in a copy that isn't pushed: your eleven failures come there too, with the same words, and all of `switching` and `stopping` pass with the mended tests. So Core waits for an app that runs from Applications, quit or not, after a restart and a kill of Core, with Stop, and when a step opened it.
- **Half done, nothing of it is in a branch:** reading what happens when the steps of the new version bring a new app while the old one runs from Applications. By reading, not tried: the `expose` steps come before Core waits for the app, and `swapBundle` (shelf/internal/desktop/bundle/place.go) puts the new app in the place of the old and removes the old one. `Detect` finds an app by the file it runs from (`sighting.runningFrom`), and that file is gone then. So Core would neither wait for that app nor stop it, unless it follows it already, and its files would go while it runs. On Linux the same holds for a step that replaces the program's file. A test for it: `TestSwitch_AnAppOpenedInItsSteps_...` with an update that makes a new `Editor.app`.
- The question about other tests that pass only for how Linux places an app: looked for by name in `stopping`, `startable` and `switching` only. `stopping` found its app everywhere already and uses the same helper now; one test of `startable` says itself that it is for Linux.

What ran on b35b83b0: `switching` and `stopping` with -race on Linux, and both with `output` and `killed` in the macOS layout; vet with the integration tag for Linux and macOS. **Not run:** the full round, lint and gosec (only tests, a helper of the kit and two fixtures changed since b2233c69, which is checked), and nothing on a Mac.

## The reading of c0d71893..e7c16644, claude/atlantis-corejoin-read

CHECKED claude/atlantis-corejoin-read b2233c69

The full round, not only the touched packages: `make fmt`, build, vet (three systems, each with the integration tag too), lint 0, gosec 0 in 1733 files, docs: clean. Unit tests plain and with -race: 359 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered, no IPv6 here; integration with -race 26, 0 failed, nobody left behind; coverage 97.3 %. The mends themselves were read by nobody but me. Not run on macOS or Windows.

Two fresh readers. One read every changed line of the engines (manifold, vault, wizard with its shelf) and of the domain, the other every changed line of the repositories runtime, arrow, downloadqueue, graph and discovery, the containers, the API, the usecases and the CLI. Both read code that isn't a test only; on Windows and macOS nothing ran. The mocks and the generated swagger files weren't read.

Mended, each with a test that fails without it (macOS layout, run on Linux):
- An app that was set aside was deleted when its arrow exposed its entries again and its steps had brought no new one, or was swapped for the app of another version. It is moved back to where the steps had put it first and is placed or refused like any other.
- A command that points into an app came back while the app was still aside: it ran the program of the other version and went for good when that one was uninstalled. Commands go aside and come back with their app now, also those of the one an app is taken from.
- An entry that stood in its place already was reported as held by another arrow, at every look, and the row stayed marked as dropped. It counts as given back.
- One row of the catalogue that nobody can decode stopped the events of every installed arrow that names it: "last used" was never written, and the next change waited four minutes and failed. Such a row is left out where the versions of an arrow are read, as in the list. The same was so for extensions of an arrow with such a row.
- An extension whose step names a value of its library was refused with `value_not_plain` until somebody had added that library, at an install and at an update that brings it. Before a job is taken, a value of a library without a row isn't judged; when the run begins it is.
- A link of an extension that was left without its row, when Core ended while the row was forgotten, made every switch to that name fail. It makes way for the one that moves.
- Starting an extension whose parent's state can't be decoded answered `internal`; it is `state_unreadable` now and names the parent. The test is of the part that reads (`readfault.Reading`), not of a whole request.

Found and left: names of two arrows that differ only in case aren't recognised as one name when an entry is taken from the new version; it stays aside, and the run says so. An old app aside and a newer one of the same arrow in place (Core ended between the two) is still told as held by another until the arrow exposes its entries again; no file is lost.

Your note of 01:07. `github.com/pjbgf/sha1cd` is at v0.8.0; nothing else moved, `go mod tidy` and `go mod verify` are clean, and it builds for arm64 on macOS and Windows. 1004327a is taken back, so the test of repofile is as it was at e7c16644. The machine here is amd64, so the fault itself can't be seen here.

## develop merged into level 5

MERGED claude/atlantis-corejoin-switch c0d71893

- Every program Core starts leads a session of its own (#264), from the one place where its attributes are made, `attributesOf` in process/unix.go. A session's leader leads a group with its own number too, so what the later code asks of the group holds unchanged: a stop, who is left, and taking a program back from its row after a restart.
- `unix_session_test.go` stays, with both of its tests written for the process of this branch and without its waiting on time: the program and what it starts are in the session of the first one and not in Core's, and a stop takes the grandchild. A third one takes the program back from its row when the first process has ended. The first of them fails with `Setpgid`.
- The helpers that play a program of Core in the tests of `program`, the leash and the wizard start a session as well. runtime.md says it.

## Stopped at 23:21

On the note of 23:21. Everything is committed and pushed, no work tree holds a change, every test run is ended. Nothing is half written: points 1 to 4 and 49, 50 are done.

Left to do: the full round on levels 3, 4 and 5. claude/atlantis-ends 847943a5 and claude/atlantis-words c73dc341 had only their own packages run; the rounds of levels 4 and 5 cover them. Nothing of this ran on macOS or Windows; the CI there has to show `awaitFirst` on macOS and the open handle on Windows.

## This round

A second reader read the new commits and the merges: no fault in the code of Core, nothing of either parent lost. Mended after it, all in tests and the kit:
- The push test caught the old code only every second time; it goes through the case 32 times now and failed 20 of 20 on the old code (ee20b205).
- The kit missed a program that goes on without its first process; it ends the group now (dac7e7d7, from level 4 on, where such programs are recorded).
- The end that is told between two looks has its test (847943a5), and the Windows tests check again what the refusal names (c73dc341).

Not changed: a frame can still go out when a client is marked at the very moment the next frame is taken. The close code comes after it as long as that one frame gets through.

- **48** (e2df49c9 on claude/atlantis-ends). Your reading is right. `awaitFirst` answers with the kernel's note, `awaitRest` then asked the list again, and `collectFirst` took "still in the list" for "refuses to end". The end is noted at once when it is told now, and `Program.NoteFirstOver` takes the first one out of every look after that: it isn't among those left, the row names the one that goes on at the first look, and its exit code is collected. The same question was asked twice in `isFirstGone` and `leaveFirst` too (the look gives up at the moment the end is told) and in `Left()` while it runs. When waiting for the end fails, nothing is told, and only the list counts; before, that was noted as an end too, and a Core that stopped could then leave a first process running. The recovery after a restart has only the list, so nothing is asked twice there. Tests with a list that always shows the first one fail each time without the mend. On macOS `awaitFirst` also waits, after the note, until the ended process has its status (`waitid` with `WNOWAIT`, as `endsByItself` uses it), so others who read the list anew, `Living` on level 5 among them, find it ended too (847943a5). Compiled for macOS, not run there.
- **The push test** (497abc9e on claude/atlantis-misc). Both. The test depended on time: the first write that blocks has 10 seconds, and the test began to read only after 400 pushes of 256 KB. With 11 seconds before the read it gives exactly the 1006 seen. It holds the connection on a signal now and has no limit of time. And the code could lose the close code: a client that is to be closed was still sent queued frames, by chance, and each of them could run out of its time first. Now nothing is written between the decision and the close; the new test failed 10 of 20 times on the old code.
- **The sleeping fixtures** (a0e6d733 on claude/atlantis-misc). On level 1 they come from tests/integration/crash: `Running_AlivePID_Recovery`, `Detached_StopTerminatesProcess` and `MidStop_Recovery`, which close Core and leave its program on purpose. The kit ends what it recorded when the test ends. `selfupdate/swap_test.go` ended only the shell of its fixture, not the `sleep 300` in it; it ends the group now. Both packages leave nobody behind.
- **49, 50** (eff3b102 on claude/atlantis-words). A sharing or lock violation says "another program has it open", a denied access "access was denied, another program may have it open". The tests stand in `guard_test.go` and `workfs_test.go` and run on every system; only the open handle is behind the build tag. Compiled for Windows, not run there.

## The report before this

STOPPED 4a5e20d3 (own-update, checked), c43c9bd8 (ends), bf128839 (misc), a29148cd (words). FINISHED before: 2dd27fb1, da23a83a
2026-12-25T03:52:02Z

Hashes: claude/atlantis-pr-misc-runaway 2dd27fb1 (on 1414726d), merged back into claude/atlantis-runaway da23a83a.

## Open questions

None.

## Points 39 to 48

Stopped at 03:51 UTC on the note of 03:49. Everything is committed and pushed, no work tree holds a change, all runs are ended.

| Branch | Hash | State |
|---|---|---|
| claude/atlantis-own-update (41) | 4a5e20d3 | **CHECKED 4a5e20d3**: the full round is through |
| claude/atlantis-ends (39, 40, 43) | c43c9bd8 | done, **not checked**: the round ran on 50e8a28e and had two failures that need another look, see below |
| claude/atlantis-misc (42, and the steps of the crash tests) | bf128839 | done, **not checked**: only `make fmt` and lint are through, the round was ended |
| claude/atlantis-words (46, 47) | a29148cd | done, **not checked**: only its own packages were run |
| point 48 | none | **not begun**; nothing of it is in a branch |

### What was run

- **4a5e20d3:** `make fmt`, lint from ec65c96d, gosec, docs, vet for the three systems and for the integration tests: clean. Unit tests with -race: 340 packages pass; only TestIsListenedOn and TestIsAnswered fail (no IPv6 here). Integration tests with -race: 25 packages, 0 failures.
- **50e8a28e:** the same static checks clean, lint from 0d8531c9. Unit tests with -race: 279 packages pass; besides the two IPv6 tests, `TestBroadcaster_Push_OverflowDisconnectClosesWithTryAgainLater` (`internal/api/ws`) failed once, after 11.5 s, with two rounds on 4 processors: close 1006 instead of 1013. The branch doesn't touch that package, and alone the test passed 20 of 20 with -race. As I read it the pushes took longer than the write timeout before the test began to read, so it depends on time; not proven, not mended. Integration tests with -race: 22 packages pass; in `advance`, `TestAdvance_AMissingValueOfTheTarget...` failed on the fixture with two `variables:`. c43c9bd8 is da23a83a taken over for that, and **has not been run on this branch**.
- **bf128839:** `make fmt` and lint clean. Before that, `internal/app` and the recommendation packages passed (f45b543b), and three runs of the crash suite with the last commit, with no shell left.
- **a29148cd:** the wizard, errors, api and cli packages passed on 0239f581 but for two of my own new tests, which compared the wrong thing. a29148cd mends those and the packages of `unpack` pass. `make fmt`, lint, gosec, docs, the whole unit and integration tests: not run.
- Nothing of 43, 46 or 47 has run on Windows, and nothing of 39 and 40 on macOS. The Windows tests are compiled only.

### Left to do

- 48, as your note says. I haven't checked your reading of it against the code.
- A full round on c43c9bd8, bf128839 and a29148cd.
- `tests/kit/held_step_unix.go` of bf128839 belongs on every branch that has that file.
- The integration round left about 27 `sleep 3600` of fixtures behind, which end by themselves after an hour. I haven't looked for the test they come from.

### 39. A program that ended before its kill

- `runtime.go`, `End`: `ErrNotRunning` from the kill is success now.
- Test: `TestEnd_ItEndsBetweenTheLookAndTheKill_IsWhatWasAskedFor` ends the program for real when `End` sends the kill, waits for its end and lets the kill go on. On the old code it fails each time with the two lines of the macOS run.

### 40. The 300 seconds

- What is certain: the test's ticker never ends the patience of the kill, and only `sleep 300` lasts that long. So a child of the shell outlived the SIGKILL to the group, and nobody killed it again. That a child being started misses the signal is how macOS behaves as far as I know; I have no Mac here, so I haven't seen it happen. On Linux a fork with a signal waiting is begun anew, so it can't happen there.
- Mend, in `program.go`: a program that was killed is killed again at every look that still finds somebody, in `AwaitEnd`, `Follow` and `Linger`, on all systems. What the system refuses is in the answer of `AwaitEnd`. The kill of a step whose context ended (`base_process.go`, `end`) waits for the end too, within the patience it had, so it does the same.
- Test: `TestSignal_OneAppearsAfterIt_GetsOnlyTheKillAgain`: somebody joins the program after the signal; killed when the signal was a kill, left alone when it was a request. Fails on the old code.
- **Found on the way, a second hole, and on Linux:** `Look` says "nobody" when the program hands over while the list of the system is read: the new one isn't in the list yet, the old one has ended when it is looked at. In 247 of 400 runs in which a process started another one and ended while Core was looking (600 processes on the machine, 30 ms a read) the running program was taken for ended. Core then ends the run of an arrow that goes on, and `End` says a program is gone that isn't. `Look` reads once more when it found nobody: 0 of 400. Two limits are written down in runtime.md: a chain that hands over faster than Core looks, and a program whose earlier process was collected before the second look, as with one Core found after a restart; nothing then says that the one in the group belongs to it.
- Test: `TestLook_ItHandsOverWhileItIsRead_IsNotOver`. Fails on the old code.
- Under load, eight processes of each side by side, with -race: the three `TestEnd_` tests 4,000 times each and the three of `program` 2,000 times each, 0 failures, no program left. At 627f4735; the commits after it change `endOne` on Windows, `endFirstAlone`, tests and the document.

### 41. Core's own update that ends as `interrupted`

- The order: the last step starts the program that swaps Core, and that asks Core to shut down. `shutdown.Group` cancels the run before its end is written. Whether the step's process still runs or has just ended with 0 makes no difference: `runner/run.go`, `steps`, turns a run whose steps are all through into `cancelled` when its context has ended. The next Core finds no run that ended well, writes `interrupted`, and only then adopts its own version.
- Shown on ec65c96d, each time: `TestSelfUpdate_CoreIsToldToStopBeforeTheRunEnded_AGoodUpdateIsDone`, for both orders: the row names the new build, the job is `failed`.
- The rule is your second one: **an update found at the start whose row is at the very ref and commit it was to bring is done.** Not the first one: a run recorded as a success is written on the row at the next start whoever starts then, so a swap that was rolled back would have become `done`.
- It is asked only after Core answers, where switches wait already (`GoOnWithJobs`): a build that adopts itself, never answers and is rolled back must not conclude the job. `TestSelfUpdate_CoreIsToldToStopBeforeTheRunEnded_ASwapThatIsRolledBackIsNotDone` has it with a build that can't start and one that never answers: the job is `failed`, and the update is offered and works again.
- An ordinary arrow whose Core is stopped in the middle of an update: as before. Its row moves only after a run that ended well, so it is still at the old version, what was installed is put back and the job is `interrupted`. The manifest is put back before Core answers, as before; only the end of the job is written a moment later, when it answers. A row without a commit proves nothing and counts as not arrived.
- Where: `bracket/updater.go`, `HasArrived`; `jobrunner/internal/conclusion`; `jobrunner/recovery.go`. No name, no flag.
- **What it can't tell:** a new build that answered, wrote `done` and was rolled back after that. That job stays done, as it does today for a run that was recorded in time; the update is offered again. No Core knows the verdict of the program that swaps it.
- A reviewer found that at f9cb52d4 the manifest of an ordinary arrow was put back only after Core answered. 4a5e20d3 mends that.
- Not changed: the log line "shutting down; the row stays outdated until its next update" is still written by the old Core. The run on the row reads `cancelled`.

### 42. An empty shelf

- `recommendation.go`, `due`: a shelf without entries is due, whatever its age. `due` is asked once, when the daemon starts, so while it runs only the interval, a person or the end of a host's wait asks again.
- Tests: a line in `TestDue` (fails on the old code), and `TestScheduler_ShelvesThatStayDue_AreAskedForAtTheStartAndThenOnlyAtTheInterval`. That the wait of a host is kept for shelves that are due is in `TestScheduler_HostThatAsksToWait_IsAskedAgainAfterThatTime` already.
- One empty shelf brings a refresh of all shelves at each start, so a shelf whose sources never match costs a search at every start.
- A wait isn't kept over a restart, as before: a daemon started again within it asks the host once more.

### 43. Windows refuses to end a program that is ending

- `tree_windows.go`, `endOne`: after a refusal the handle is waited on within the same patience. Only one that is still there is a failure, with the refusal as its reason.
- Test: `TestEndOne_TheSystemRefuses_OnlyOneThatIsStillThereIsAFailure`, with a real program and the refusal put in behind a field of `tree`, because it can't be brought about for certain. Compiled with `GOOS=windows go test -c`; it hasn't run on Windows yet.
- `process/base_process.go`, `endFirstAlone`: the first process is waited for whatever the refusal said, and only when it goes on is the rest ended with it. `TestEndFirstAlone_TheSystemRefuses_OnlyOneThatGoesOnIsKilledWithTheRest` fails 20 of 20 times without it, on Linux, with the refusal put in.

### A fault of my own from point 30: steps that never end

- `tests/kit/held_step_unix.go`, from 8da8872a: the step of a simulated crash waits on a pipe of the test. When the test was over nobody opened that pipe any more, so its shell waited for good, without using a processor. Each run of the crash tests left four; I found 515 of them here, all of my own runs. My earlier "no process left" was about the pairs of Cores, and the crash tests weren't looked at for this.
- Mend: when the test ends it opens both pipes and closes them, so whoever still waits goes on and ends. Three runs of the crash suite leave 12 shells at 2dd27fb1 and none at bf128839.
- It is on claude/atlantis-misc only. claude/atlantis-pr-misc-runaway, claude/atlantis-runaway and claude/atlantis-ends have the same file without it, so it should go where they go.

### 46. A missing value is named

- `describe.go`: `missing_variable` gives the whole text. `docs/spec/http-api.md` follows. Test: a line in `TestDescribe_WrappedErrors`, fails on the old code.

### 47. A file that can't be replaced

- The "file exists" comes from the unpacking, not from a rename: `unpack/internal/guard/guard.go`, `place`, and `unpack/internal/binary/binary.go`, `copyExecutable`, removed the old file, threw the refusal away and then created the new one, which must not exist. That is so since the unpacking came (5601efbc or later; I didn't look for the exact commit).
- Mend: the refusal to remove is the error, with the name of the file. On Windows a sharing violation, a lock and a denied access are told as "another program has it open", with the system's own words behind (`workfs/in_use.go`). The renames of `workfs.Swap`, `portable` and `fetch` say it the same way; they told the first reason already. A denied access can in rare cases be a matter of rights, which is why the system's words stay.
- The switch itself moves no files: `vault.Rehome` only writes down who has the folder.
- Tests: `TestGuard_File_WhatIsThereCannotGo_TellsThatReason` and `TestCopyExecutable_WhatIsThereCannotGo_TellsThatReason` fail on the old code, with "openat full: file exists". On Windows, with an open handle: `TestGuard_File_AnotherProgramHasItOpen_SaysSo` and `TestSwap_AFileInItIsOpen_SaysSo`, compiled, not run.

## Fault 1: neither Core leaves

- Case: neither leaves; two Cores own one socket, the worst of the cases. Not a slow machine and not a fault of the test.
- Cause: `internal/core/gateway/transports/socket.go`, `handleStale` (as of b988305b). A Core binds its socket file and listens on it a moment later. A second Core that dials in between is refused, takes the file for a leftover, removes it and binds its own.
- Shown: 2,000 pairs under load gave 5 times "neither leaves". With `listen` delayed by strace it happens on demand: `/proc/net/unix` lists two listening sockets with one path. One Core holds the lock of the folder and serves; the other waits for the folder in `awaitHome`, up to 54 seconds, longer than the 10 seconds of the test.
- Two owners of one folder: not at b988305b, the lock of the folder holds. On the merge base with develop (078d82b1) there is no such lock, and both Cores run on one folder.
- Since: the first socket transport, d6cf1248 (2026-05-12).
- Can a person meet it: yes, by starting Core twice at the same instant, as a desktop app opened twice does. The one that lost its file can't be reached.
- Mend: whoever listens holds an exclusive lock on `<socket>.lock`, from before it looks at the socket file until its listener is closed. Who doesn't get it leaves with "daemon already running". A file is a leftover only when dialling it is refused; any other failure leaves it in place. No waiting, no retry.
- Tests: the tests of the claim in `core/gateway/transports`, those that hold a Core between bind and listen, and two starters on one leftover fail on the old code. `TestDaemonRace_FirstBoot…` waits on signals, compares the loser's whole output, and its children end with it or when the parent is gone. With `listen` delayed it fails on the old code and passes on the new.
- The successor of an update can't lose this race: `self-update` waits for the death of the old process, and the lock goes with it.
- Windows: a named pipe can't have this race. The first instance is made in one step that fails when the name exists, so there is no moment between bind and listen; the second Core gets "daemon already running". Read in the code of the pipe library, not run on Windows.

## Fault 2: a Core that keeps the processors busy and grows

- Cause: `internal/engine/manifold/resolver/resolver.go`, `fetchManifest` (as of b988305b). When the host of raw files refused (429, 5xx, no connection), the git fetcher was asked next and cloned the whole repository into memory for one file. A new Core starts a home refresh by itself, which reads the manifests of up to 30 popular repositories a shelf, 8 at a time, chromium among them.
- It isn't the folder, the parent, the reader of the log, the socket or the databases: none of those, alone or in pairs, makes a Core spin (numbers below).
- Shown: release binary, raw.githubusercontent.com answering 429: about 3.7 processors, 6.7 GB after 27 seconds, ended at its limit of 8 GB. The goroutines are in `gogit.CloneContext` → `packfile.Parser.indexObjects` and `resolveDeltas`.
- Since: the fallback b652fd57 (2026-04-02); unasked since the home refresh ace6b66b (2026-09-30). The merge base with develop does it too: 1.9 GB after 15 seconds, ended at 4 GB.
- Can a person meet it: yes, with a new folder on a network where that host is blocked or limits them.
- Mend:
  - What Core reads by itself goes through `ResolveFoundArrow`: raw files only, never git.
  - What a person names keeps git, also when the raw host refuses. It asks for the commit, its folders and the one file, into a folder of its own with limits on size and time, and removes the folder after. A server that can't send one file sends the snapshot, within the same limits. A host that fails there is asked for nothing more. Folders left by a Core that was ended are removed at the next start.
  - 429 and 403 with a wait are obeyed (`core/throttle`), and a refresh that met a busy host waits at least a minute.
- `Quiver.log` stopped with the reader of stdout; now the file is written first, and stdout through a buffer that drops lines when nobody reads.
- A line logged after the logger was closed opened `Quiver.log` again, and nobody closed it any more. Such a line now goes nowhere.
- Tests, each failing on the old code: discovery clones nothing (60 and 120 clones before), browse, refresher and scheduler on a busy host, the outlet of the logger, a server that refuses a single file, a delta whose file is larger than the limit.

Not certain: whether the Cores seen before did exactly this. It fits (processors, 10 GB, a machine that started many Cores), and nothing else I tried spins, but I had no dump of one of them.

### Members of a collection

- They are read with `ResolveFoundArrow`, each once, and one that fails leaves the rest: `Follow` records it and `GET` answers `resolved: false`. `GET` asks again for those that failed before; until now they stayed unread until the collection was followed anew.
- A host that names a time to wait isn't asked again before it is over (`resolvers/waits.go`), by a collection, a search or the home refresh. Raw files and refs are counted apart.
- Local members, files of the collection's own repository, keep git: that repository is the one the person named.
- A member on a host without raw files stays unresolved in the collection until somebody opens or adds it.
- A page of a collection with members that can't be reached now waits for them, eight at once, where it skipped them before.
- Tests: the host is asked once for two members (fails without the wait), a broken member leaves the rest and is asked once, a member that failed before is asked again, nothing is cloned.

### After the mend

| Release binary at 8da8872a, 75 s, limit of 4 GB | processor, in all | memory |
|---|---|---|
| raw host answers 429, wait 30 s | 0.3 s | 105 MB; asked again after a minute |
| raw host blocked | 2.1 s, nothing after the first 21 s | 91 MB, flat |

The memory of the blocked case varies: 90 to 95 MB in some runs, 253 to 319 MB in six others, of this code and of the commits before it, always flat after the first seconds. Core reads the list of refs of up to 60 repositories then, once. I take the difference to be that, but took no heap profile.

### What a fetch through git costs

| Repository, one file | time | memory | disk |
|---|---|---|---|
| kubernetes, README | 1.9 s | 47 MB | 1 MB |
| linux | 1.6 s | 22 MB | 3 MB |
| chromium | 4.9 s | 53 MB | 18 MB |
| quiver.core, ARROW.md | 0.5 s | 19 MB | under 1 MB |
| gitlab-runner (GitLab) | 1.2 s | 29 MB | not noted |
| inkscape (GitLab) | 0.9 s | 19 MB | not noted |
| kubernetes, from a server that sends all | 9.4 s | 146 MB | 48 MB |

Measured at a424c55b; the commits after it don't change what is asked of these hosts. GitHub and GitLab send the single file; Bitbucket isn't verified.

## What was taken away, one minute each

Processor seconds in the minute, and memory at its end. All 23 cases of each binary stayed alive and ended within 0.1 s of SIGTERM.

| Binary | nothing taken away | all other cases |
|---|---|---|
| test binary, b988305b | 4.2 s, 271 MB | 1.9 to 4.4 s, 87 to 282 MB |
| release binary, b988305b | 1.1 s, 71 MB | 0.3 to 2.0 s, 70 to 141 MB |
| test binary, 078d82b1 | 2.0 s, 86 MB | 0.5 to 2.3 s, 71 to 208 MB |
| test binary, mended (b504a7fb) | 1.45 s | 1.4 to 4.1 s, 80 to 257 MB |
| release binary, mended (b504a7fb) | 1.54 s | 1.4 to 2.4 s, 73 to 106 MB |

The cases: parent, reader of stdout, of stderr, folder, socket file, database files; every pair; and parent, both readers and folder together. The processor time is the home refresh, with or without anything taken away.

- About 100 more Cores that lost everything at a random moment of their first 12 seconds: none spun. 378 Cores whose folder went while they prepared it: they ended with a reason or stayed quiet.
- Release binary on a full disk (from the start, and later) and with its folder deleted: goes on, answers reads, answers a config change with 500 on a full disk, 0.03 to 1.5 s of processor in 30 s.
- Folder or database gone: Core goes on and answers, with an error where it has to write a database. I left that as it is: it neither spins nor grows, a stop still works, and arrows that run keep their Core.

## Where the layers' internal folders went

| Was | Is | Why |
|---|---|---|
| `app/internal/readmodel` | `sqlite.CloseDB` takes nil; `discardDB` in `app/container.go` | the container is its only user |
| `app/internal/legacydevice` | gone | the device store gets the path of `device_store.db` and calls `sqlite.ImportLegacyFile`, as the collections do |
| `app/repositories/internal/lookup` | `repositories/lookup.go`, not exported | only wiring |
| `app/repositories/internal/preinstalled` | `arrow/preinstalled_probe.go`; the options are in `repositories/arrow_options.go` | the probe serves `arrow`; the marks come from `runtime`, which `arrow` may not import |
| `app/repositories/internal/manifestrefresh` | `runtime/manifest_refresh.go`, `manifest_catalog.go`, `update_targets.go` | it is the runtime's hook |
| `app/repositories/internal/shelfconfig` | `recommendation/config_from.go` | it makes that package's config |
| `app/repositories/internal/keepusage` (only on claude/atlantis-runaway) | `arrow/keep_usage.go`, `usage_catalog.go` | it measures an arrow's folder |
| `api/internal/contractexample` | `tests/contractexample` | only tests use it. `tests/kit` can't hold it: it imports the API, whose tests need it |

`importLegacyDB` and `setAsideLegacyFile` are no longer public. Tests: a device paired with an earlier release authenticates, from a file made with that release's table; a file that can't be renamed stays and is no error; a second start takes nothing over again; a file that is no database is an error.

## Tests that failed now and then

- `TestCrash_MidInstall`, `MidUninstall`, `MidUpdate`: their step took one second, which a busy machine doesn't see. With the crash 1.5 s later, MidInstall and MidUpdate fail on b988305b too. The step now says on a pipe of the test that it has begun and goes on when the test lets it. So do the steps behind MidStop, the shutdown during an install, `TestEdge_WhileInstalling` (three tests before) and `TestReliability_ServiceSelfTermination`, which stood on the same second or on less. The updates of `rolling-tool` and `stable-tool` are held the same way; they polled for a file. The other sleeps in fixtures are programs that run until they are stopped. Core remembers the answers a run was given, so an update after a held one says that it isn't held.
- `TestNew_ConsoleLogs_ServeTheDaemonsOwnRecords`: Core's own end, not the test's. The record of the console's request is logged when its WebSocket ends, and that can be after the logger was closed; the file was opened again in a folder the test was removing. Before: 13 and 16 failures in two times 3,200 runs. After: 0 in 3,200 on each branch.
- `arrows.auto_retry` is gone from the config, the documents and the generated specs. A file that still has it is read without an error (`TestConfiguredAt_ASettingThatIsGone_IsPassedOver`); setting it through the API is now an unknown setting.

## One place that writes a row (33)

`repositories/arrow/internal/cataloguing` is gone. `advance/add.go` holds `Add` and `AddDependency`, and `create` there is the only place that sends `AddArrow`; `Adopt` uses it too. `Remove` is in `arrow.go`, `MarkUserInstalled` in `marks.go` beside the other marks. The tests went along. Two things differ:

- A dependency and an adopted arrow take over the stars their repository has, as an added one did.
- When `Add` finds a row that somebody changes at that moment, it answers `ErrStateViolation`; it let the raw error through before, a 500.

`store.go` had 693 lines (662 at 1414726d) and is split by what is asked, without a change: `named.go`, `searching.go`, `stars.go`, `option.go`, `store_options.go`, `cache_error.go`. On claude/atlantis-runaway it was split already.

## The stars (34)

`repositories/arrow/internal/starcheck` is gone. The version check asks `RepoMetadata` and records the answer on the rows of the repository (`versioncheck/stars.go`); what is known without asking is `store.KnownStars`.

- An arrow in the library that isn't installed: the version check does run for it. Opening its page starts one for every row of the catalog (`CheckStale`), at most once per `arrows.version_check_ttl` (1 h); only the check at intervals is for installed rows alone. So nothing had to be added. With a `version_check_ttl` longer than `star_ttl`, the stars wait for the version check.
- New by this: installed arrows get their stars at the intervals too, without anybody opening a page.
- At most once per `star_ttl`, whether the host answers or not: the time is on the rows, so it holds over a restart. The one exception is a limit GitHub names with a time. It holds for every repository (`repo_metadata_cache.go`), nothing is recorded, and the next version check after it asks again.
- The stars have 30 seconds of their own after the look at the refs. Who stops waiting for the host leaves at once, so a shutdown doesn't wait for GitHub (on the misc branch it did inside the cache; claude/atlantis-runaway had that already).
- A shutdown no longer waits for a check that the opening of a page started, as it never did for the version check. An answer that comes that late is lost and asked for again.

## The same pattern elsewhere

Looked at, none goes on at once after an error that stays: filelock `Hold`; gateway `Lender.receive`; the pumps in `api/ws/client.go`; console `log_session.go`; recommendation `scheduler.go`; arrow `watch.go`; `appwatch.go`; `surface_probe.go`; `stopping.go`; `drain.go`; lifecycle `settler.go` and `updater.go`; transcript `keepLimit` and `reading.go`; vault sweep; netbridge `renewal.go`; wizard `base_process.go`, `linux.go`, `execution_impl.go`; `fns/strategies/remote.go`; provider `transport.go`; asynx delivery and its shards. `withRetry` of the collections did, three times for each member; it is gone (below).

## Checks

### 2dd27fb1 and da23a83a, the last ones

- `make fmt` and `make build-docs`: no difference. golangci-lint v2.12.1: 0 issues, over everything on 2dd27fb1, from b988305b on da23a83a. gosec: 0. `go vet` for linux, windows and darwin: clean.
- 2dd27fb1: the job `test-coverage` as ci.yml has it, its packages dealt to three containers: 237 packages with -race, 0 failures, 96.9 % (90 % needed). Integration tests with -race: 19 packages, 0 failures.
- claude/atlantis-runaway: the round ran on 5d79352d. Unit tests with -race: only TestIsListenedOn and TestIsAnswered fail (no IPv6 here). Integration tests with -race: 22 packages pass; in `advance`, `TestAdvance_AMissingValueOfTheTarget…` failed, because the test wrote a second `variables:` into a fixture that has one since the pipes. da23a83a changes that one line of the test; all 38 tests of `advance` pass on it.
- Not repeated, as LEAD.md says for 33 and 34: the crash tests under load, the pairs and the blocked host. By my reading 35 to 38 don't touch them either: comments, signatures, tests and lint. The nearest change is `repo_metadata_cache.go`, which asks for the stars only. The time and memory of Core behind a blocked host are therefore of 8da8872a, not of these hashes.
- GitHub's CI on 2dd27fb1: every job passed, the unit tests on ubuntu, windows and macos too.
- Three separate reviewers read the commits after 40c918ac. What was right is mended: an arrow inside another collection read the wrong file, a short wait could end a longer one, a limit of a minute was kept for ten, the stars shared the time of the look at the refs, and a lost check of an unreadable device file is back.

### Before

CHECKED 8da8872a (claude/atlantis-pr-misc-runaway): green.

- `make fmt` (gofumpt 0.12, goimports) and `make build-docs`: no difference. `golangci-lint` over everything: 0 issues. gosec: 0. `go vet` for linux, windows and darwin: clean.
- The job `test-coverage` in golang:1.26-alpine, with -race, -p 1 and -parallel 1, its packages dealt to three containers side by side: 239 packages, 0 failures, 96.9 % (90 % needed).
- `go test ./...`: 239 packages, 0 failures. Integration tests with -race: 19 packages, 0 failures.
- The three crash tests side by side: 336 runs, 0 failures. `TestNew_ConsoleLogs…`: 3,200 runs, 0 failures (13 and 16 before).
- 3,200 pairs of Cores under load: 0 failures, no process left behind. 500 pairs on claude/atlantis-runaway at 97252950: the same.
- Raw host blocked, limit of 4 GB, 75 s: 2.1 s of processor, 91 MB, nothing after the first 21 s. Answering 429 with 30 s: 0.3 s, 105 MB, asked again after a minute.
- 97252950 beside it: lint, docs, vet and gosec clean, integration 23 packages without a failure, unit tests with only TestIsListenedOn and TestIsAnswered failing (no IPv6 here).

## Not done or not certain

- Windows and macOS: only vetted here. CI runs the unit tests there; see its state above.
- The runaway has one dump of the goroutines (the one Go prints when memory ran out), no processor profile and no second dump.
- The full disk was tried only with the mended binary. What was taken away wasn't measured again after b504a7fb.
- A Core of an earlier version takes no lock, so started at the same instant it can still take the socket file of a new one.
- `<socket>.lock` stays on disk, like `core.lock`. In a shared folder another user can't take over the same path afterwards.
- A Core killed between locking and making a clone's folder leaves an empty lock file. On a file system without locks, left clones aren't removed.
- A manifest behind a linked folder with `..` in its path is resolved by the text of the path; a link into `.git` is a failed fetch.
- Lines for stdout still in the buffer are lost when Core crashes; `Quiver.log` has them.
