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
