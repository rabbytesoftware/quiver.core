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
