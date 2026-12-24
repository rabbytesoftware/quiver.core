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

## 17:22Z
Read at fd2a55d9; the code rules leave these. Behaviour is still being read and may bring more.
V1 internal/app/usecases/search.go imports the siblings extensionrows and extensionwords: one package with a singular name owns both, and extension_discovery.go uses it too. internal/domain/extensionfit/step_check.go imports ownfolder and wildcard: only extensionfit.go puts them together.
V2 internal/api/v0/endpoints/search/handlers/discovery_test.go: TestDiscoverHandler_Extensions goes into the test file of the source it tests.
V3 internal/app/repositories/discovery/extension_search.go:15: ParentsFn gets its own file.
V4 internal/app/repositories/internal/lookup/lookup.go:95: one guard returns an error and an answer. Split it, and wrap the error. internal/engine/manifold/translator/arrow/v0/extensions_v0.go:15: wrap the error.
V5 ruleset/arrow/internal/extensionrule/wildcard_rule.go:50: the rule's id is a named constant, as in shape_rule.go.
V6 internal/app/usecases/discovery_test.go:19: the old comment is false now and goes.
Short closures on one line stay as they are. Then the checks on the packages you touched, the linter for the whole part, and FINISHED with the new hash. If you have already been told that somebody merges your hash: they take the new one.

## 17:27Z
The behaviour, read at fd2a55d9; these join V1 to V6.
V7 internal/engine/manifold/ruleset/arrow/internal/extensionrule/shape_rule.go looks only at the shape of `extends` and the keys of a parent's types. A manifest that extends something and has variables, extensions of its own, expose, a preinstalled step, elevated or ui on a step, or a fetch, extract or portable step that writes outside its own folder (`../x`, a full path, the parent's folder) is valid on its own today, and is written on a row when the parent isn't in the library. All that no extension may have, whatever its parent allows, is refused by validation, with the method and the step, for every system the manifest serves. The rule has one owner: extensionfit and the ruleset use the same functions. A manifold case for each forbidden part.
V8 internal/app/usecases/search.go: with `extends`, arrows of the library come back without the check. They go through the same check as the others, before the limit is applied. Test: an extension added before its parent, whose parent then doesn't accept it.

## 18:20Z
Points on 54b909ca, from two reviews. Every fault gets fixed, with a test, also a rare one.
1. domain/extensionfit/step_check.go, withoutText: a step that fits no text is told as `step_not_allowed`, with method and step, instead of `run_not_allowed` and `fetch_not_allowed`. The documents too.
2. usecases/internal/extension/accepted_hits.go checks only `versions[0]` of a library extension. Check every version of a hit, keep the hit if any fits, and list only those that fit. Test both ways round.
3. usecases/internal/extension/find.go:31-35: a refused library extension is kept out of the vault's rows only when the library search found it too. Leave it out by its being in the library, not by the search's hits. But a version that fits stays findable, as in 2.
4. One parameter a line in function declarations: domain/arrow.go:74, extensionfit/method.go:27, extensionfit/extensionfit.go:147 and :149, extensionfit/step_check.go:12, :43, :82, discovery/extension_search.go:48, usecases/internal/extension/{accepted_hits.go:14,accepted_rows.go:18,find.go:40}. Short closures on one line are fine.
5. AcceptedHits and AcceptedRows are exported only for tests: unexport them and cover their cases through Find.
6. Package extension has no extension.go: rename find.go and find_test.go.
7. docs/spec/manifests/v0/arrow.md:443: a netbridge port without a plain name makes the manifest invalid by itself too.
Then FINISHED with the new hash.

## 18:43Z
From the behaviour review of e03ba8b8; the seven points are fixed. Fix each, with a test. All in internal/app/usecases/internal/extension/extension.go.
8. `isAcceptedRow`, the `isRefused` clause: when every version in the library is refused, a newer seen version that fits is hidden. The live search still streams it and the query after it drops it, against docs/spec/http-api.md ("Stream vs. re-query"). Drop the clause: each seen row is judged by its own manifest. A namespace the library holds is reported as `installed`.
9. The same place: with E@v1 of type A in the library and E@v2 of type B only seen, `type=B` shows it as seen and not installed. The second half of point 8 covers it; test it.
10. `fittingVersions`: the `os` filter is matched against any version, and refused versions are taken out afterwards. With E@v1 for Windows (refused) and E@v2 for Linux only, `os=windows/amd64` still answers E. Drop versions whose CompatibleOS lacks the asked system.
A rules review is still being read; its points may follow. Then FINISHED with the new hash.

## 18:43Z
From the rules review of e03ba8b8.
11. internal/app/usecases/internal/extension/library.go:10: `Library` now has four methods; an interface has one to three. Two interfaces, one a file: `Library` (Search, Versions) and `Manifests` (ParentVersions, HeldManifest), passed to `Find` separately.
Both reviews are now in: points 8 to 11. Then FINISHED with the new hash.

## 18:54Z
From the last rules review of 586b4c22; the behaviour review agrees.
12. extension/found_test.go:13 tests `Find`, which lives in extension.go: move the case to extension_test.go, and give found_test.go something of `Found` itself, or fold `Found` in where a test file fits it.
13. internal/app/models/search_result.go:24-25: the old comment on `CatalogHit` is no longer true and comments aren't kept: delete it.
14. extension.go, `fits` judges against domain.CurrentOS() while `isAskedFor` filters by the asked system: with `os` of another system, a version whose steps there the parent refuses is still listed. Judge the version on the system that was asked for, and on this computer's when none was. Test it with a refused step.
Then FINISHED with the new hash.
