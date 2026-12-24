## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:45Z
Nesting deeper than the limit in code added up to dfe9ca6b (limit: 2 levels, 3 in tests; a third only for a guard with a single return/continue/break):
- internal/app/repositories/arrow/internal/store/internal/storage/loading.go:62 (readableVersions: for, if, two statements)
- internal/app/repositories/internal/keepfolder/keepfolder.go:57 (unreadable: closure in closure)
- internal/engine/vault/order_removal.go:125 (dropOrders: closure in closure)
Tests: lifecycle/internal/deps/leaving_test.go:92 and :126, arrow/internal/cataloguing/folders_test.go:45, arrow/internal/reactions_test.go:411, internal/keepfolder/keepfolder_test.go:128.
A named function for the inner part is enough in each.

For the switch: it removes the old row after Rehome. Removing a row orders its folder's removal, and the moved folder still carries the old row's usual name. Make sure a test shows the new row's folder and its files survive that Remove, also when it is repeated after Core stopped between the moves.

## 17:12Z
At 6d6747ce: internal/app/repositories/graph/services.go (split out in the merge 96adf836) has no services_test.go beside it. Its tests are in graph/graph_test.go (TestServices_*, TestServiceDependents_*); move them to graph/services_test.go.

## 17:16Z
A change to the protocol. After you wrote FINISHED or QUESTION, stay reachable: start one background command that fetches the -lead branch of this part once a minute and ends when its hash changes, or after three hours, and end your turn. When it ends with a change, read what was added to LEAD.md, set STATUS to WORKING and do it. (This loop is for the notes only; the rule against polling in tests stays.)

## 17:45Z
At 0092cb86:
1. Files can be lost when switching an arrow that is not installed. retarget.go Rename -> moving.go row/rename calls arrow.Retarget then arrow.Remove(from), with no vault.Rehome. Uninstall keeps the arrow's folder (only forgetting the row deletes it), so whatever is still in x@stable's folder is deleted by Remove(from). Rehome before the row is renamed (it must stay safe to repeat), and test a switch of an uninstalled arrow that has a file in its folder.
2. moving.go row() reads the target manifest (targets.of) only at move 5, after the folder, ports, output and state have left the old name. If it fails there, neither name is usable while the job retries. Reading it before the first move avoids that.
3. arrow/internal/door/door.go declares more than one type (EnterFn beside Door/door).

## 17:51Z
At 6b86510b, files split out without a _test.go beside them:
- internal/app/repositories/lifecycle/internal/deps/internal/installation/installation.go
- internal/engine/vault/internal/index/arrow_row.go, os_row.go, tag_row.go

## 18:12Z
At cd15a986: internal/engine/transcript/internal/archive/leaving.go, Rename does not survive being repeated. After some methods moved and one failed (or Core ended), the next call still finds slots under `from`, so a.remove(next) deletes everything under `to`, including the outputs already moved there. A move of a switch must do nothing for what is already done: clear under `to` only the slot of a method that is about to move there, and test a repeat after a half-done rename.

## 18:18Z
1. Quiver's own row: there is a way already, so no refusal and no second way. `arrows.self_update_channel` says which channel it follows, selfarrow.EnsureRegistered moves the row, and the self-update replaces the program (docs/spec/manifests/v0/versioning.md, 10.2 and 10.3). Asking to switch that row to a channel goes that way: it writes the setting and lets the existing path do the rest, without the moves of an ordinary switch. Test that the row, the setting and the next start agree. If a part of this can't be had with what exists, ask with file and line.
2. A move that can never succeed isn't retried without end. Tell what can pass later (a folder in use) from what can't (ErrWorkDirTaken): the second ends the job as failed with its error, the names are given back, and the arrow stays usable under the name that holds its files.
3. The Rename of 18:12Z stays a point.
4. The limits in your report are faults to fix too: a switch whose step hangs can be ended by the person; when Core ends between writing the new row and removing the old one, the switch goes on at the next start; a wrong checksum in the middle of the steps gets the one retry an update gets; a dependency left because its name was held goes later; TestFollow_AnotherOneCarriesTheProgramOn that failed once: find the cause.
5. The finding of the linter in internal/api/v0/starting/starting.go:113 is handled where it came from.
Every fault that is found gets fixed, with a test, also a rare one. Nothing goes on a list of things known and left, except what the points here say to leave.

## 18:46Z
At b756daad: internal/app/repositories/internal/manifestrefresh/switches.go declares three types (refreshSwitch, Switches, switches). One type a file, each with its test beside it where the rule asks.

## 19:41Z
At a9381073:
1. internal/app/repositories/lifecycle/internal/retarget/moving_test.go has no moving.go any more (the code went to internal/moving). Move its tests beside their sources.
2. A move that fails for good after the steps ran: retarget.go Record -> undo -> takeBack removes what was installed only for the switch. The steps already ran, so the folder holds the new version's files, which the arrow keeps under its old name without those dependencies. Keep them in that case (they are still taken back when the steps failed or never ran), and test it.
3. engine/transcript recording/move.go, the rename fallback (no hard links): if Core ends after the current file moved and before the older one, sweep of the old folder finds no current file and keepOnly deletes the older half. It must survive that too.
4. app/repositories/config/config.go: Config is a changed interface; its old comments go and Validate takes one parameter a line.

## 19:46Z
From a review of the behaviour of a9381073; the rules' review may add to it. S1 to S7, each with a test. Paths under internal/app/repositories.
S1. MAJOR: an app that is opened during a switch leaves the switch half moved. The person opens it from the Dock while the steps run. moving.go:82 calls `LookForApps`, or the watcher comes first, and runtime/internal/appwatch/pass.go:131 adopts it, so the old row is `running`. `moveAll` moves folder, ports and output, then `Inherit` is refused (inherit_state.go:41); the names stay held, so stop, uninstall and cancel are refused for an app that runs. When the person quits it, the adopted run overwrites the last return, conclusion.go:40-50 no longer finds that the steps ended well and goes to `Restore`: the added dependencies go, the names are free, the job fails, and none of the moves is taken back. Folder, ports and output then belong to a row that doesn't exist, and the next start of the app gets a new empty folder.
  a. That the steps ended well is kept with the job, durably, and not only in the last return. From then on the job goes forward and never to `Restore`.
  b. Before the first move the old row is at rest, checked under the held names, and from there to the last move nothing adopts it. While the person has the app open, nothing is moved, nothing is refused that the person needs (stop works), and the switch goes on by itself when the app has ended, on that signal and not on a timer. What the person sees meanwhile is the job as it waits.
  c. Every way that gives up takes the moves back that were done.
  Tests: opened before the moves and then quit; the same with Core restarted in between; steps that leave a program running; Core ended between the steps and the moves with the app open.
S2. lifecycle/enqueuer.go:83-84: when the job exists already, it is returned without `answerWith`, so of two switches to different targets, or a switch against an update, the loser gets 202 for something it didn't ask for. It is refused like any other.
S3. The rename of a row that isn't installed doesn't look at the queue once it holds the names, so an install that comes in between waits for a row that is gone. Look again under the names.
S4. lifecycle/own_switcher.go:50: `Follow` has changed the setting and the row when `Update` fails (a missing value, a taken port, no network), and the request answers with an error. Both or neither: what can be refused is asked first, and a refusal after it takes the channel back.
S5. own_switcher.go:53-61: a switch to the channel the row already follows answers with an unrelated update that waits. It answers what a switch to the same version answers for any other arrow.
S6. arrow/internal/commands/retarget.go:47 drops the measured size. It is carried over with the rest.
S7. api/v0/endpoints/arrows/handlers/switch.go:54 (under internal/) answers the selector that was asked for; a short commit names a row that doesn't exist. Answer the row that was made.
The checks for extensions and the move of their links come at the joining, in `admit` and in the list of moves; leave the places clear for it.

## 19:47Z
From the review of the code of a9381073; with the points of 19:41Z and S1 to S7 this is all of it. lifecycle/ = internal/app/repositories/lifecycle/.
S8. Data can be lost: lifecycle/internal/retarget/internal/moving/renames.go:96-119, from moving.go:209. When the removal of the old row of a renamed arrow A fails, or Core ends before it, both rows stay listed and B says it was switched from A. The person can add or install A again; it is listed, so `ReleaseName` isn't called. At the next start `FinishRenames` finds a written half, `Rehome` does nothing when A's new folder has no files, and `removeOld(A)` removes the row of an installed arrow without its uninstall. A listed A that is added or installed again belongs to the person: the mark goes then, and before a removal the runtime of A is looked at. Tests: A added again, and A installed without files in its folder, each with a restart.
S9. internal/cli/commands/runtime/followed_job.go:42-56: when the job fails or is cancelled during "download the files" or "wait for the downloads before it", that step is never closed and goes on spinning. The end of the job closes the step that is open, as failed or as cancelled.
S10. To S7: a commit in capitals is stored in small letters (arrow/internal/store/selector.go:202), so test that name as well as the short one.
S11. runtime/internal/commands holds 20 source files, and inherit_state.go was added to it; at most 15. Group them by what they are for.
S12. Interfaces have one to three methods: `Retarget` has 14 and `Installation` 10. Split what this part made by who uses it; interfaces that develop has already stay.

## 19:56Z
S13. From the arrow page of Desktop: when a dependency that a switch has to install fails, the job is said to end with `step_failed`, "a step of the arrow failed", and with the undo the dependency's row and its run are gone, so nobody can tell what went wrong. http-api.md and usecases.md promise `dependency_failed`, which names the dependency in `detail.namespaces`, as install_one.go:23 makes it. Look whether that reaches the job's failure in a switch, also when the dependency's own step failed (`ErrStepFailed` inside `ErrDependencyFailed`), when it is a dependency of a dependency, and after a restart; mend it where it doesn't. The same test for an install and an update.

## 20:45Z
From the review of the behaviour of 7b42dd12; the main path of S1 and S2 to S9 are mended. The review of the code still runs. Paths under internal/app/repositories/lifecycle/.
S14. MAJOR: while a switch whose steps are done waits for the app to close (internal/retarget/internal/rest/rest.go:33-39 lends the old name), another arrow that depends on the old version can be installed. When the app closes, `Record` (internal/retarget/ending.go:116-121) goes straight to the moves and `removeOld` takes the old version away, so that arrow is left with a dependency that isn't in the library, and the job says `done`. Failing the switch then would be worse, since the files are the new version's already. So as long as such a switch waits, everything that would make a move impossible or wrong is refused, with the answer that a held name gives: a new need of the old version, also as a dependency of a dependency or by an update of an arrow that is installed; an extension installed into it; the new version added to the library; another switch or a rename to either name. Starting, stopping and using the app stay free. One place decides it, the one that holds names, and it holds after a restart too. A test for each, then the app closes and the switch ends well.
S15. That wait says nothing. Log it once with the arrow's name when it begins and when it goes on. A cancel stays refused, because the steps have run; the text at internal/api/v0/endpoints/download/handlers/handlers.go:89 and docs/spec say so, and that the switch goes on when the app is closed.
S16. `Stepped` isn't always written before the wait: `goesOn` (internal/jobrunner/carrier.go:270-285) calls `Conclude` after an error of `RunAwaited` though the steps ended well, and in internal/jobrunner/recovery.go:98-102 a failed `recordSteps` loses its retry at ledger.go:43 through the next write for the same job. Then the last return of the opened app sends the job to `Restore`. `Conclude` (internal/jobrunner/internal/conclusion/conclusion.go:45-52) writes it itself whenever the steps ended well, before `record`, and a write that is still owed isn't dropped. Tests for both ways.
S17. A reset during the steps, or while a dependency is being installed, leaves what the switch had added installed: retarget.go:282 skips `takeBack` when the context is cancelled, and `takeBack` reads what the reset has forgotten. Work it out from the two manifests again and take it back.
S18. A repeated switch whose version is written another way than in the waiting job (a short commit) asks the network in `settled` of switcher.go and answers 502 without one. It answers the same job.
S19. Old comments moved along into new files: internal/app/repositories/runtime/internal/commands/badge/set_test.go and clear_test.go. They go.
S20. (S12) What this part added to older interfaces stands in interfaces of its own with one to three methods, by who uses it: `Lifecycle` grew from 14 to 25, `deps.Deps` from 9 to 13, `settle.Settler` from 4 to 8. What develop has already stays as it is.

## 20:49Z
From the review of the code at 7b42dd12; with S14 to S20 this is all of it. Paths under internal/app/repositories/ unless another is given.
S21. MAJOR, rare: a reset while a switch waits for the app moves the arrow under the program that runs. `rest.go:16-23` lends the old name, `Reset` (lifecycle/lifecycle.go:325-339, lifecycle/internal/bracket/updater.go:100-113) is let through, `Forget` (runtime/forget.go:11-32) drops the row without ending the program and wakes `AwaitRest`, and `IsAtRest` says yes because there is no row (runtime/at_rest.go:17-20). The folder is renamed under the app, `Inherit` has nothing to inherit, the new row reads as not installed, and what the switch added stays. The reset is refused in the one place of S14, and says that a switch waits for the app; stopping the app ends the wait. A row that is gone is no proof of rest either. Test both.
S22. (S20) The split covers all that this part added to long interfaces, also: `Advancer` (FetchVersion, RefetchVersion), `DownloadQueue` (RecordFailure, RecordSteps), `JobRunner` (Cancel, GoOn), both `Queue` (RecordSteps, RecordFailure), `Holding` (Prepare), `Hooks` (OnRuntimeInherited), `arrow.Arrow` (FetchVersion, GuardNames, RefetchVersion, ReleaseName), `runtime.Runtime` (EndRuns, Inherit, OnRuntimeInherited), `ArrowUsecase` (Switch), `Vault` (MovedFolders). Whoever needs one of these asks for a small interface of its own. The constructors keep returning one value that has them all; what develop had in a long interface stays there.
S23. (S8) `Adopt` of an arrow that is listed already (arrow/internal/advance/advance.go, about 205-219) doesn't release its name, the other ways do. After a rename that was left half done, the next start takes the adopted arrow for the old row and removes it. It belongs to the person: release it, with a test.
S24. internal/engine/transcript/internal/recording/move.go, `copyAndRename`: `each` returns only what was finished, so the file that failed in the middle, on a full disk above all, stays in the new folder. Take away everything that was begun there. claude/atlantis-output changes this file too; keep your change small, they are joined later.
Then the full checks, also `go test -race -p 1 -parallel 1` as the job `test-coverage` in .github/workflows/ci.yml has it, as root and with BusyBox's applets first in PATH (it runs in Alpine), one reader who wrote nothing, and FINISHED with the hash.

## 21:43Z
S25. New, decided by the owner: clients have to be able to say that a switch waits for an open app, now it only says `installing`. One more field on the job, `waiting_for`, in the REST body and the WebSocket's: the namespace of the arrow whose app has to be closed before the job goes on. It is there only while the job waits for that, left out otherwise; the stage stays `installing`. Set wherever a job of this part waits for an app to end, gone as soon as it goes on, is refused or ends; every change is sent to the subscribers as any change of a job is; right after a restart of Core that finds the job waiting. dto/download/job.go, the domain's job, docs/spec (http-api, websocket), the examples of the contract, openapi and asyncapi. Tests: a switch with the app open, then closed, seen over the WebSocket against a whole Core; the same over a restart.

## 21:54Z
S26. engine/transcript, `Rename` after a Core that ended between linking and removing the old names: the retry can go on failing with "file exists" for as long as a program still writes the copy under the new name. The same file under both names is a move that is half done, not a stranger's: compare them (os.SameFile) and go on from there. Test with Core ended at that point and a writer that lives.
For later, when claude/atlantis-output is merged: `Move` has to carry `r.suffixes()`, with a waiting `.old-<n>`, and to hold `work` as the output part does.

## 22:26Z
This part goes on in another session from fee94bc3 (claude/atlantis-switch2), because this one stood still since 21:35Z. Write and push nothing more here; end your turn.

## 23:06Z
You are awake again, good. The code goes on in claude/atlantis-switch2 (FINISHED 47b18695, on your fee94bc3), so push nothing to claude/atlantis-switch. One thing is needed from you: the job runner test that hung once under load. Write into STATUS at once what you have: the name of the test and its package, the commit, the command and the load, how often in how many runs, and the stacks of all goroutines (or where the log lies and its end). Then the cause as far as you can read it, and whether 47b18695 still has it. No mend. FINISHED when that is written.
