## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:46Z
Seen at b0d86da7. Some new code nests deeper than the limit (2 levels; 3 only for a guard whose body is one return, continue or break; 3 in tests). Please flatten these, for instance by moving the inner loop or table case into a function. No signature of the domain package needs to change.

- internal/domain/extensionfit/extensionfit.go:85 (neverInMethods, two nested loops)
- internal/domain/extensionfit/closest_fit.go:14 (ClosestFit)
- Tests at 4 levels:
  - internal/app/repositories/arrow/arrow_test.go:1202
  - internal/app/repositories/arrow/internal/acceptance/acceptance_test.go:153
  - internal/app/repositories/arrow/internal/cataloguing/cataloguing_test.go:634
  - internal/app/repositories/arrow/internal/store/extensions_test.go:51
  - internal/app/repositories/arrow/internal/store/internal/storage/search_test.go:274
  - internal/app/repositories/internal/lookup/lookup_test.go:151
  - internal/app/repositories/discovery/stream_test.go:31
  - internal/engine/vault/index_query_test.go:50

## 16:46Z
Seen at 9e9d9d76: one more for the nesting list above, internal/app/usecases/extension_rows_test.go:90 (TestSearch_Extensions, 4 levels, tests allow 3). The earlier ones are still there at this commit.

## 17:09Z
Seen at dd95b12f: two tests from this branch still nest 4 levels (tests allow 3): internal/app/repositories/internal/lookup/lookup_test.go:152 and internal/app/repositories/arrow/internal/cataloguing/cataloguing_test.go:646.

## 17:15Z
A change to the protocol. After you wrote FINISHED or QUESTION, stay reachable: start one background command that fetches the -lead branch of this part once a minute and ends when its hash changes, or after three hours, and end your turn. When it ends with a change, read what was added to LEAD.md, set STATUS to WORKING and do it. (This loop is for the notes only; the rule against polling in tests stays.)
