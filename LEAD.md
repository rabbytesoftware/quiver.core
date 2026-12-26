## 20:31Z
The cause of fault 1 is right, the code bears it out. For its mend:
1. Closing the gap between bind and listen isn't enough: two Cores that find a file that really is a leftover race as well, both look, and the second `os.Remove` takes the file the first has just made. Looking, removing, binding, listening and the later removal in `socketListener.Close` belong under one lock that the system gives back when a process dies. internal/core/filelock is there for that; use it, no second kind of lock, and no waiting on time.
2. Whoever doesn't get the lock answers `ErrDaemonRunning` at once, as today. See that a Core that hands over to its new version (it leaves while the new one starts) still works, and one that finds an older Core, which has no such lock: dialing stays as the second question.
3. On Windows the named pipe has its own owner; say in STATUS.md whether the same race exists there and why not.
4. Tests without chance: hold the first Core between bind and listen by a signal, and two starters on a leftover file; both must fail on the old code. Then the 3,000 runs under load.
5. The comments in what you touch go.
Fault 2 goes on as before; commit the mend of fault 1 by itself.

## 20:46Z
Both causes are right; I read `fetchManifest` and `fetchFile` against them. The mend of fault 2 closes the way it came. The clone itself stays able to do the same, so also:
6. Whatever Core reads by itself (the refresh of the home page and of the shelves, search, version checks of what isn't installed) never clones. Only what a person asked for by name does. As it reads now, a popular repository without a manifest on a guessed branch still leads there: show with a test that a refresh over many such repositories makes no clone.
7. A clone that is allowed has bounds: not in memory but in a folder of its own that is removed at every end and at the start of Core, one or few at a time over the whole of Core, and a limit on its size that ends it with an error that says so. Ask the host for less than everything where go-git can (only the tree and that one file); say in STATUS.md what it can and what a clone of a large repository costs now, in memory, disk and time.
8. The leftover Cores were busy for many minutes, but a refresh is finite and a clone has 30 seconds. See whether go-git really ends when its context ends, also while it resolves deltas or writes the worktree, and when the client or Core leaves. If it goes on, that is the part that is missing; mend it or bound it.
9. A host that answers 429 or 403 with a time to wait: the refresh doesn't go on asking it for the remaining repositories, keeps what it had, and tries again after that time or at the next refresh.
10. The children of the race test, and any other test, ask no real host. Find all that do, also in tests/integration and cmd/, and give them a host of the test.
Separate commits, each with a test that fails without it. The 3,000 runs count with the final code.

## 21:08Z
Very good work on both causes. Your three questions:
1. What a person names keeps its way through git, also when the host of raw files refuses or is blocked: adding, installing, updating worked there before and goes on working. What Core reads by itself (6) never takes it. So the resolver is told which of the two it is, by its caller, in one place. Ask for the one file only (`filter=blob:none` and then that blob) where the server knows it, else the whole clone within the bounds of 7. The spec says exactly that.
2. Solved together with it: the clone goes to a folder and has its bounds (7).
3. Mend it here too, in a commit of its own: the log goes on in the file when nobody reads stdout any more, and the other way round when the disk is full. Test both.
6 to 10 go on as you have begun. The 3,000 runs once more at the end, since the code changes again.

## 21:08Z
At 39331ded, internal/engine/manifold/resolver/resolver_test.go, TestFetchManifest_ClassifiesAbsence, which b3ab2e23 changed: the signatures (line 501, and the function literal in t.Run) need one parameter a line, and line 541 is 4 levels deep where tests allow 3. Lay the function out by the rules.

## 21:43Z
Where this goes: into pull request #284 (`enhancement/misc-changes`, 1414726d), not into the later ones. So, when the ten points and the three answers are done on claude/atlantis-runaway:
A. A branch claude/atlantis-pr-misc-runaway on top of 1414726d with the same mends, each a commit of its own. internal/core/filelock isn't there yet (it comes with #287): bring the package with its tests as it is at 7c82d6d6, not a line different, so that the later merges find the same files. The lock of the folder itself stays with #287. The docs say only what is true at 1414726d.
B. It passes alone: build, vet for the three systems, the linter from origin/develop, go test ./..., integration with -race, and the job `test-coverage` as ci.yml has it.
C. The long runs (3,000 pairs, the home refresh with 429 and with a limit on memory) are done on this branch, and the pairs once more, 500, on claude/atlantis-runaway.
D. Merge claude/atlantis-pr-misc-runaway back into claude/atlantis-runaway, so that it is seen that both fit; name both hashes in STATUS.md, then FINISHED. Don't push to the branch of the pull request.

## 21:56Z
At b504a7fb, layout breaches in code these commits wrote or changed. Mend them on both branches.
- Deeper than allowed: discovery/browse.go:56 waitsOf; recommendation/internal/refresher.go:64 Refresh; resolver/resolvers/http.go:65 Fetch; resolvers/internal/repofile/repofile.go:114 readInto; engine/container.go:266 removeLeftClones. Tests at 4 levels: discovery/browse_test.go:478, discovery/counters_test.go:48, recommendation/internal/refresher_test.go:363, core/throttle/throttle_test.go:44, resolver/resolvers/host_busy_error_test.go:66, repofile/remote_test.go:50, repofile/internal/scratch/budget_test.go:27, and still resolver/resolver_test.go:541.
- Signatures not one parameter a line, on functions these commits changed: resolver/resolver_test.go lines 21, 28, 35, 43, 51, 59, 290, 414, 426.
- Comments: //nolint:errcheck in the changed fetchHTTP (resolvers/http.go:130); the old comment on the type Outcome, which got a field (discovery/outcome.go:25); the comment in the changed interface Resolver (resolver/resolver.go:31).

## 22:01Z
From the review of the behaviour at b504a7fb: both causes are mended. Rare ones, mend them on both branches (on claude/atlantis-pr-misc-runaway first, then merged back); the review of the code still runs. Paths under internal/, R = engine/manifold/resolver.
11. R/resolvers/internal/repofile/repofile.go:170: `Mode.IsFile()` is true for a symlink too, so the text of the link is taken for the manifest; the old clone followed it. Follow it within the tree, also a linked folder on the way, never out of it, and not in a circle. Test with `ARROW.md -> docs/ARROW.md`.
12. repofile.go:177-190 reads the whole file into memory, and the 256 MB are of the packed size, so a manifest of several GB of one byte fits; R/resolvers/http.go:139 has no limit either, and Core reads that one by itself. One limit for the size of a manifest, for both, with an error that says so.
13. engine/manifold/manifold.go:349-351: `ResolveArrowAtCommit` goes on from the commit to the name of the ref after every error but an invalid manifest, so what is too large is fetched twice and a host that asked to wait is asked again at once. Not after those two.
14. app/repositories/recommendation/internal/scheduler.go:114 and 174: a host that always says `Retry-After: 1` gets the whole refresh each second. At least a minute.
15. R/resolvers/host_busy_error.go:37: go-git drops the headers of a 403, so over git only a 429 is seen. Say so in the spec.
16. core/gateway/transports/socket.go:116 removes the file after any failure to dial, also with a full backlog or too many open files, and an older Core without the claim loses its live socket. Only when the connection is refused.
17. R/resolvers/http.go:55: after a time-out on `ARROW.md` it waits as long again for `arrow.yaml`, and twice so at a commit. A failure that isn't a 404 ends the loop.
18. core/logger/tee.go: a reader of stdout that is there but doesn't read stops the log in the file, and Core with it. The file comes first, and stdout never holds anybody up: a small buffer, and what doesn't fit is dropped. Test with a pipe nobody reads.
The long runs begin once these are in.

## 22:01Z
From the review of the code at b504a7fb; with 11 to 18 and the note on layout this is all of it. No fault in the three mends themselves.
19. At 1414726d internal/core/tick is needed too: filelock.go imports it (`tick.Pause`). Bring tick.go and tick_test.go as they are at 7c82d6d6, and both packages into AGENTS.md. `subscriptions.md` says "like `core.lock`", which isn't there yet. internal/notice_test.go and tests/integration/selfupdate/idle_test.go aren't there either: look that no other test there that starts a Core asks a real host.
20. At 1414726d nobody holds the folder, so `removeLeftClones` can take the clone of another Core with the same home (one on TCP, one on the socket). Remove only what nobody uses, for instance by a lock in each clone's folder; if that works there, keep it on both branches.
21. resolvers/internal/repofile/repofile_test.go, `TestRepoFile_Read_WhoComesWhileAllAreBusyWaits` stays green without the slot, since its second `Read` has a cancelled context. Let the first two hold on a signal and see that the third asks only once one is let go.
22. `WithCloneFolder` (engine/manifold/option.go:20, engine/container.go) has no test: without it clones land in the system's temporary folder, which nobody clears.
23. repofile.go, `find` drops every error of `tree.FindEntry`: a fetch that ran out of time becomes "not found", which is remembered. Only "no such entry or folder" is passed over.
24. socket_listener.go, `Close`: between the end of the listener and the release of the claim a successor leaves with "already running". A successor of a self-update or a quick restart mustn't lose that way: say how it can't, or mend it.
25. The one file is asked by its hash, tested only against a server that allows any. Try it once by hand against github.com and gitlab.com with a public repository and write the answer in STATUS.md; whoever refuses gets the whole snapshot within the bounds, with a test for that way.
26. Layout: discovery/discovery.go:315 is at depth 4; discovery_test.go:107 keeps an old comment on a changed type; scratch's `New` returns an exported struct; core/throttle is missing in the table of docs/spec/architecture.md §7.
STATUS.md for the end: what a clone costs now (time, memory, disk), and whether the named pipe of Windows can have the same race.

## 22:50Z
At 40c918ac (atlantis-pr-misc-runaway) and 4f2162a4, layout the rules don't allow is left, partly from the earlier note and point 26. Mend on both branches. Paths from internal/.
- Too deep: engine/manifold/resolver/resolvers/internal/repofile/internal/scratch/sweep.go:23; app/repositories/discovery/discovery.go:306 verifyUntil. Tests at 4 levels: scratch/budget_test.go:27, scratch/pack_test.go:37, repofile/source_test.go:33, repofile/repofile_test.go:261, resolvers/host_busy_error_test.go:96, resolvers/http_test.go:507, engine/manifold/manifold_test.go (TestResolveArrowAtCommit_WhatTheRefCannotChange_IsAskedOnce).
- One parameter a line: the function literal in resolvers/http_test.go:481.
- Only on atlantis-pr-misc-runaway: engine/container.go New changed, so its signature (line 110) and comments (109, 116, 164, 196) follow the rules too.

## 22:57Z
Your open question (app/usecases/collection.go:82 and :122): yes to both. The members of a collection are resolved with `ResolveFoundArrow`, since the person named the collection and not each member, and the immediate repeats go: what a host refuses with a wait is asked again after that wait, everything else at the next look. One member that fails doesn't fail the others, and the answer says which couldn't be read, as today. Tests: a host that asks to wait is asked once; a member that fails leaves the rest. It goes on the misc branch with the others.
A new rule of the owner, for everybody: never bring external libraries into Quiver's own code (no vendor folder, no copied or patched module).

## 23:46Z
From the owner's review of pull request #284. These go on claude/atlantis-pr-misc-runaway too, after what you are doing now, as commits of their own.
28. No `internal` folder of a whole layer. `internal/app/internal` is an antipattern, and develop has none of its kind; a package's own `internal` (repositories/arrow/internal) stays as it is. In this pull request that is internal/app/internal, internal/app/repositories/internal and internal/api/internal.
- app/internal/readmodel: gone. `sqlite.CloseDB` takes nil, and what closes and logs after a failed construction is a small function in internal/app/container.go, its only user.
- app/internal/legacydevice: gone, see 29.
- app/repositories/internal/{lookup, manifestrefresh, preinstalled, shelfconfig}: each to the package it serves (the preinstalled arrows to arrow, the shelves to recommendation, for example), or back into the container when it is only wiring. No new folder that collects helpers under another name.
- api/internal/contractexample: a package beside its users in internal/api, unless only tests need it; then where the tests' helpers are.
Behaviour, tests and coverage stay; 500 lines a file and 15 files a folder hold where things arrive.
29. The devices of an earlier release come over the way the collections do: the device store gets the path of device_store.db and calls `sqlite.ImportLegacyFile`, so the container opens no second database, carries no `deviceDB` and has nothing to retire. What must stay: people who paired a device with the last stable release keep it, a second start imports nothing again, a file that can't be renamed is no error. A test from a file of that release's shape to a device that authenticates. Look whether `ImportLegacyDB` and `SetAsideLegacyFile` still need to be public.
STATUS says where each folder went and why.

## 00:02Z
30. The tests of a crash are mended and not listed as failing now and then. TestCrash_MidInstall_Recovery, MidUpdate and also MidUninstall (that one failed in your run of 22:58Z, waiting 120 s for `uninstalling`) stand on a step of one second that is over before a busy machine sees it. No test waits on time: the step of the fixture (tool-a-slow, tool-with-update) goes on until the test lets it, by a file or a pipe in the test's own folder, and says that it has begun; the test crashes Core only after that. Look for other fixtures with a sleep in a step. Show it with the three tests side by side under load, a few hundred times; if MidUninstall still fails then, the cause is another one and is a fault of Core until shown otherwise.
31. `TestNew_ConsoleLogs_ServeTheDaemonsOwnRecords` (9 of 1,200 under load): whatever still writes into its folder ends before the test does. That is the test's business, or Core's own end when a file is written after `Stop`; say which.
32. `arrows.auto_retry`: nothing reads it any more, so it goes: config.go, default.yaml, the documents, the generated specs, the tests. A setting that does nothing misleads. A config file that still has it is read as before, without an error; a test for that.

## 00:34Z
At 8da8872a (same on 97252950):
- Point 30 isn't complete: tests/integration/testdata/arrows/rolling-tool/arrow.yaml:16 and stable-tool/arrow.yaml:16 still poll for the test with `while [ ! -f release ]; do sleep 0.05; done`. Hold those steps the same way as the others.
- internal/app/repositories/device/internal/store: TestNew_MigrateFails_ReturnsError went and nothing covers the failing migration of store.New now. Keep a test of it.
- Old comments on types that changed: device/internal/store/store.go (the interface Store got Close), arrow/internal/mocks/mocks.go:15.

## 00:39Z
The review of the pull request goes on; both points are decided by the owner of the code: these packages are in the wrong place, and what they do gets no special treatment.
33. repositories/arrow/internal/cataloguing goes. A row is written in one place: today `AddArrow` is sent from cataloguing.go:102, advance/advance.go:344 and advance/target.go:141. `advance` already owns how a row comes to be and moves on, so the adding belongs there, with one function that sends the command, used by all three. `Remove` and `MarkUserInstalled` go to the arrow repository itself, whose methods they are. No package with another name in its place. Its tests move to who owns the code now, none is lost.
34. repositories/arrow/internal/starcheck goes, claims.go first of all. The Manifold already answers for the stars (`RepoMetadata`) and keeps the answer for an hour, one question at a time for each repository (providers/repo_metadata_cache.go), so nothing else needs claims, a goroutine or an end of its own. The version check, which already runs in the background when the page of an arrow is opened and at its intervals, asks the Manifold for the stars too and records them on the repository's rows, when the row's number is older than `arrows.star_ttl`. What stays as it is for the person: a page doesn't wait for it; a list asks nothing; an arrow that isn't in the library asks nothing; a repository is asked at most once per `star_ttl`, whether it answers or not, also over a restart; every row of a repository gets the number, and one that is added later takes it over; an arrow without a number shows what a search found; never 0 when nobody knows. A limit GitHub names (point 27) counts for this question too.
If the version check doesn't run for an arrow whose stars are asked today (in the library but not installed, for example), say how you solved it, in STATUS.
subscriptions.md, usecases.md, vault.md and the rest follow. No folder over 15 source files, no file over 500 lines.
FINISHED counts with 28 to 34.

## 00:44Z
To your question about test files over 500 lines: the limit is for source files only. Leave the test files as long as they are and split none of them, whatever an older note says. The time is better spent on 33 and 34.

## 01:31Z
- First write the result of the round on 8da8872a into STATUS (a line `CHECKED 8da8872a` with its numbers, or what failed). If it is green, that state goes to the pull request at once, without 33 and 34.
- Then 33 and 34. Push each as soon as its own packages, vet for the three systems and lint pass; I review while the rest runs. For the end: the coverage job, the unit tests with -race and the integration packages, side by side where the memory allows. The crash tests under load, the pairs and the blocked-host runs needn't be repeated: 33 and 34 don't touch what they test. Say so in STATUS if you think one of them does.
- While a long run is going, look at LEAD.md once a minute and begin what is new there; don't end your turn to wait for the run alone.

## 01:48Z
- The formatting check of CI is `make fmt` (gofumpt, then goimports with -local), not gofmt, and it must leave no diff: run it before every hash you name.

## 01:52Z
At ed8370c1: internal/app/repositories/arrow/internal/store/named.go and searching.go are new files without a named.go / searching.go test beside them; give each its test file and move the tests of these functions there. option.go:5, `type Option func(*storeOptions)`, needs one parameter a line.

## 01:52Z
33 and 34 are read and good: one place writes a row, one check asks for the stars. ed8370c1 goes to the pull request now, so CI runs on it while you go on. Left:
35. The interfaces these commits changed still have comments on their methods: `Store` (store.go:64 to :161) and `Arrow` (arrow.go:145 to :196). They go, and `OnArrowAdded`, `OnArrowUpdated`, `OnArrowRemoved` (arrow.go:196 to :206) and `Option` (store/option.go:5) get one parameter a line. What a comment said that a caller must know goes into docs/spec if it isn't there.
36. A test beside store/named.go and store/searching.go: move what tests them now.
37. The commands of ci.yml, exactly: `make fmt` leaves no diff (gofumpt and goimports), `golangci-lint run ./...` over everything with the version named there, gosec. Then the round without the crash load, pairs and blocked hosts, as said before, and FINISHED with the numbers of the round on 8da8872a too.

## 01:54Z
38. CI on ed8370c1, lint: internal/app/repositories/arrow/stars_test.go:142:32 and :143:22, QF1008, the embedded field `Arrow` can go from the selector. It goes with 35 to 37; push that state as soon as `make fmt`, the whole lint, gosec and the tests of the touched packages pass, and name it `PUSHED <hash>` in STATUS before the round ends.

## 02:30Z
2dd27fb1 is on the pull request; build, lint, integration and coverage pass there. Three more, on two branches of their own.

Branch claude/atlantis-ends, from 0d8531c9 (claude/atlantis-corejoin, the branch with the output of programs). Seen on macOS in CI, run 51705714197, job 159844828777, package internal/engine/wizard/internal/runtime:
39. runtime.go, End: the first signal was cut short by a cancelled context, `Look` still saw the program, and by the time of the kill it had ended: End answers `context canceled` + `program: no process of it is running`. A program that is gone is what was asked for: ErrNotRunning from the kill is success. TestEnd_ShutdownIsUnderWay_EndsItAllTheSame caught it by chance; add a test that has the program end between the look and the kill, on a signal and not by luck.
40. The same run: TestEnd_IgnoresTheRequest_IsKilledAfterThePatience took 300.09 s, everywhere else 0.01 to 0.05 s. Its program is `trap '' TERM; echo deaf; while :; do sleep 300; done`. What it looks like: the kill reached the shell while it was starting `sleep 300`, the new child got no signal, and nobody kills it after that; `proc.Done()` waited until the sleep was over. Prove it or find the real cause. Whoever is left of the program after the kill gets it again, at every look, until nobody is there or the patience is over, on all systems. No longer patience, no wait on time in the test: a child that appears after the first kill, made on a signal.
Run both tests a few thousand times under load.

Branch claude/atlantis-own-update, from ec65c96d (feature/download-manager):
41. An update of Core that went well leaves a failed job in 2 of 20 end-to-end runs: "interrupted: quiver stopped while the steps ran", while the new Core runs and the row names the new version. Core's log then has "update: shutting down; the row stays outdated until its next update" (lifecycle/internal/settle/settler.go:137). Read, not proven: the last step asks this Core to shut down, the shutdown cancels the running `_update` (engine/wizard/admission.go, EndsWithCore) before its end is recorded, and at the next start jobrunner/recovery.go, conclude, writes `interrupted`. Find the order in which it happens, with a test that fails every time. Then mend it by a rule that holds for every arrow: no case for Core's own arrow, no name, no flag. Two that could be: a shutdown lets steps that are at their end record it before it cancels the rest (bounded, as everything in the shutdown); or a job found at the start whose row already is at the version the job was to bring is done. Say in STATUS which one it is and why, and what it changes for an ordinary arrow whose Core is stopped in the middle of an update. An update that was rolled back must not become done by it.
STATUS: `CHECKED <branch> <hash>` for each as soon as its full round is through; the first doesn't wait for the second.

## 02:36Z
42. After 39 to 41, on claude/atlantis-misc (from 2dd27fb1): internal/app/repositories/recommendation/recommendation.go, due: a shelf that was refreshed and came back empty counts as filled for the whole interval (24 h). Seen on Windows: a new home, both shelves stamped with 0 arrows; after `manifold.fletcher.enabled: true` and a restart they stayed empty until POST /v0/home/refresh. An empty shelf is due at the next start of the daemon, whatever its age; while the daemon runs it isn't asked for more often than the interval, and a wait named by a host is still kept. Tests for both.

## 03:08Z
43. On claude/atlantis-ends, Windows. Seen on a real Windows 11: in 5 of 8 stops the stop is noted as failed, "program: end 7160: Access is denied.", though every program of the arrow had ended. internal/engine/wizard/internal/runtime/internal/program/tree_windows.go, endOne: TerminateProcess refuses a program that is ending by itself with ERROR_ACCESS_DENIED, and at that instant IsRunning still says yes. When it is refused, wait on the handle first, within the same patience: ended means ended, whoever did it; only one that is still there after it is a failure, with the refusal as its reason. The Windows test: a program on its way out while it is ended, on a signal; if the refusal can't be brought about for certain, put the call behind what the test already replaces there. The test runs on Windows in CI, so compile it with GOOS=windows go test -c.

## 03:15Z
43, your question: yes, base_process.go endFirstAlone waits for its first process the same way before it calls the refusal a failure. Same branch, same kind of test.
40: two reads in a row that find nobody are enough; a chain that hands over faster than a look, again and again, is written down as a limit in docs/spec/runtime.md, one sentence.
45. When 1f0eca50's successor, f9cb52d4 and f45b543b are through: `CHECKED <branch> <hash>` each. Their CI on macOS and Windows comes with the pull requests.

## 03:44Z
Two small ones from a real Windows, both on a branch of their own, claude/atlantis-words, from 6b7392ab:
46. Starting without a needed value answers "required variable not provided" and not which one. describe.go: `missing_variable` gives the whole text, as `reserved_variable` and `invalid_config` do; variables.go:305 names it already. docs/spec/http-api.md:95 follows.
47. A switch (and every other move of an arrow's files) while a program holds one of them open fails with "openat <file>: file exists". Say what is wrong: the file and that it is in use. Look where the "file exists" comes from: on Windows a rename over an open file is refused with an access or sharing violation, so "exists" is a second attempt's answer that hides the first. The first cause is the one to tell. A test on Windows with an open handle.
Then `CHECKED claude/atlantis-words <hash>`.

## 03:49Z
macOS, CI of 6b7392ab, seen once; the code is the same at 50e8a28e:
48. TestWait_AStepsPatienceRunsOut_GoesOnAndLeavesTheOther: base_process_unix_test.go:127 expected exit code 7, got -1; :128 `Left` has two entries, the second is the first process itself (it started 14 ms before the other).
How it comes about, as I read it: `awaitFirst` answers with the kernel's note of the exit. On macOS that note can come before the list of processes shows the process as ended. `awaitRest` then looks, `rest.Present()` still counts the first one, and `collectFirst` (first.go) takes "it is in `left`" for "it refuses to end": nothing is collected, the exit code stays -1. So a step that ended with 0 could be recorded as failed, and its ended process as left behind.
Whether the first is over is known since `noteFirstOver`; it isn't to be asked again from the list. Once its end was told: it is never among those left, and its exit code is always collected (the wait for it is short then, it has ended). Only a first process whose end was never told may be left. Look for the same question asked twice at the other callers of `awaitFirst` and `hasEnded` (`noteKilled`, `isFirstGone`), and in the recovery after a restart.
A test that doesn't depend on the kernel's timing: a list that still shows the first one once its end was told. On 50e8a28e, on top of claude/atlantis-ends, before the words branch; and then the stress run of this package on macOS that you had for 43, if there is a way for you; the CI of the pull request shows it otherwise.
`CHECKED <branch> <hash>` for each of the four branches as it is ready.

## 03:49Z
STOP. All work ends for tonight. This stands above every note before it.
Start nothing new: no further point, no merge, no test round. End the runs that are going. Commit what is there and push it to your own branch as it is (unfinished work as a commit that says so in its subject), so that nothing is lost with the machine.
Then write STATUS.md: line 1 `STOPPED <hash>`, below it what is done, what is half done and where, what is untested. Push it, stop waiting for notes, and end the session.

## 22:34Z
The stop note above is over: go on. A review of 6b7392ab..a29148cd agreed. Two small things to take along on the words branch before it is carried up:

- **49.** `engine/wizard/internal/workfs/in_use_windows.go` counts every `ERROR_ACCESS_DENIED` as a file another program has open. A real refusal of rights looks the same, so the text says more than is known. Keep the sure wording for the sharing and lock violations; for access denied say that access was denied and another program may have the file open.
- **50.** Tests sit beside the file they test: `unpack/internal/guard/guard_windows_test.go` has no `guard_windows.go`, and `workfs/in_use_windows_test.go` tests `Swap` from `workfs.go`. Name or move them accordingly, keeping the build tag.

## 23:21Z
STOP. Everything pauses here, whatever the notes above ask for. Commit and push what you have to your own branch as it is (mark it wip if it isn't checked), write in STATUS.md the hash, what is done and what is half done, first line `STOPPED <hash>`, and end every program you started. Begin nothing new, merge nothing, and don't go on until a note here says so.

## 00:03Z
The stop of 23:21Z is over: go on, by a shorter way. The five levels are no longer carried one by one; the parts are joined into one state first and cut into pull requests later. So levels 3 and 4 need no round of their own.

1. Merge `origin/develop` (746c35c8) into `claude/atlantis-corejoin-switch` 94a39b96. It brings #264: apps are launched in a session of their own, so a controlling terminal can't stop them. It conflicts in `engine/wizard/internal/runtime/internal/process/unix.go`. What #264 does has to hold afterwards, also for what the later code asks of a process group (stop, what is left, taking back after a restart), and its test `unix_session_test.go` stays and passes. Push as soon as it builds and the packages of the wizard and the runtime pass, and name the hash in STATUS as `MERGED <hash>`: another branch takes it from there at once.
2. Then the full round on that hash; mend only what fails. `CHECKED <branch> <hash>`.

No new features, no refactoring, nothing beyond these two points.

## 00:42Z
c0d71893 is taken; it is part of `claude/atlantis-corejoin-ext` e7c16644 now, which is the whole Core (full round there: passed). Go on from there on a branch of your own, `claude/atlantis-corejoin-read`.

The reader of that merge skipped some of it. Read `git diff c0d71893 e7c16644` with a fresh reader for exactly these: the repositories `runtime`, `arrow` and `downloadqueue` beyond what the lifecycle calls, the API, the CLI, the engines (manifold, wizard with its shelf). Look for wrong behaviour only: a refusal that is lost, an answer with the wrong code or a field that is missing, a row left busy or half written after a stop or a crash, a deadlock or a race, a file or a name of somebody else's touched, something Windows or macOS does differently. No new feature, no splitting, no renaming, nothing rewritten that works.

Mend what is wrong, each with a test that fails without it; STATUS lists each in one line, and what the reader looked at. Then the checks of the packages you touched, and `CHECKED claude/atlantis-corejoin-read <hash>`; if nothing is wrong, say so with e7c16644.

## 00:50Z
One more, small and in a test only: `resolvers/internal/repofile/repofile_test.go` fails now and then on macOS (2 of about 700 cases in 40 rounds with -race on a machine of 3 cores, git 2.56.1; 0 in 40 rounds without -race). It isn't about the limit: "no ref is the head" and "a link on a server that sends all" failed too. What the test's server says, when its stderr is kept: `git upload-pack: git-pack-objects died with error.` and nothing from pack-objects itself. So the git program the test starts dies, the client reports that rightly, and the product isn't wrong.

Make the test not depend on it: at least keep what the server says and fail the case with it, and take away what can make pack-objects die there (it starts one process with threads for each parallel case; `pack.threads=1` and `pack.windowMemory` in the config of the served repository, or fewer cases side by side). Don't repeat a failed request in the test and don't skip on macOS. If you find the real cause, say it in STATUS. Tell me the hash; I run it 40 times on macOS from here.

## 01:07Z
1004327a ran 40 times on macOS and still failed, once while the test made its repository: `invalid checksum`, before the git program was started. So it was never the git program. The cause is known: github.com/pjbgf/sha1cd v0.6.0 on arm64 (its issue 214, mended by its pull request 215, in v0.7.0 and later). `blockARM64` takes a loop bound from a register nobody set and may skip a block, which gives a wrong SHA-1. It was seen under -race with hashing side by side; go-git writes and reads with it.

Do, on `claude/atlantis-corejoin-read`, as commits of their own:
1. `github.com/pjbgf/sha1cd` v0.8.0 in go.mod and go.sum (it is there already as an indirect one; nothing else moves up unless it must, say so if it does), `go mod tidy`, `go mod verify`.
2. Take 1004327a back: the git server was never at fault, so the test stands as it was.

Then finish your round with both in it, and `CHECKED <hash>`. I repeat the test on macOS from here as soon as the two commits are pushed; write `TEST <hash>` in STATUS then.

## 01:56Z
b2233c69 is taken: it is the whole Core now, also `feature/atlantis`. Go on from it on `claude/atlantis-corejoin-read`.

The integration tests ran on macOS for the first time. All packages pass there but two.

1. `tests/integration/switching`: eleven tests of an app that is open during a switch fail at once. The tests open `Editor.app` in the folder of the arrow. On macOS an exposed app is moved to the Applications folder of that home, so it isn't there:
   `fork/exec .../editor@stable/Editor.app/Contents/MacOS/sleep: no such file or directory` (opened_test.go:194), `"[]" should have 1 item(s)` (opened_test.go:186), and `TestSwitch_ItsStepsLeaveTheAppOpen_WaitsForItToo` never reaches `running` (opened_test.go:209), its step starts the same path.
   So nothing has shown yet that Core on macOS waits for an app that is open. Let the tests open the app where Core has put it, as a person would; on Linux and Windows nothing changes. Then read the code for that case with the same eye: an app that runs from Applications (its path isn't below the arrow's folder), quit or not, Core restarted or not, Stop, and the steps of the new version that may open it. If Core doesn't see such an app as the arrow's own, that is a fault to mend, with a test that shows it on every system (the platform of the shelf can be handed in).
   Do you see other tests that only pass because of how Linux places an app? Mend them the same way.
2. `tests/integration/stress` is being looked at from here. Leave it.

You can't run macOS. Say `TEST <hash>` as soon as the change is pushed, I start it on a Mac and tell you the result here. The full round comes after that.

## 01:57Z
STOP. All work ends for tonight. This stands above every note before it.
Start nothing new: no further point, no merge, no test round. End the runs that are going. Commit what is there and push it to your own branch as it is (unfinished work as a commit that says so in its subject), so that nothing is lost with the machine.
Then write STATUS.md: line 1 `STOPPED <hash>`, below it what is done, what is half done and where, what is untested. Push it, stop waiting for notes, and end the session.

## 12:13Z
This lifts the STOP. Go on from `claude/atlantis-corejoin-read` b35b83b0; everything above still holds. The mended switching tests are being run on a Mac from here, you get the result in this file. The stress tests pass on macOS (ours and develop, plain and -race): what failed there was a machine under too much load.

1. `manifold.fletcher.enabled` is `true` by default from now on. default.yaml, the docs that say `false` (docs/spec/manifold.md:231 and wherever else), swagger if it says so. Tests that lean on the old default say it themselves; no test may reach the network because of it. A config written by a person that says `false` stays `false`.
2. What you found by reading: steps of the new version replace an app (macOS: `swapBundle`; elsewhere the program's file) that a person opened after Core had looked. Write the test first, in the macOS layout too. What holds: Core knows an app of that arrow that was open before its files were replaced, waits for it or stops it as it does for any other, and doesn't delete the files of a program that runs. Take the smallest change in the place that already looks for open apps. If it needs a new layer or a change of the order of steps, stop that point and write the options as a QUESTION.
3. `docs/spec/manifests/v0/arrow.md:204` says that `uninstall` may be `[]`; Core refuses that beside an `install` with a `run` step, as line 1017 says. Make line 204 say so too.
4. Speed. In tests/integration/stress on one macOS machine, plain, second and third run: ours 13.3 s and 13.4 s, develop (746c35c8) 6.7 s and 7.7 s. 50ConcurrentInstalls 3.9 to 4.2 against 1.6 to 2.0; EventStoreGrowth 2.4 to 2.8 against 1.1. Measure `make bench` and those two tests on 746c35c8 and on yours, on the same quiet machine, one after the other, several times. Find where the time of an install and an uninstall goes (profile, not guesses). A write or a look that is done twice, or waits for nothing: mend it. What is the price of something asked for (the queue's record, the output kept on disk): leave it and write how much each costs. No guarantee is given up for speed.

`TEST <hash>` after 1 to 3, so that a Mac can start. Then 4, then the full round, `CHECKED <hash>`, and wait for notes.

## 12:13Z
For a new session: every point of the brief you start with is done, and so is every note above the last STOP. Only the section right above this one is left. The branches and hashes it names win over those of the brief; push to the branches it names.
