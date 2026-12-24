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
