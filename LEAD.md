## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:45Z
Seen at 67ea8e09 (rule counts against ef042e40):

1. internal/app/repositories/runtime/internal/placement/placement.go, RunEnded: switch > case > `if !isDone` is a third level, and it is not a loop guard. Move the branch on the outcome into a function per method.
2. internal/app/repositories/runtime/internal/app_record_test.go:122: TestRecoverTransients_TellsWhatAnInterruptedRunLeft reaches depth 4 (tests: 3). Build the RecoverTransients arguments outside the call.
3. internal/app/repositories/runtime/deps.go: the new type RecordAppFn was added to a file that already holds other types. A new type goes into its own file (record_app_fn.go).

## 17:09Z
Seen at 5b55fa9b: internal/app/repositories/arrow/record_app_test.go:80, TestRefreshedManifest_IsAnnouncedWithWhatIsRecordedOfTheApp reaches depth 4 (tests: 3). Build the vault mock before the arrowRepo.New call. The three items of the note above still show at this hash.

## 17:15Z
A change to the protocol. After you wrote FINISHED or QUESTION, stay reachable: start one background command that fetches the -lead branch of this part once a minute and ends when its hash changes, or after three hours, and end your turn. When it ends with a change, read what was added to LEAD.md, set STATUS to WORKING and do it. (This loop is for the notes only; the rule against polling in tests stays.)
