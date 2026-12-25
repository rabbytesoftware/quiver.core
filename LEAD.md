## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:46Z
Your question on recovery_row.go, lifecycle: yes. A step of an install or an update that outlived Core is ended, with an interface or without one, in the background as today; the row leaves `updating` or `installing` only after that end, and the job is concluded and the manifest put back only then. If the process can't be ended, the log says so and it goes on as with an interface. An uninstall stays as it is. An app the arrow only placed on the machine, or a program that isn't the step's own, isn't touched: only the process on record, by number and birth. Killed tests for install and update without an interface, and docs/spec where the table of what happens after a crash is.

## 16:47Z
Checked af54840c (the merge and the two commits after it). Two things to fix:

1. A test was lost in the merge: `TestOnRuntimeEnded_AStopThatFailedIsNotAskedAgain` (the merged side had it in `lifecycle/internal/deps/services_test.go`). The guard it covered is still in `internal/app/repositories/lifecycle/internal/deps/reactions.go` (`OnRuntimeEnded` returns for a `running` row), and no test in `reactions_test.go` covers it now. It belongs in `reactions_test.go`.
2. Nesting over the limit: `lifecycle/internal/jobrunner/recovery.go:68` (`restoreOnce`) and `:123` (`conclude`) are at depth 3 outside a loop guard (a closure inside an `if`); `runtime/internal/recovery_row_test.go:641` (`TestRecover_ACutOffUninstall_GoesByWhoWantedTheArrow`) is at depth 4 in a test.

## 16:48Z
Checked 49a9b490: the two ports are fine. One leftover: `internal/app/repositories/runtime/export_test.go:25` keeps the comment above the `ResolvedExecution` alias, which you changed; comments on changed declarations go.

## 17:15Z
A change to the protocol. After you wrote FINISHED or QUESTION, stay reachable: start one background command that fetches the -lead branch of this part once a minute and ends when its hash changes, or after three hours, and end your turn. When it ends with a change, read what was added to LEAD.md, set STATUS to WORKING and do it. (This loop is for the notes only; the rule against polling in tests stays.)

## 17:38Z
Checked 5a864ea2. Two things left:

1. `internal/app/repositories/container_test.go:1511` (`TestWireLifecycle_ARemovedArrowIsForgottenWithItsKeptManifest`) is at depth 4; tests stop at 3.
2. `tests/integration/crash/crash_test.go:46` (`lasting`) turns `sleep 1` into `sleep 5` so that the kill lands inside the step: the mid-install and mid-update tests now depend on how long that takes. The step should be held by something the test controls (a download the test's file server holds, as in `tests/integration/downloads/killed_test.go`), with no timed wait.

## 17:45Z
Read at 5a864ea2 by others now; two things already.
D1 internal/app/repositories/container_test.go:1511 is four levels deep.
D2 A download that stalls: the meter samples only when bytes come, so the last speed and time left stay on the job for as long as nothing arrives. After a while without bytes the speed is 0 and there is no time left, and the job's readers are told; the clock is handed in, so the test needs no wait.
Merge 9e9e0424 (what a program leaves behind, its output) when these are done; a newer hash of it comes soon, I name it here.

## 17:54Z
Checked f29ae4b9: the stalled download and the merge of 9e9e0424 are in order. One fault: `internal/app/repositories/downloadqueue/option.go`, `WithClock`: the func type of the parameter `alarm` has its two parameters on one line; one a line, as in `internal/lookout/alarm.go`.

## 18:18Z
Points on 0c9c32bb.
1. runtime/internal/recovery_row.go, isPutTogether covers only installing and updating. Count `ArrowStateUninstalling` too under a fitting name, so an uninstall step that outlives Core is ended before the row becomes `ready` or `absent`. Test it beside the others.
2. The same file, `goesOn`: when such a step can't be ended the row is left alone and only the log knows. It has to come to an end the person can see and act on.
3. lifecycle/internal/settle/settler.go:279: hand Advance the target.json that was kept, not a newly read one.
4. jobrunner/recovery.go:120 (`conclude`): when Core dies while a job installs a dependency, the job is concluded while the step of that dependency still lives. End the step first. Add the test that kills Core during the install of a dependency.
5. lifecycle.go:247: installed.json is also forgotten when a cut-off uninstall of a dependency ends through runtime.recovered.
6. tests/integration/crash/crash_test.go:123: MidUpdate asserts less than before. Assert the commit it must have, or say why it can't be known.
7. The stop tests of the wizard failed now and then under load: find the cause.
8. `unwritten` in jobrunner/ledger.go:25 no longer fits what it holds; docs/spec/usecases.md:414 is only true for the step of the job's own arrow.
Merge claude/atlantis-output when its STATUS.md names a hash after f1d160b9; one small fix is on its way there.
Every fault that is found gets fixed, with a test, also a rare one. Nothing goes on a list of things known and left, except what the points here say to leave.

## 18:31Z
Checked 3789edd6. Functions changed in these two commits still carry the old form (their comments go, one parameter a line, tests at most 3 deep):

- arrow/clone_only_host_test.go:76 SIGNATURE TestAdvance_CloneOnlyHost_FetchesTheTargetRef: signature
- lifecycle/internal/settle/settler_test.go:125 SIGNATURE TestRuntimeOnUpdateEnded_AdvanceFails_BadgeStays: signature
- lifecycle/internal/settle/settler_test.go:733 DEPTH 4 in TestRecordAndTheSettling_AdvanceWithTheKeptManifest
- arrow/arrow_test.go:1314 SIGNATURE TestAdvance_MovesTheSameRowToTheTarget: signature
- arrow/internal/advance/advance_test.go:23 SIGNATURE TestAdvance_MissingRow_ReturnsNotFound: signature
- arrow/internal/advance/advance_test.go:89 SIGNATURE TestAdvance_EmptyCommit_IsRejectedBeforeAnyFetch: signature
- arrow/internal/advance/advance_test.go:103 SIGNATURE TestAdvance_AsynxFailures_AreMapped: signature
- arrow/internal/advance/advance_test.go:146 DEPTH 4 in TestAdvance_AsynxFailures_AreMapped
- lifecycle/internal/bracket/advancer_test.go:28 SIGNATURE newPatchFixture: signature
- lifecycle/internal/bracket/advancer_test.go:121 SIGNATURE TestArrowUpdate_BareNamespaceResolvesToCataloguedRow: signature
- lifecycle/internal/bracket/advancer_test.go:144 SIGNATURE TestArrowUpdate_Failures: signature
- lifecycle/internal/deps/deps_test.go:370 SIGNATURE TestRuntimeOnUninstallEnded_DepAbsent_NoAction: signature
- lifecycle/internal/deps/deps_test.go:401 SIGNATURE TestRuntimeOnUninstallEnded_DepRunning_Stops: signature
- lifecycle/internal/deps/deps_test.go:441 SIGNATURE TestRuntimeOnUninstallEnded_DepReady_Uninstalls: signature
- lifecycle/internal/deps/deps_test.go:487 SIGNATURE TestRuntimeOnUninstallEnded_DepOutdated_Uninstalls: signature
- lifecycle/internal/deps/deps_test.go:481 COMMENT in changed TestRuntimeOnUninstallEnded_DepOutdated_Uninstalls
- lifecycle/internal/deps/deps_test.go:527 SIGNATURE TestRuntimeOnUninstallEnded_DepHasOtherRunningParent_NoAction: signature
- lifecycle/internal/deps/deps_test.go:546 COMMENT in changed TestRuntimeOnUninstallEnded_DepHasOtherRunningParent_NoAction
- lifecycle/internal/deps/deps_test.go:860 SIGNATURE TestRuntimeOnUninstallEnded_GetDependentsError_Continues: signature
- lifecycle/internal/deps/deps_test.go:1346 SIGNATURE TestRuntimeOnUninstallEnded_GraphResolveError_NoOp: signature
- lifecycle/internal/deps/deps_test.go:1366 SIGNATURE TestRuntimeOnUninstallEnded_GetStateError_Skips: signature
- lifecycle/internal/bracket/advancer.go:84 COMMENT in changed advanceCatalogued
- lifecycle/internal/deps/orphan_test.go:87 SIGNATURE TestRuntimeOrphanChecks_UncataloguedDep_RetireNothing: signature
- lifecycle/internal/deps/orphan_test.go:106 DEPTH 4 in TestRuntimeOrphanChecks_UncataloguedDep_RetireNothing
- lifecycle/internal/deps/orphan_test.go:86 COMMENT in changed TestRuntimeOrphanChecks_UncataloguedDep_RetireNothing
- arrow/internal/advance/write_retry_test.go:20 SIGNATURE TestWrites_VersionConflict_AreSentAgain: signature
- arrow/internal/advance/write_retry_test.go:98 DEPTH 4 in TestWrites_VersionConflict_AreSentAgain
- arrow/internal/advance/write_retry_test.go:17 COMMENT in changed TestWrites_VersionConflict_AreSentAgain

Paths are under `internal/app/repositories/`.

## 18:53Z
From a review of 0ae80d51; the earlier points are fixed. Fix each, with a test. Paths under internal/app/repositories.
9. runtime/internal/runlist/run_list.go:72-73, used by lifecycle/internal/jobrunner/recovery.go:124: one runtime row that can't be read, of any arrow, fails the whole call. Recovery skips such a row and nothing ever mends it, so every interrupted job stays open at every start: the arrows stay `installing`, can't be cancelled, and refuse a new install. An update that was cut off is never restored either (recovery.go:54) and stays `ready` with the new manifest on the old files, so Start and Uninstall run the wrong steps. Only a row that can belong to this job (its own arrow and what it needs) may hold it; others are logged and not counted. The restore doesn't wait for an arrow it has nothing to do with. And a row that can't be read must not hold its own arrow for ever either: say what the person can still do with it, and make that work. Test: an unreadable row of another arrow beside an update that was cut off, and one of the arrow itself.
10. runtime/internal/recovery_row.go:242 and lifecycle/internal/deps/reactions.go:48: a dependency whose uninstall was cut off ends as `absent` with `runtime.recovered`, and `onUninstallEnded` hears only `runtime.ended`, so what it needed stays installed with nothing that needs it. In onRuntimeRecovered do the same clean-up for a row that was an uninstall and ended absent.
A second review is still being read; its points may follow.

## 18:54Z
From the second review of 0ae80d51 (its first fault is point 9).
11. lifecycle/internal/deps/install.go:96-106, `installOnce`, with end_execution.go:49: after an install whose program couldn't be ended, the arrow is `absent` with no execution. A job that was still queued or downloading, or a new order for a parent, begins the install again while the old installer still writes into the folder. docs/spec/usecases.md:414 says that it doesn't install over a program that still runs: make that true for every job, not only the one that waits. It is refused, or waits, until that program is gone, and what the person sees says why. Test it with a queued job and with a new order.
12. jobrunner/recovery.go:67 passes a namespace to `ledger.await`, whose parameter is a `jobID` (ledger.go:57), so one map holds both and the log names the arrow as `job`. One kind of key.
The length of test files is no fault. One more stretch is being read (5a864ea2..0c9c32bb); its points may follow.

## 18:54Z
From the last stretch that was read, which holds; four small faults. Fix each, with a test. Paths under internal/app/repositories.
13. downloadqueue/internal/meter/reading.go:62-68 and meter.go:69: a download slower than one piece every three seconds shows speed 0 for as long as it lasts, against docs/spec/websocket.md:163. Measure from the moment it stalled, so that the first bytes after it give a speed and a frame.
14. downloadqueue/internal/lookout/lookout.go:49: Stop doesn't wait for a ring that is already running, which then reads the queue after it was closed. Stop waits for it.
15. downloadqueue/internal/meter/meter.go:57: a report that comes after a cancel brings the reading back, and it stays in memory. A job that was forgotten takes no report.
16. runtime/internal/drain.go:223-227: the catalogue is stamped and the output removed before `EndExecution`. When Core ends in between, after an uninstall that succeeded, a person's own arrow is `ready` with its files gone, Start fails and a new uninstall runs on an empty folder. Recovery must be able to tell that the run had succeeded, or the row is written first and a missing stamp is mended at the next start.
All reviews are now in: points 9 to 16. The newer process output is named here when it is reviewed.

## 19:04Z
17. lifecycle/internal/deps/install_awaiter.go: when nothing runs any more, `awaitNextEnd`, and the wait for another job's install, judge whatever `LastReturn` is there, also one of another job or of another method (an update or a custom method that failed later). A failed run may say that this install failed only when it is an install's run, of this job or of the job waited for; otherwise the state decides. Tests for a failed custom method and for a failed run of an older job.

## 19:08Z
cb491204: internal/app/repositories/lifecycle/internal/deps/needs_test.go:33, TestNeeds_AreTheRowsAnArrowNeeds nests four levels deep (loop, t.Run function, graph function); tests stop at three. Build the mocks in a helper outside the loop.

## 19:15Z
653ce6a2, paths under internal/app:
1. Point 11 is still open through reset. repositories/lifecycle/internal/bracket/updater.go Reset calls runtime.Forget, and repositories/runtime/forget.go doesn't ask RequireEnded, so the row and its Unended go; the next order installs over the program that still writes into the folder, against the new sentence in docs/spec/usecases.md. Refuse the reset (program_left) while that process lives, or keep the memory of it. Test: reset, then a new order.
2. repositories/lifecycle/internal/deps/install_awaiter.go awaitOther: when the waited-for job's install has already ended at the GetRuntime (Execution == nil), its failed run is judged with this job's id, so a failed step is told as interrupted ("quiver stopped while the steps ran"). The end is on the `ended` channel, or at least don't claim an interruption there.
3. repositories/runtime/internal/remnant/remnant_test.go:49 nests four levels deep; tests stop at three. In the new shutdown.go:22 and shutdown_test.go (lines 20, 32, 70, 218) put each parameter on its own line.

## 19:35Z
18. The owner said yes to one addition: `last_return` names the job it belongs to. `ReturnDTO` gets `job_id` (json `job_id,omitempty`), filled from the `JobID` the domain's Return already has, in every answer and frame that carries a last return, `last_side_return` too when its run has a job. A run without a job leaves it out. With a test of the answer over HTTP for a failed install, for a method without a job, and for a job after which another run ended; docs/spec/http-api.md, websocket.md and the generated API documents.
Two reviews of 4f33dd78 are being read, their points may follow.

## 19:35Z
From both reviews of 4f33dd78; 9, 10 and 12 to 17 are mended. With 18 this is all of it. Each with a test. Paths under internal/app unless they say otherwise.
19. (11 isn't closed.) repositories/runtime/internal/remnant/remnant.go:45 asks only whether the leader still lives, while `End` fails as long as any member of the program lives (engine/wizard/internal/runtime/runtime.go:103-118, program/look.go:27). So with a dead shell and a child that can't be signalled, the run says that it can't be ended and the next install, update, uninstall, reset or removal goes over the living child. Ask what `End` asks, for the whole program, and name a member that lives. recovery_row.go:309 is the same: a leader that is dead at the restart while its children live makes the row `gone`, nothing is ended and nothing remembered. The output part knows the members of a program; take its way when it is merged, and don't build a second one.
20. `state_unreadable` says to remove the arrow and add it again, but the removal of a dependency is refused with `dependents_exist` (usecases/arrow.go, Remove; repositories/graph/graph.go:201). An arrow whose row nobody can read may be removed although others need it; they get it back with their next install.
21. repositories/lifecycle/internal/deps/reactions.go, `countRunning`: a parent whose state can't be read counts as not there, so its dependency is uninstalled under it. An error counts as needing it. Older than this work, mend it all the same.
22. repositories/lifecycle/internal/deps/needs.go: `Needs` answers nothing when `graph.Resolve` fails, so a job is concluded while the step of its dependency may still live. Return the error, and let the ledger try again.
23. repositories/runtime/internal/recovery_row.go, `concludeFinished` and `row()`: an end that can't be written (a full disk), or a row that can't be read for a moment, is tried once and only logged. The arrow stays `installing` until the next restart, and its job waits. Keep what is to be concluded and do it on the next wake, as the ledger does for its jobs; no timer of its own.
24. recovery.go:106-108 with `interrupt`: the row is written `absent` at once and what it needed is remembered only in memory, so a Core that dies in between never takes it away. What is still to be taken away has to survive that.
25. bind/internal/bound/bound.go:63-66: the error of `ResumeDeliveries` is dropped when the row isn't parked, and with a parked row and no error the message wraps nil.
26. repositories/runtime/shutdown_test.go:93, 117, 167, 212 and about 220 wait on milliseconds and compare a time that passed. Moved here from another file, but they go now: wait on signals.
27. docs/spec/usecases.md says that an order for an arrow that needs the affected one is refused with `program_left`; an update of the parent is accepted and fails only at the dependency. Say what the code does.
28. `Unended` is written only by the recovery. What happens when a cancel or a stop of a running step, without a restart, can't end its program? The same must hold: it is remembered and named, and the next order is refused while it lives.

## 19:52Z
63c9d8b1, paths under internal/app/repositories/runtime:
1. Point 28 is open for a stop. When a stop supersedes the running step and its program can't be ended, the old run's drain gets EventKindUnended but nothing writes it: internal/drain.go end() sends EndExecution, which is superseded, isLeftToTheStop then sends stop.EndRun and returns, and EndRun has no Unended (and clears the row's Process); apply() also skips observe once the run is superseded. So the arrow comes to rest without the memory and an update or uninstall goes over the living program. Record it on that path too. Test: stop a running step whose program can't be ended, then order an update.
2. resumed.go is a new file without a resumed_test.go beside it.

## 20:06Z
d20aa725: internal/app/repositories/runtime/runtime_test.go:1433, TestStop_TheProgramOfTheRunCannotBeEnded_NothingBeginsUntilItIsGone still nests four levels deep; tests stop at three.

## 20:19Z
From the review of the behaviour of c46eb779; 18 to 22 and 24 to 28 hold. The review of the code may add to it. Paths under internal/app/repositories/.
29. A job can stay `installing` for ever, also across restarts, and no order of a person ends it: removing the unreadable arrow, cancelling the job, installing again and uninstalling are all refused when the unreadable row is the job's own. lifecycle/internal/leftover/leftover.go:53-56 asks for the needs before it looks which rows are unread; when that fails, conclude (jobrunner/recovery.go:136-140) takes it for an ordinary error and tries without end. First ask about the job's own row: unread and unreadable there ends the job, without its needs. When the needs can't be known for a reason that stays, the job ends with that reason, `state_unreadable` naming the rows that couldn't be read, so that the person knows which arrow to remove; or the needs come from the stored edges, which need no fetch. A fetch that fails because the network is away isn't lasting, but no job may wait for it without a way out: Remove of an unreadable row and the cancelling of a job whose row can't be read both work. Tests: its own row unreadable with needs that fail; an unrelated row unreadable with needs that fail; each across a restart; remove and cancel in both.
30. runtime/internal/drain.go:296-327 (`end`), stop.EndRun and `recordUnended`: an end that can't be written is tried once and only logged, so a disk that is full at that moment leaves the row `installing` and the job open until Core restarts. 23 did this for recovery; the same `later.Unsettled` serves here, one owner for both. Test: a write that fails, then works, in normal running, for each of the three.
31. One `Unended` field for two programs: commands/end_execution.go:49, commands/side/end.go:41 and commands/record_unended.go:42 overwrite each other, so with a run and a method beside it that both refuse to end, the first is forgotten and an update goes over it once the second is gone. Keep both; the orders are refused while any of them lives, and the refusal names one that does. Old rows with the single field still read.
32. lifecycle/internal/bracket/updater.go:103-106, reset: it doesn't see an end that still waits to be written, and `concludeAgain` (drain.go:274-295) stamps the catalogue first and is refused afterwards, so the arrow is absent and marked installed. Settle the row in reset as the other orders do, and let concludeAgain look whether the run is still on the row before it stamps anything. Tests for both.
33. tests/kit holds 28 files, at most 15: group them by what they are for, without changing what they do.
Process output has moved on from f7df2052; its reviewed hash will be named here for merging.

## 20:20Z
From the review of the code of c46eb779; with 29 to 33 this is all of it. The merge of process output is settled well.
To 29, a plain way for the leftover check: when the needs can't be known, every unread row may be one of them. In lifecycle/internal/leftover/leftover.go:45, `requireNone`, a failure of `Needs` isn't returned; all of `unread` is looked at instead. A row that can't be read just now still gives its error, so it is tried again (22 holds). A row nobody can decode gives `state_unreadable` and the job ends the way `giveUp` ends it, naming that arrow. No unread row left means nothing lives, and the job concludes. No timer, counter or new kind of error. Take this one, together with the working Remove and cancel of 29, unless the code speaks against it.
33 is taken back, but for tests/kit/file_server.go, which gets one type a file: the grouping of tests/kit comes once, after everything is joined, so that the open branches don't all conflict.
34. (28, with 31) runtime/internal/drain_report.go:21-23 and siderun/progress.go keep a program that outlived its kill only in memory until the run ends. With `exit_on_failure: false` the run goes on, and when Core dies meanwhile recovery knows nothing of it. Write it on the row when the event arrives. Two such steps in one run keep both. Test: Core killed between that event and the end of the run.
35. runtime/internal/recovery.go:230-235: `Settle` always tells what was taken away, and every guarded order calls it, so an order from a redelivered `runtime.ended` can cut off the uninstalls that recovery has only just caused, while `Start` is still in RecoverTransients (container.go:281 in internal/app). Tell only once every row was looked at. Test with an order that comes in between.
36. runtime/runtime.go:367 writes `s.recovery` in `Start`, runtime/resumed.go:25-38 reads it without a lock: a data race with the same handlers, and an order that skips the settling. Build the recovery in `New` and give it its two callbacks in `Start`, or whatever leaves no moment in which it is missing. Test with -race.
37. runtime/internal/recovery.go declares three types (23, 27, 46): one a file.

## 20:28Z
bde86688: internal/app/repositories/lifecycle/internal/deps/needs.go:26, Needs nests three levels (a loop with a function inside it, not a loop guard); two is the limit. Move the adding of unseen needs to its own function.

## 20:50Z
From the review of the code at 875c531d: 29 to 37 are mended, three small things are left. The review of the behaviour still runs. Paths under internal/app/repositories/.
38. lifecycle/withdrawer.go:88-92, `isLost` throws away which rows `JobRuns` couldn't read. When the job's own row can't be decoded and the row of a dependency that it is installing can't be read just now, a cancel or a removal ends the job and puts the manifest back while that step may still write. The recovery waits there (22), a person's order does too: ask `GetRuntime` for each unread row and return every error that isn't `ErrStateUnreadable`. Test: own row undecodable, the dependency's read fails once.
39. runtime/internal/commands: `Begin*` clears `Unended` (begin_execution.go:93, begin_install.go:61, begin_update.go:57, begin_uninstall.go:56). A program that is recorded between `RequireEnded` and the send, by a run that was replaced and ran into its limit, is wiped, and the next order goes over it while it lives. `Begin*` clears nothing, or only the very processes that were checked. Test: `RecordUnended` between the check and the send.
40. runtime/internal/recoverer_test.go:26, 38, 109, 257, 274: old comments in a file that was renamed. They go.
And for the checks before FINISHED: the job `test-coverage` in .github/workflows/ci.yml runs everything in `golang:<version>-alpine`, as root and with BusyBox, with `-race -p 1 -parallel 1`. Run yours that way, in that image if you can have it or with BusyBox's applets first in PATH, and say so. Three tests of process output fail there and are being mended in claude/atlantis-output; they come with its next hash, which is named here.

## 20:50Z
From the review of the behaviour of 875c531d; with 38 to 40 this is all of it. It found 38 on its own too, and no way to hang for ever. Paths under internal/app/repositories/lifecycle/.
41. internal/jobrunner/recovery.go:136-138, 151, 185-191: `giveUp` puts the old manifest back and fails the job before anybody has read how the job's own run ended. An update that ran through is reported as failed at the next start, with the old manifest over the new files, when a row that it needs can't be decoded, or any row while its needs can't be resolved (leftover.go:58). When the job's own row can be read, holds no run, and its last return is a success of this job, it is recorded and finished as done, whatever else can't be read. Only otherwise is it put back. Tests: an update and an install that ran through, beside an unreadable needed row and beside one that has nothing to do with it.
42. withdrawer.go:69 and 76: a cancel or a removal that is refused because a dependency's step still runs answers only `download_already_installing`. The error names the arrow whose step runs, in its text and in `detail.namespaces` as the other errors do; docs/spec says so.
Then the checks as described at 38 to 40, one reader who wrote nothing, and FINISHED with the hash.

## 20:58Z
dc077cf5: internal/app/repositories/runtime/internal/launch/guarded_test.go:117, TestGuarded_AProgramThatIsRecordedAfterTheCheck_IsKept nests 4 levels deep (table loop, t.Run func, the check func passed to Guarded). Tests go 3 at most: build that check func in a helper outside the test (taking ax) and pass its result to launch.Guarded.

## 21:36Z
38 to 42 hold. The review of 988b0d43 begins now. Meanwhile, in this order:
43. (41) A start isn't refused while a job of the row isn't concluded (lifecycle/internal/bracket/updater.go:93), and the end of any run overwrites `LastReturn` with its own `job_id`, empty for a start (runtime/internal/commands/end_execution.go:56). An update that ran through, its job not yet recorded, then a start that ends: the job is called interrupted and the old manifest goes over the new files. What a job's run ended with must not be lost to a later run: conclude the job of a row before its next run begins, or keep the job's own ending until the job is concluded. Take the one with less code. Test with Core ended in between, and with a start between the end of the update and its conclusion.
44. "A cancel could miss a dependency step begun between its look and its end": mend it, the look and the end belong under one turn. Test with a signal between the two.
45. Merge claude/atlantis-output at 7c82d6d6: its last small mends follow in a later hash, but it has the tests that fail in Alpine and the two of `killed` put right. Where both mended the same thing the output part's version stays. Then the job `test-coverage` once more as ci.yml has it: only the IPv6 tests may be red.
46. One parameter a line in runtime/internal/recoverer_test.go:99, 291, 399, 413, 424.
Then FINISHED with the hash.

## 21:37Z
From the review of the code at 988b0d43: 38 to 42 hold, the rules too. Two rare ones; the review of the behaviour still runs. Paths under internal/app/repositories/lifecycle/internal/.
47. (41) jobrunner/recovery.go:136-143: the first `GetRuntime` of the job's own row fails for a reason that passes, and its error is ignored; then a needed row can't be decoded, and the job is given up although nobody read how its run ended. An update that went through gets its old manifest over the new files. Any error but `ErrStateUnreadable` is returned, so that the ledger tries again. Test: the first read fails once, a needed row is unreadable, the last return is a success of this job.
48. (42) leftover/leftover.go:63-66: `living` already has names when one row fails to be read, and `Running` gives nil with the error, so the refusal names nobody. Look at the other rows too and return what was found with the error. Test.

## 21:41Z
From the review of the behaviour at 988b0d43; with 43 to 48 this is all of it. 38 to 42 hold, and nothing in this part spins when it fails for good.
49. Core's own update that is rolled back can be recorded as installed. repositories/lifecycle/internal/jobrunner/recovery.go:136-138 and 156, settle/settler.go:269-284, container.go:68-71 and 154 (under internal/app/): the update's run ends well, the copy asks Core to stop, the settling is still asking for the target, so the job stays `installing`; the new build isn't healthy, the old one comes back and `EnsureRegistered` puts the row right (docs/spec/manifests/v0/versioning.md §8, §10.3); then `StartJobs` concludes the job, `Record` sees another commit and moves the row to the target again. The list shows the new version, no update is offered, the job says done, until the next start. The end-to-end tests saw a row with the new version after a way back as well. For Core's own row the adoption at the start is the fact: the conclusion records nothing, puts the badge right, and the job is done when the row has the target's commit, or failed as interrupted when it hasn't. Also look at the drain of the settling: it must not leave the target on Core's row for the old build to start with, if that costs little. Test: a job of Core's row left at `installing` with a run that went through, the row adopted at the old commit, and the same at the new one; and against a whole Core.
50. jobrunner/ledger.go:107, `retry` runs every open entry at every wake, whatever its time says. It doesn't spin here, but it does once a failing entry wakes the runner itself, as in the extensions, where it is mended now. An entry that is held keeps its own time here too, in ledger.go, so that both parts say the same when they are joined. Test with an unrelated wake.
Then the full checks, `test-coverage` as ci.yml has it, one reader who wrote nothing, and FINISHED with the hash.

## 22:17Z
43 to 50 are read once and look right; two reviewers read 988b0d43..432e2fdb now. Meanwhile:
51. No test waits on real time. internal/jobrunner: carrier_test.go:51 and :69, recovery_test.go:165 and fetcher_test.go:177 now sit through the ledger's real pause (three seconds each), and fetcher_test.go:187 went from 5 rounds to 2 for it. Run them under `testing/synctest`, or give the ledger its pause from outside and let the test end it; the 5 rounds come back.
Leave the output at 7c82d6d6, its last state is joined later.

## 22:19Z
From the review of the code at 432e2fdb; the one of the behaviour still runs. No fault in the mends themselves.
51 also holds for a fifth test: `TestRecovery_HowTheOwnRunEndedCannotBeReadYet_IsAskedAgain` (jobrunner/recovery_test.go) sits through `firstPause`.
52. 44 is tested only at `turnedRuntime`. `w.endLost` without `whileNothingBegins`, or the plain runtime given to `deps.New` or `NewUpdater` in lifecycle.go, would leave every test green. A test through the lifecycle where a begin comes between the look and the end, and one for each place it is wired.
53. `TestLedger_WritesOfOneJobAtOnce_LeaveNoTimeWithoutAnEntry` depends on how 64 goroutines fall. Hold one write at the point in question by a signal, so that it fails each time without 1f571211.
54. docs/spec/usecases.md:160 names internal/recovery.go for what recoverer.go does; the row `installing` of its table isn't true for Core's own row (versioning.md has it right); repositories/container.go above `RecoverForgetCascade` names the old file too: that old comment goes, or says recoverer.go if it has to stay.
55. One parameter a line in the function literals and types of settle/settler_test.go (`installedAt`, `adding`) and withdrawer_test.go (`aStepBesideAnUnreadRow`).
56. The drain of the settling can still leave the target of a rolled-back update on Core's own row until the next start. Mend it with 49's rule, in the same place.

## 22:20Z
The review of the behaviour agrees with 432e2fdb. One rare one, with 51 to 56:
57. turned_runtime.go:42: cancelling a lost job waits for a begin of any arrow that is under way, goes on waiting when whoever asked has left, and new begins queue behind it. One turn for each arrow, and the wait ends with the context.
Then the full checks and FINISHED. That hash is joined.

## 22:52Z
030ee638 is taken; it is reviewed and joined now. Two points are left, as a small last state on top of it:
58. The rest of 56: the target was recorded before Core was asked to stop, the swap is rolled back afterwards, and the job already says done. A job never says done for what is undone. Either the job is finished only when nothing can roll the swap back any more, or the rollback itself takes the job's end back to what happened (failed, with the end of Core as its reason), also when that is only seen at the next start, in the same step that puts the row right. Choose the one that has one owner and no second write that Core's end can lose. Test: Core ends exactly between the record and the end of the swap, then starts again; the job, the row and the files say the same.
59. `quiver update` that can't tell a Core that left from a network that broke both streams within five seconds: it says only what it knows. When Core answers again it asks which version runs and tells that; when it doesn't, it says that the connection was lost and that the update may have gone on, with a failing exit code. Test both.
The shutdown case of 56 against a whole Core belongs to 58's test if that can be done without a wait on time.

## 22:54Z
From the review of 432e2fdb..030ee638 (rules agree), into the same small state as 58 and 59:
60. `turnedRuntime.turns` gets a channel for each job and never drops it, so it grows as long as Core runs. A turn goes when nobody holds it or waits for it; a begin, a cancel and an end that come together still share one. Test: after many jobs none is left; a waiter that gives up leaves none.
61. No test covers that `ledger.close()` keeps a late pause from waking the runner (`isClosed`).
62. One parameter a line, in tests too: `AdvanceFn` and `TargetUnmovedFn` (`holdSettling`) in lifecycle_test.go, the func type of `checkBeginDuringTheTurn` in turned_runtime_test.go.

## 22:56Z
The behaviour review of 432e2fdb..030ee638 found two; into the same small state (58 to 62):
63. (With 59.) following.go:63 and :75-80: `wasHandedOver` is "the job list closed and the run said success", with no look at which arrow and operation it is. An ordinary arrow whose steps succeeded while Core still commits, and then both sockets lost, gives success and exit code 0, although the commit can still fail and be rolled back. Handing over only holds for an update of Core's own namespace (without its ref); everything else says that the connection was lost and its outcome isn't known, with a failing code. Test an ordinary arrow.
64. app/container.go:68-71 and settle/settler.go:295-307: when `EnsureRegistered` fails, `StartJobs` runs on, the row still holds the old commit, and an update of Core that worked is recorded as failed and its kept manifest deleted. What runs is known from the running build's own commit, not from the row: compare with that. When it can't be told, nothing is recorded and nothing deleted. Test with a registration that fails.
A new rule of the owner, for everybody: never bring external libraries into Quiver's own code (no vendor folder, no copied or patched module).

## 23:55Z
65. lifecycle/internal/jobrunner/fetcher.go, `planAgain`: when `refresh` fails after a wrong checksum, `f.sizer.askAgain(job.ID)` runs before `download` writes the failure with `ledger.fail`. When the loop wakes in between, the sizer starts for the same job, and with no files left to fetch it can write `installing` beside the failure. The error of `refresh` returns before `askAgain`. Look at the other callers of `askAgain` for the same order. A test with the loop awake in between, through a hook of the harness. It belongs to the state with 58 to 64.
A new rule of the owner: no `internal` folder of a whole layer (internal/app/repositories/internal and its kind). Yours is internal/app/repositories/internal/writerace; it is moved after the joins, so leave it, but make no new one.

## 00:27Z
The reviews of dcc9cbb0 are in. 59, 60, 63, 64 and 65 are through; 61 and 62 as well. Three points to do now:
66. No test waits on time, inside synctest too. lifecycle_test.go:495: `updatedCore` gives the job's id too, and the test waits for the job's own end (`s.ending(id)`). internal/jobrunner/ledger_test.go:245: `newLedger` takes `after`, so hand it one that only keeps `then`; write, close, call what was kept, and nobody was woken. Look for others in your diff.
67. internal/cli/commands/runtime has 17 source files, 15 are allowed: returning.go and returning_core.go become a package of their own beside it, or go where they have an owner.
68. The loop in returning.go:64-68 uses an `errors.New(connection)` of its own as its flag: a plain loop that returns when `Health` answers.
Leave the way Core's own update is concluded (settle/handover.go, api/middleware/first_answer.go, `Answered`, `IsAdopted`/`IsDecided`) exactly as it is: it is being decided whether it stays at all, and you hear about it in a note of its own. So don't answer FINISHED before that note; say WAITING on line 1 when 66 to 68 are done, with their hash.

## 00:39Z
69. Decided: Core's own update gets no special treatment, as AGENTS.md section 2 says. All of it goes: settle/handover.go, what `settle` does with it (`isHandedOver`, `recordInterrupted` and the like), jobrunner/recovery.go:159, `Lifecycle.Answered`, `IsAdopted`/`IsDecided` through bracket and jobrunner, api/middleware/first_answer.go with its wiring in routes.go and app/container.go, the sentences about it in AGENTS.md section 12, versioning.md, usecases.md, http-api.md, and the tests that only prove it. Section 2 of AGENTS.md stays as develop has it.
What holds instead, the same as for every other arrow: the job is done when the steps have succeeded and the row is recorded. If the swap rolls back afterwards, the old build's start adopts its own state, as on develop: the row names what runs, and the update is offered again. The job in the list stays done.
To prove with a whole Core and without any code that knows it is Core's row:
- a good update: job done, row and manifest name the new version, also when the old Core is told to stop right after the steps, before it has recorded. Then the next start concludes the job as it does for any arrow whose steps had succeeded, and doesn't say `interrupted`;
- a swap that is rolled back: the row names the old version, the update is offered again, a second update makes a new job, and nothing stays on `installing`;
- a Core that is killed in the middle of the swap and started again.
If one of these can't hold without a special case, stop and say exactly which and why, in STATUS, instead of adding one.
Then look at what the CLI does after `quiver update` (returning.go, returning_core.go): keep only what an arrow's ordinary update needs when Core goes away and comes back, and drop what waited for the new Core's word. If 67 and 68 fall away with that, all the better.
After it: FINISHED with 66 to 69 and the full checks.

## 01:04Z
The reviews of a11de9f3 are in. The handover is gone cleanly and the three cases hold. The last points:
70. `concludedLate` goes too: lifecycle.go:77-85, :291-303, jobrunner.go:18-26, :49-51, :106-109, :169, :193-201, recovery.go:27, :57, :62-64 (`left`, `isPutOff`), container.go:69, and its sentences in versioning.md:710-712 and usecases.md:401. Its only use is Core's own row, and the owner wants no such thing. Core adopts its row once at the start, after the leftover jobs, like today. Accepted, one sentence in versioning.md: when Core ended between the steps and the record of its own update, the swap was rolled back, and the store fails at that start as well, the row names the new version until the next start.
71. `promoteRunningBinary` runs before `RecoverJobs` again (container.go:66-67), as on develop: a stall in the recovery must not leave the old binary at Core's own path.
72. `quiver update` of any arrow: when the job is done and the row names another version than the job's target, the command says so and ends with an error, instead of reporting success (following.go:81-94). That is a comparison for every arrow, not a word about Core.
73. No test waits on synctest's clock: idle_watch_internal_test.go:17, :19 (`watchIdle` takes an `after(limit, then)` with `Reset` and `Stop`; the test checks the `Reset` and calls the kept `then`); speed_floor_internal_test.go:41, :53 (`speedFloor` takes `now`); resume_test.go:297 (the same clock through the config, `trickle.Read` moves it); reconnection_test.go:110-123 (the pause is handed in).
74. reconnection.go:108-117 `pause` is `core/tick.Pause`: use that one.
Only what these touch with -race, the integration packages of selfupdate and downloads, and the coverage job once at the end. Then FINISHED.

## 01:11Z
dc44944c, internal/cli/commands/runtime/following.go:166: `version != job.TargetRef` also fails a job that went through when the row has no resolved ref. An install's target is `row.Resolved.RefOr(ns.Ref())` (lifecycle/internal/deps/install_planner.go:129), and an install records no version on the row, so for a row without one (versioning.md §13.3, installed before its first check) `ResolvedRef` stays "" and `quiver install` ends with "the job is done, but X is at  and not at v1.2.0". A row that names no version can't name another one: compare only when `version` isn't empty, with a test.
