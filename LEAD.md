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
