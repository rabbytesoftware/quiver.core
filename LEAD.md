## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:32Z
Question 1: yes, `arrow_installed`, 422, with that sentence and `detail.namespaces`. Keep the one way out: an arrow that is ready or outdated right after an uninstall that didn't end well (its last return says so) can be removed, or an uninstall that always fails would keep it for ever. A test for both sides.

## 16:46Z
Layout and nesting, checked on 0b9d4174 (all under internal/app). Please tidy before the last commit:

- Third level of nesting that is not a one-line guard: `repositories/runtime/internal/assembler/internal/dependency_folders.go:22` (log + continue), `usecases/row_removal.go:97` (append in loop + if), `repositories/runtime/internal/assembler/extension_run.go:57` (closure inside if) and `:113` (append in loop + if). Extract a function.
- Fourth level in tests: `repositories/runtime/internal/assembler/extension_run_test.go:84` and `:135`, `repositories/runtime/runtime_test.go:1494`, `repositories/lifecycle/internal/deps/deps_test.go:1645`.
- Source without a test file beside it: `repositories/runtime/uninstalls.go`, `repositories/lifecycle/internal/extension/extension.go`.
- Test file without a source file: `repositories/lifecycle/internal/extension/family_test.go`.
- Tests you edited still carry comments (`repositories/container_test.go:990` and `:1048`), and there and at `usecases/arrow_test.go:653` a signature is not one parameter per line.

## 17:31Z
For the session that started at 17:25Z; these join your points.
G3 The other half is finished: merge fd2a55d9 (not 7e2c910d; bc26ee21 in it keeps port names plain). A trial merge conflicts in AGENTS.md, docs/spec/http-api.md and dto/arrow_list_item.go.
G5 internal/app/repositories/runtime/internal/assembler/extension_run.go, problemsWith: an extension whose version or namespace isn't plain is refused even when no run step uses that value, so a row that follows `v1.*` can never be installed, updated or started. Refuse only when a run step of the method that is asked for names the value (${REF}, ${ARROW_NAMESPACE}, a dependency's value). Table test: named and plain, named and not plain, not named and not plain.
G6 A newer release of an extension that doesn't fit its parent (install_planner.go): an install that names no version takes the newest release that fits; when none fits it is refused with the problems of the newest. If the code picks the release earlier than the parent is known, say where before you change it.
G7 Two tests go four levels deep: deps_test.go:1670 and install_test.go:263.
G8 A name in an extension's run step that has no value (a port that wasn't reserved, a name of a shell such as IFS or HOME) is left as written by Expand, and the shell then reads its own. In an extension it is treated as a value that isn't plain: install, update, start and custom methods are refused, and on stop and uninstall the step isn't run.
G3 again: the other half gets a few more points (V1 to V8) after fd2a55d9. Merge fd2a55d9 now, and its final hash once its status says FINISHED with a new one.

## 17:38Z
Layout only, checked on afd9dfd2. Please tidy before the last commit:

- Third level of nesting that is not a one-line guard, in `internal/engine/vault/pathsafe.go`: `:103` (`olderEncodeRefSegment`), `:160` (`escapeComponent`), `:242` (`earlierIdentityDirs`). Extract a function or use `slices`.
- `internal/engine/vault/opened_folder_test.go`, `filesOf`: the function literal given to `filepath.WalkDir` needs one parameter per line.

## 17:47Z
Layout only, checked on eacd394e: `internal/app/repositories/runtime/internal/launch/launch_test.go:915` (`TestBegin_TheLogNamesTheStepsLeftOut`) goes four levels deep. Please tidy it with the other two deep spots before the last commit.

## 17:52Z
Layout only, checked on a2f6b482: `internal/engine/vault/opened_folder_test.go:175` (`TestVault_LegacyWorkDir_StillUsed`) goes four levels deep with the closure given to `t.Cleanup`. The nesting notes before this one are done.

## 18:18Z
Both questions are answered.
1. Yes, build what you'd choose, for the add and for the install, with a limit of 10. The row keeps its selector; a pin, a commit and a moving tag stay as they are; when none fits the refusal has the problems of the newest.
2. Leave `match.extension` out; `extends` and `extension_type` are enough. The name was a leftover in the point.
3. G1 is withdrawn: folders keep the names develop gives them. Take out what was changed for it (the new spelling of names, the renaming of a folder when it is opened, the mark of a cut name, the handling of %XX on the Path, and their tests and documents), so that the vault names and finds folders exactly as develop does. G2, G5 and G8 stay: in the run step of an extension a value that isn't plain is refused, and the folder of an arrow is such a value too.
54b909ca is the final hash of the other half, so nothing more is to be merged from there.
Every fault that is found gets fixed, with a test, also a rare one. Nothing goes on a list of things known and left, except what the points here say to leave.

## 18:20Z
A correction: the other half gets a few more fixes after 54b909ca (a step that fits no text becomes `step_not_allowed`, and the library's versions are all checked in a search). When claude/atlantis-ext-rules-status says FINISHED with a newer hash, merge it. Go on with your points meanwhile.

## 18:25Z
For the merge of the newer claude/atlantis-ext-rules: RuleRunNotAllowed and RuleFetchNotAllowed are gone there, both are RuleStepNotAllowed (`step_not_allowed`). Change what still names the old ones: lifecycle/internal/extension/admission_test.go:65, arrow/internal/acceptance/acceptance_test.go:88 and :170, docs/spec/manifests/v0/arrow.md:465.

## 18:31Z
Checked on d5462f07 (paths under internal/).

- Fault: `app/repositories/arrow/internal/advance/accepted.go` (`NewestFitting`). When the newest release of an extension is refused, an older release with no `extends` passes `acceptance.Check` (current is nil, so `extendedBy` is nil), and so does one that extends another arrow that isn't in the library. The add or the dependency add then records that release, which is not an extension of the same arrow. An older release should fit only if its `extends.arrow` equals the newest one's. Please add a test for both cases.
- Small: `app/repositories/runtime/internal/assembler/extension_run.go` (`nameIn`) cuts at the first `/<host>/` in the path. If the directory above the vault holds that segment too, parts of it are judged and can be refused. Cut at the folder's own start.
- Rules: old comments stay on the methods of the `Store` interface you changed (`app/repositories/arrow/internal/store/store.go`, lines 58 to 155).
- Third level of nesting that is not a one-line guard: `engine/manifold/versioning/internal/drift/releases.go:21`, `app/repositories/discovery/discovery.go:321`. Fourth level in tests: `advance/accepted_test.go:152`, `lifecycle/internal/deps/joining_test.go:129`, `runtime/internal/assembler/extension_run_test.go:117`.

## 18:35Z
Checked on 534b726b: the release and folder-name points are fixed. Left: `internal/app/repositories/runtime/internal/assembler/extension_run_test.go:139` (`TestExtensionRun_AFolder`) still goes four levels deep (table loop, subtest, inner loop). `discovery.go` is fine as it is.

## 18:42Z
The rules half is ready to merge: claude/atlantis-ext-rules at e03ba8b8. Merge that one, not 7dced1b5. After it `RuleRunNotAllowed` and `RuleFetchNotAllowed` are gone: acceptance_test.go:88 and :170 and admission_test.go:67 become `step_not_allowed`. The `extends`/`extension_type` columns of the catalog moved to the version rows. A review of e03ba8b8 is being read; its points go to that session and would reach you as a newer hash. Then FINISHED with the new hash.

## 18:53Z
The rules half has moved: merge claude/atlantis-ext-rules at 586b4c22 (not e03ba8b8 or 7dced1b5). Known conflicts: AGENTS.md, docs/spec/http-api.md and dto/arrow_list_item.go; keep what both halves say. `Find` now takes `Library` and `Manifests` separately and returns a `Found`. Run all the tests of both halves after the merge, the integration ones too. Then FINISHED with the new hash.

## 18:59Z
On d520a99a. Three things must work differently, and one is left; each with a test and the documents.
G9. An arrow that names an extension under `tools` or `services`: that dependency fails with `extension_parent_missing`, whether the parent is installed or not. Only installing an extension itself records its parent. Take out what joins it to an installed parent (lifecycle/internal/deps/internal/joining), with its tests and docs/spec/usecases.md:553.
G10. Uninstalling a parent: an extension that runs is stopped first and then uninstalled; it isn't a failure. Only when the stop or the uninstall fails does it end there, and the parent isn't touched. A waiting or downloading job of the parent or of one of its extensions is cancelled first.
G11. This replaces the end of G8 and what I said on stop and uninstall: these two are never refused and no step of theirs is left out. A name whose value isn't plain, or that has no value, stays as it was written, and the shell must not put anything in its place either: neither a variable of its own (`${REF}` empty in `rm -rf dir/${REF}` would remove dir) nor a part of the value. The program sees the text `${REF}`. Test it through a real shell, with the name bare, in double and in single quotes, on Linux; and the text that is built for Windows. Install, update, start and custom methods stay refused.
G12. A job of an extension that is cancelled leaves its parent marked as wanted, and the row of a dependency that this job added. The link may stay. Take back the mark if this job set it, and a row that this job added and nothing else needs. An app that the person asked for, or that another extension needs, keeps its mark.
The rules half gets one more hash after 586b4c22: merge it when claude/atlantis-ext-rules-status says FINISHED with it. Then FINISHED with the new hash.

## 19:03Z
The rules half is final: merge claude/atlantis-ext-rules at ae1f0f68, one commit after 586b4c22. Nothing more comes from there. Then G9 to G12, and FINISHED with the new hash.

## 19:13Z
4b641101, internal/engine/wizard/internal/step/run/internal/shelltext (from reading the code, nothing run):

1. writer.go textOf/carry: a second shell can still expand a kept name to nothing. Inside single quotes textOf returns early, so env[name] is never set, also for a reserved name: `sh -c 'rm -rf "dir/${REF}"'` gives the inner sh the text ${REF}, it has no REF, and removes dir/. A name that is not reserved gets no env entry at all, so `sh -c "rm -rf dir/${DATA_DIR}"` (DATA_DIR unfilled) does the same. Right: whatever a second shell expands for a kept name is its own text, however it is quoted (mind names the process environment already holds, such as HOME).

2. reader.go takenInCommand: `<<` inside $(( )) is a shift, but it opens a here document that never ends. In `n=$((1<<2))` followed by `rm -rf 'dir/${REF}'` on the next line, the program gets ${QUIVER_TEXT_1} inside the single quotes.

## 19:30Z
On c0ed0941. G9, G10 and G12 are right as I read them; two reviews of everything but wizard/internal/step/run begin now.
G13. To G11, and to G8, where I asked for more than is needed: a reader of shell text (step/run/internal/shelltext) isn't wanted. The shell can do it: the command stays as it is written and the environment of that step holds the name with its own text, REF=`${REF}`. Then the shell puts the text `${REF}` in its place, bare, in double quotes, in `$( )`, in backticks, in here documents and in a second shell, and in single quotes it stands there anyway. A name that no shell takes, such as `${host/user/name.VALUE}`, is written in the command as a name of Quiver's own that holds that text. Take shelltext out.
Which names: only those that Quiver itself fills in and whose value isn't plain, or that Quiver knows and that has no value, such as a port that wasn't reserved. A name Quiver doesn't know (HOME, IFS, XDG_DATA_HOME) belongs to the shell, as in the step of any other arrow: it isn't set, and it is no reason to refuse an install, an update, a start or a custom method.
The tests of G11 through dash and bash stay, with `${NAME:+x}` and `${NAME%.*}` as the shell treats them. If something can't be done this way, say what before you build another way.
G14. command_text.go:27 has a closure inside an if; it goes with G13.

## 19:36Z
From the review of behaviour of c0ed0941; the review of the code may add to it. Each with a test. Paths under internal/app.
G15. (with G13) repositories/runtime/internal/assembler/extension_run.go:143-145 refuses a run for a name that has no value, such as `${HOME}`. Only names that Quiver knows are looked at there too.
G16. A Core that dies after the install of an extension ended and before its job did: jobrunner/recovery.go records the job as done, and nobody marks the parent as wanted, so it can be taken away by itself later. The mark belongs to what the recovery concludes as well. An error of MarkParent isn't only logged: it is tried again, as the job's other ends are.
G17. repositories/lifecycle/internal/extension/removal.go:98-100, 132-134: a refusal after the first extension is gone (the parent was started meanwhile, or its job reached installing) answers `state_violation` or `download_already_installing` without `removed`. Once something was removed, every refusal is `extension_removal_failed` with `removed` and the reason in `message`.
G18. repositories/lifecycle/internal/deps/install_planner.go, `recheckTarget`: when the release moved while the job waited, the parent isn't chosen again, so the job fails although another installed version of the parent, or an older release, fits. Choose again as at the request, and write the link anew, as the extension isn't installed yet.
G19. repositories/lifecycle/internal/bracket/updater.go:157 and :171: between the check of the parent's new manifest and its writing the parent is stopped, and an extension that was queued can be installed against the old rules in that window. The check and the writing have to hold together against the start of an extension's install.
G20. repositories/lifecycle/enqueuer.go:36 and install_planner.go:44 mark the row as wanted and may move it to a newer release before the parent is looked at (:51). With `extension_parent_missing`, and with `extension_not_accepted` before the job is queued, nothing has changed.
G21. Two doubts, to prove or to rule out with a test: an extension of a type that allows dependencies names its own parent as a tool, and the parent can't be removed any more because of its own extension; and the adoption of an installed parent, which changes its manifest without a look at the extensions that would stop fitting.

## 19:36Z
From the review of the code of c0ed0941. With G13 to G21 this is all of it. Paths under internal/app, L = repositories/lifecycle.
G22. Together with G19, one owner for all of it: what changes a parent with its extensions, and what begins or links an extension under that parent, take the parent's turn, or look again under it.
  a. L/internal/extension/removal.go:121-137 reads which extensions are installed before their jobs are cancelled, so one that was installing and ends in between isn't seen: the parent goes and the extension stays without it. Cancel first, then read.
  b. The turn of a parent (:80) covers removals only. `joinParent` (L/internal/deps/install_planner.go:64) and the beginning of an install still see it ready until `leave` (:88), so an extension can begin after the last look.
  c. While a parent is updating (`isUsable`, L/internal/extension/admission.go:171) a new extension is judged against the old or a half-written manifest, and after a failed update against one that was taken back. It is judged against what the parent has once its update ended.
  Tests that hold each of these windows open with a signal, not with time.
G23. L/internal/bracket/update_planner.go:40 offers only the newest release: with v1 installed, v2 that fits and v3 that doesn't, v2 can't be reached, and arrow/internal/advance/accepted.go records v3, so "update available" stays for good. An update takes the newest release that fits, by the same choice as add and install, and only one that fits and is newer is recorded as available. Without one the update isn't started and the installed version stays.
G24. usecases/internal/rowremoval/rowremoval.go:155 asks only whether the parent is needed. The row of an extension that another arrow needs goes with it, though its own removal answers `dependents_exist`. Ask for each before the first is removed.
G25. Rules:
  - usecases/arrow.go:14-15 imports two packages under internal/: only the composition root wires those.
  - `Extension` has 7 methods, and the interfaces `Arrow`, `Graph`, `Runtime`, deps/extensions.go:9 and `store.ExtensionLinks` more than 3: split them by who uses them. `extension.Extension` repeats its package's name.
  - advance/accepted.go: `AdvanceToAccepted` (:68) and `NewestFitting` (:13) change something and answer something; separate the two.
  - cataloguing calls advance, and advance uses arrow/internal/store, all under one internal/: what they share goes to its owner above them, or comes in through an interface.
  - One parameter a line in the function types at extension.go:53 and removal.go:19 and :27.

## 20:04Z
1ad86591, rules only, from reading and the structure checker (nothing run). Paths under internal/.

- Old comments stay on functions you changed: app/repositories/arrow/internal/advance/advance.go (AdoptInstalled ~226, manifestAt ~414), advance/target.go:18 (CheckAvailable), engine/wizard/internal/step/expand.go:9 (Expand) and its test expand_test.go:253. Remove them.
- A third level of nesting: lifecycle/internal/jobrunner/carrier.go:170, lifecycle/internal/admission/admission.go:115, lifecycle/internal/removal/removal.go:100, :235, :264 (closures inside a block), engine/wizard/internal/step/expand.go:26.
- A fourth level in tests: lifecycle/internal/bracket/turns_test.go:30, arrow/internal/advance/accepted_test.go:214, lifecycle/internal/deps/install_place_test.go:54 and :102, lifecycle/internal/jobrunner/conclusion_test.go:65.
- A parameter not on its own line: lifecycle/internal/settle/harness_test.go:129, app/usecases/arrow_test.go:787, expand_test.go:256.

## 20:26Z
229e6b35 is being reviewed. Meanwhile:
G26. TestCrash_MidStop_Recovery ran into its 120 s once in five full runs. Find the reason: run it under load with its log kept, and when it hangs take a dump of the goroutines of Core and say who waits for whom. If it is in Core, mend it there; if it is the test's, what it doesn't wait for. No longer limit, no retry. claude/atlantis-output has a mend for two tests of tests/integration/killed that ended Core before the program had printed (1aadf292); look whether it is the same.
G27. (G25) New interfaces have at most three methods: graph/internal/store/extension_links.go (4), lifecycle/internal/deps/graph.go (5, was 4) and repositories/arrow/extensions.go (4, was 3) under internal/app. Split them by who asks. advance and cataloguing don't import their sibling arrow/internal/store.
G28. repositories/arrow/internal/advance/advance_test.go:150 is on the fourth level.

## 20:30Z
From the review of the behaviour of 229e6b35; G13 to G19, G21, G22 and G24 hold. The review of the code still runs. Paths under internal/app/, L = repositories/lifecycle/internal/.
G29. Nothing waits for the turn of a family inside a request or in the one fetcher. L/deps/install_place.go:38 takes it inside the request while an update of the parent or of any other of its extensions (L/bracket/updater.go:117) holds it to its end: the client runs into its time limit and the install is lost, with no job and no word. Instead the install is queued at once, its link written before as now, and the choice of the parent's version and the check are made again when it is about to be installed. A job whose family is busy keeps its place as a waiting one, and the jobs behind it go on; `placeAgain` in install_planner.go doesn't hold the fetcher. It can be cancelled and paused all that time, an update of an extension that waits too, and it says `waiting`, not `downloading` or `installing`. It goes on when the turn is free, by a signal and not by asking again and again. Tests: an update that is held, with an install, an update and an unrelated job behind it; cancel in each; Core ended and started again meanwhile.
G30. L/removal/removal.go:75 and :160: removing a parent waits for the turn too, the client gives up, and the parent goes much later. It is refused at once, like an arrow that is busy itself today (`state_violation` with what it is doing), naming the arrow of the family that is updating or installing. Jobs that only wait or download are cancelled first, as now. Once it has begun it goes to its end, also when the client leaves.
G31. An adoption is no order but a fact: the app that announces itself runs in that version already. It is never refused because of an extension. The version and manifest are recorded, and an extension that no longer fits is one that "stopped fitting": it isn't started or updated until it fits, and can be stopped and uninstalled. Tests: adopted with one that fits and one that doesn't; the update offered afterwards; docs/spec says so.
G32. internal/domain/stepreferences/stepreferences.go:60 counts a name inside a default, so `${CACHE:-${TOKEN}}` with TOKEN declared and without a value is refused with `missing_variable`, also when CACHE is set; on develop it runs. Refused is only what develop refuses. Table test: outer set, outer not set, both not set, nested twice.
G33. (G23) repositories/arrow/internal/store/releases.go:72-73: when the installed tag is no longer in the list, only the newest release is tried. Look through the newest ten for the first that fits, as adding does, and don't offer one that is known to be older than the installed one.
G34. (G20) repositories/lifecycle/enqueuer.go:43 marks as wanted after the job is queued, with the context of the request, so the mark can be lost while the job goes on, and a failed mark answers an error for a queued job. Place, then mark, then queue, and none of the three ends halfway because the client left.
What stays as it is: removing a parent from the library takes the rows linked to it.

## 20:30Z
From the review of the code at 229e6b35; with G26 to G34 this is all of it. It found G29, G30, G33 and G34 on its own too. Paths under internal/app/, L = repositories/lifecycle/internal/.
G35. (G23) repositories/arrow/internal/advance/target.go:40: a newest release without a manifest is known as absent at the second check and ends the search before `fittingAhead` runs, so an older release that fits is offered once and then taken back. A release that is known as absent is passed over, and the search goes on. Test: v1 installed, v2 fits, v3 without a manifest, checked twice.
G36. L/jobrunner/carrier.go:113 with L/bracket/updater.go:117 and L/removal/removal.go:317-322: an update that only waits for the turn counts as installing, so a removal that holds the turn stops halfway with `download_already_installing`. With G29 such a job is waiting: the removal cancels it.
G37. (G30) removal.go:75, `mayWait`, asks only about the parent's own job. All of the family is asked before anything is cancelled or removed; then it is refused at once, or it goes through.
G38. repositories/arrow/internal/store/releases.go:96 with L/admission/admission.go:84: when adding took an older release because the parent refused the newest, that newest is no longer recorded, so after the parent has changed an install takes the old one. What was passed over is looked at again when the install is judged.
G39. (G20) install_planner.go:75-81: when `graph.Resolve` or `Prepare` refuses after `place`, the link and the release it moved stay. Put them back, or place only once nothing can refuse any more.
G40. L/../open_jobs.go:33-43: while the mark of the parent is put off, an update is answered with the install job that has ended. It is answered with a job of its own, or waits its turn in the queue.
G41. With G31 an adoption asks nobody, so the second check for stranded extensions goes (repositories/arrow/internal/acceptance/acceptance.go:89-131), and with it repositories/internal/familylinks, its late binding through an atomic pointer and the branches for `a.links == nil`; L/admission/stranding.go is the one owner. L/deps/internal/kin doesn't repeat the interfaces of its neighbours.
G42. (G27) Also over three methods and new or grown: admission.Admission (4), removal.Runtime (6), jobrunner.JobRunner (5, was 4). repositories/arrow/preinstalled.go:58-61 still has comments on a type that changed.
Then the full checks, one reader who wrote nothing, and FINISHED with the hash.

## 20:49Z
One thing for the checks before FINISHED: the job `test-coverage` in .github/workflows/ci.yml runs all tests in `golang:<version>-alpine`, as root and with BusyBox. A test that takes GNU's `ps`, `cat` or others for granted fails there, and process output's tests did. Run yours that way, in that image if you can have it or with BusyBox's applets first in PATH, and say so in STATUS.md. The three known ones (`wizard_linux_test.go` with its browser, and `TestNew_WhatTheProgramSees_IsAsIfNothingHadHeldIt`) are being mended in claude/atlantis-output.

## 21:00Z
G43. (G31) An adoption that records another commit or version than the row had stamps `InstalledAt`, on the row that is listed already too: what is on disk was put there now, and no job says so. Without it Desktop can't tell that a failed update from before is over when the app was replaced by hand. The same version announced again changes nothing. Test both, and say it in docs/spec/domain.md at `InstalledAt` and in versioning.md. See that the size is measured again too, as after an install.

## 21:34Z
From the review of the code at 32d7eef9; the review of the behaviour still runs, so more may follow. L = internal/app/repositories/lifecycle.
44 was the last number of before. Most is mended and nothing is left of the second check. Left:
G45. MAJOR: a new busy loop. L/internal/jobrunner/recovery.go:84-97 with ledger.go (`write`, `retry`), jobrunner.go:141, parentturn.go:118-127 and lifecycle.go:138: `concludeInTurn` takes the turn, `conclude` fails for a reason that stays (the mark postponed, Record or Restore fails, a full disk), `leave` frees the turn, that wakes the runner, and `step` begins with `ledger.retry` at once. The waiting time of `later()` never applies, and a core spins with a line of error each time. An entry that is held has its own time, and a wake because a turn was given back doesn't bring it forward. Test it with a conclusion that fails for good: counted tries, no wait on time.
G46. (G39) L/internal/deps/install_place.go:80-81 asks `Resolve` for the declared edge as it is, while `Resolve` walks children by `dependencyIdentity(edge)` (graph.go:411-420). For a dependency with a constraint the default version is judged: an install is refused for a version nobody installs, and a cycle in the right one is missed. Test both.
G47. (G37) L/internal/removal/removal.go:366-381, reached from 270-276: with the turn free only the parent is asked `mayWait`, and the jobs are withdrawn one by one. When one is still at `installing` with its conclusion postponed, others are cancelled before the refusal. Ask all, then withdraw.
G48. (G34) L/enqueuer.go:42 calls `MarkWanted` with the request's context where a job is queued already; line 58 does it right.
G49. (G43) arrow/internal/advance/advance.go:302-309: an adoption of another version stamps `InstalledAt` also when no commit is known. The ref tells it. docs with it.
G50. Rules: one parameter a line in arrow/internal/advance/accepted.go:37 and 104, L/internal/removal/removal.go:98, repositories/container.go:391 and 398; L/internal/jobrunner/internal/gate/gate.go:61-76, `TakeBack` changes and answers, split it; L/internal/jobrunner/carrier.go and recovery.go each join the siblings `conclusion` and `gate`, which only the package's own wiring file may; `ResolveNew` gets an interface of its own beside `Store`. The comments in tests/kit/env.go:288, 345 and 356 go.

## 21:35Z
From the review of the behaviour at 32d7eef9; with G45 to G50 this is all of it. No way was found for a job to wait at the gate for ever or for two to wait for each other, and `queued` is right. Paths under internal/app/repositories/.
G51. (G29) Clients take the job at position 0 for the one that downloads; that is what a pause, a resume and "download now" are built on. A job that waits for its family and stays at position 0 breaks it: its card offers Pause, which stops another job, and the one that downloads can't be paused. So the front is always the job that downloads, or the one that is paused: when the fetcher takes a job past others that wait, it moves to the front and they stay right behind it in their order. When a family's turn is free again, the running download isn't put back for it; the freed one is simply next. lifecycle/internal/jobrunner/internal/gate/gate.go:47 and 78, fetcher.go:70. "Download now" on a job that waits puts it next after the running one, and never ends a pause without starting anything.
G52. With G51 `POST /download/{id}/pause` and `/resume` go back to the front job as they were, and `requeueReplaced` goes if nothing needs it. Test: pause the running one while another waits, free the family, resume by the same id; the same over a restart of Core (downloadqueue/internal/commands/refused.go:45, recovery.go:77).
G53. lifecycle/internal/removal/removal.go:90-97: uninstalling P@v2 is refused because an extension of P@v1 is being installed. Only what belongs to the version that goes, or needs it, holds it up. Test with two versions, each with and without extensions.
G54. removal.go:126 with parentturn: whoever waits for a turn has no order, so an update can go before a removal that waits inside its request, and the request then waits for a whole job. A removal that waits goes first.
Then the full checks, one reader who wrote nothing, and FINISHED with the hash.

## 22:26Z
5956bc94 is being reviewed. Meanwhile, since you know this code best, merge the downloads part into your branch: claude/atlantis-downloads at 432e2fdb (reviewed; a small last state of it, 51 to 57 in its LEAD.md, is named later). It holds the output part up to 7c82d6d6. L = internal/app/repositories/lifecycle.
Must hold afterwards:
- The two parts together would spin: with the downloads an entry that waits for a living step is `await`ed without a time (L/internal/jobrunner/ledger.go:74, recovery.go:151), so every wake runs it; with yours every turn that is given back wakes the runner (parentturn.go:157-169, jobrunner.go:53, recovery.go:106-118). `concludeInTurn` takes the turn, `conclude` awaits, `leave()` wakes, and again. In ledger.go: keep the downloads' `due` and `pauses` for each held entry, take from yours only the flag "a wake from outside" and use it for `await`ed entries; `Wake()` sets it, a turn given back (`crew.wake`) doesn't. Your `hurry` goes for held entries. So there is one way in which a held entry keeps its own time. Test: a job that needs a turn, with a step that lives; count the conclusions after one wake. Your test for G45 stays too.
- `conclude` has the downloads' body (`ranThrough` on `LastJobReturn`, the error of the first read, the look whether steps live); `recordDone` ends with your `finishWell`.
- L/open_jobs.go:57 `hasRun` reads `LastJobReturn`, a start overwrites `LastReturn`.
- `lifecycle.New` gives `turned`, not the plain runtime, to the dependencies and the updater.
- `isRefusal` keeps your exception for a conclusion that is put off.
- A stop of a `detached` arrow is the output part's, and a job that waits for its family holds no fetcher.
- No test of either part goes, and no behaviour: say in STATUS.md for each conflict what you took.
All checks, then FINISHED with the hash. Notes from the review of 5956bc94 may come in between.

## 22:28Z
The review of the behaviour agrees with 5956bc94: G45 to G54 hold. Two rare ones, after the merge (paths under internal/app/repositories/lifecycle/internal/):
G55. parentturn/parentturn.go `holderOf` writes `Parent` when the job takes its turn, and `place` in `Judge` (deps/install_planner.go, `recheck`) can move the link from P@v1 to P@v2 while the turn is held. Then the job still counts for v1 (`holder.go`, `takesAlong`): uninstalling v1 is refused for as long as E installs into v2, or it cancels E's job. The job's parent follows the link in the same step. Test with both versions installed and the choice changed between queue and install.
G56. parentturn/hold.go `hinders` ignores holds that wait, so a second uninstall of the same parent isn't refused while the first still waits for its turn (removal/turn_taking.go, `turnOf`), and fails late. Refused at once, like when the first has the turn. Test with a cancelled job that hasn't ended yet.

## 22:29Z
From the review of the code of 5956bc94; with G55 and G56 this is all of it. L = internal/app/repositories/lifecycle.
G57. MAJOR, goes with G55 (same place): while E's job holds its turn as v1's, `place` can move E to P@v2 while v2 is being uninstalled: `Choose` (L/internal/admission/admission.go:30-50, 146-167) leaves out only a parent that is `uninstalling` already. Then the uninstall of v2 stops halfway, after other extensions are gone, or v2 leaves and E is installed without a parent. So: `Choose` never picks a parent that a removal has asked the turn for, waiting or held, and the move of the link and the job's parent happen under the lock that hands out turns; what no longer fits when its turn comes is judged again or fails with the rule's code before anything is touched. Tests by signal: the removal of v2 before, between and after the choice, each time either E goes with v2's extensions or stays whole with v1.
G58. L/internal/removal/turn_taking.go:69-72: `cancelFamily` runs before `AwaitToUninstall` registers the hold, so a job queued in between goes first, against usecases.md. Register first. The test of G54 fails without the mend only by chance: make it certain by a signal.
G59. `Identity()` at bracket/advancer.go, deps/sync.go (`edgesToNs`) and bracket/update_planner.go:113 has no test that fails without it.
G60. docs/spec/http-api.md: "Moving a job that has to wait to 0 puts it at 1" isn't always so (L/mover.go:31-33 and 42-43); say it as usecases.md does.
G61. `MoveJob` and `Move` stand in small interfaces of their own, `Lifecycle` and `Queue` don't grow. `noParentOf` in the arrow package's parent_of_fn.go gets a file and a test. One parameter a line at L/mover_test.go:18, L/enqueuer_test.go:317 and 324, L/internal/deps/install_place_test.go:204 and 221.
G55 to G57 first if the merge isn't far yet, else right after it.

## 23:27Z
1bd18357 is taken for its last review. From your own list, as a small state on top of it (what the reviewers find comes to it):
G62. A dependency that an update dropped stays installed when Core stops while its uninstall waits for its family. Every fault that is found gets mended: the next start sees what is still to be let go, from what is stored already and without a new list if there is a way, and does it once the family is free, unless something needs it again meanwhile. Test over a restart, with and without a new need.
G63. Nesting: lifecycle/internal/bracket/advancer_test.go:76 (four levels), graph/graph.go:164, engine/manifold/ruleset/arrow/variable_refs.go:68, and the four functions of the downloads part you named (say which; the downloads may have changed them since, so only what is yours). The comments on interface methods in repositories/discovery/discovery.go and usecases/discovery.go go where the change touched them.
G64. The downloads go on from 432e2fdb: 030ee638 is reviewed (one turn for each job, waits ended by the tests themselves, a settling at shutdown). You don't join it; the joining session brings both together. Say in STATUS what of yours stands on the ledger, `turned` or the turn of a family in a way that a turn for each job changes, so nothing is lost there.
A new rule of the owner, for everybody: never bring external libraries into Quiver's own code (no vendor folder, no copied or patched module).

## 23:32Z
Both reviews of 1bd18357 are in: the rules agree, the behaviour doesn't, for G65. These come to G62 to G64.
G65 (major). A job whose step may still live can stand still for good and keeps its family's turn.
- `recovery.conclude` files it with `ledger.await`, which gives it no time; `isNext` then asks for `isCalled`, which only `jobRunner.Wake` sets and every `takeDue` clears. The ledger's timer and `later()` wake the crew, not the ledger.
- How it happens: Core starts with an installing job whose row still holds the execution, and the first write that settles the row fails once. `Start` finds the step alive and awaits it. The next `goOn` settles the row, nothing calls, `retry` leaves the entry out. The job stays installing, the family stays queued, the uninstall of the parent is refused, until something unrelated wakes the runner. The same at run time when the write of a late end fails and the first settling after it fails too: that step has used up the call.
- Wanted: a settling that wrote a row counts as a call for the awaited entries, in the same `goOn`. An entry must still not be asked again only because a turn came back or a timer rang, so that two ledgers can't spin (`TestLedger_AStepThatLives_IsAskedAboutOnceForEachCall` stays as it is).
- Tests for both ways, with a write that fails once; no waiting on time.
G66. `takeFrom` (removal/turn_taking.go) reads `linked` before the hold is registered, and the closure keeps that list. An extension that moves to another parent in between is taken out of the hold's `Extensions` but not out of the list, so its job is withdrawn with the old parent's, or the uninstall is refused because of it. The list comes from the hold, or is read again once the hold is there; every use of the old list in that path is looked at. Test with the move between the reading and the hold.
G67. `holderOf` (parentturn/parentturn.go:309) reads the job's parent outside the lock, and the hold is taken later in `take`. When the link moves between the two, the hold keeps the old parent and `follow` can't reach it, so the old parent waits for a job that isn't its own any more. Both reviewers came to it. Read the parent and take the hold under one lock, or compare after taking. Test.
G68. internal/app/usecases has 16 source files (15 at most): group what belongs together. internal/app/repositories/usage_test.go:44 has two parameters on one line.

## 00:10Z
The reviews of dec957ab are in. G63, G65, G67 and G68 are through. Four points, the first one matters:
G69. The look at Core's start (lifecycle/internal/cleanup/cleanup.go) takes far more than what an update dropped: every installed row without `UserInstalled` that nothing names. With the library of a person who comes from the last stable release or from develop that uninstalls things nobody asked to lose: an arrow installed by hand (`deps.Install` never set `UserInstalled` there, only Add did) whose former parent was removed from the library; a dependency that an old fault left installed; and one that runs at that moment is stopped first (`LetGo`, `retire`, `BeginStop`). Tie it to what the update really dropped: in the loop over `RemovedDeps` (deps/sync.go:68) the dependency's own row is marked as dropped before `LetGo`, and the look takes marked rows only. A row that was never marked is left as develop leaves it. The mark goes away when the dependency is needed again (a new edge, an extension) and when a person adds or installs it; the other checks of `LetGo` stay. Look too whether an update's own drop marks and lets go in an order that a stop of Core at any point between survives: before the mark `PendingDepSync` is still there, after it the mark is.
Tests: a library of the old kind (installed by hand, without the flag, former parent gone; a left-over one; one that runs) is the same after the first start and after a quiet moment later; the dropped one goes; one that was dropped and is needed or asked for again stays.
A dependency a person started or installed by hand and that an update drops: say in STATUS what happens to it on develop, and keep that.
G70. The rest of G66 is closed too: `withdrawFrom` (removal/turn_taking.go:75-87) reads the links and then cancels; in between `Judge` can move the extension to the other parent and its queued job is cancelled although it is that parent's now. Under the turns' lock: check the link and mark the extension as being withdrawn; `Join` doesn't move a marked one until the cancel is over, and `place` waits for that without asking again and again. A test that stops exactly between the two.
G71. `LetGo` doesn't belong in `Deps` (deps/deps.go:89, 19 methods now): an interface of its own. `cleanup.New` takes the library it reads without widening `lifecycle.Arrow` (lifecycle/arrow.go:18).
G72. usecases/internal/ranking/ranking_test.go:71 nests four levels, three are allowed.
Only -race on what this touches and the integration tests once at the end.

## 00:48Z
The reviews of 1e1444f8 are in. G69, G70, G71 and G72 are mended. What is left is the owners of the new packages and three older faults that develop has too; all of them are to be mended.
First the packages, because the rest builds on them:
G73. No package of its own for what an owner does already. (a) lifecycle/internal/retirement goes: `Retire`, `RetireOnceFree`, `stopIfItRuns` into `removal`, which has `Stopper`, `Uninstaller`, `BeginStop` and `BeginUninstall`; `IsWanted` into `keeping`, beside `NeedsParent`. (b) lifecycle/internal/cleanup and lifecycle/internal/dropping are one subject, letting go of what an update dropped: one package `dropping`, and `LetGoFn` falls away. (c) arrow/internal/dropping: `MarkDropped`, `MarkNeeded`, `KeepNamed` go where `MarkUserInstalled` is. The package `cataloguing` itself is going (another branch: the writing of a row to `advance`, `Remove` and `MarkUserInstalled` to the arrow repository), so put them beside `MarkUserInstalled` in a file of their own, which moves along. (d) `Drops` doesn't widen the `Arrow` interface (arrow.go:35): who needs it declares it small. (e) One parameter a line: arrow/internal/reactions.go:24, :32, project_naming.go:13, project_naming_test.go:50, :54, :79, :84, lifecycle/internal/deps/harness_test.go:62.
G74. An update that fails loses what the new version dropped: `Drop` (deps/sync.go:67, from bracket/updater.go:220) uninstalls before `BeginUpdate`, and settle/settler.go:201-206 puts the manifest and the edges back but installs nothing again. The update only marks. Once it has succeeded (`commitUpdate`, and `Record` for one that ran through while Core was down), the look is armed again and lets go; it waits already until no job is `installing`. When it failed, the restore takes the mark away, as today. The row of a dependency being uninstalled keeps its mark until that is recorded.
Two things go with it. An exposed name: a new version may take over a command that the dropped dependency exposes, and the shelf refuses a name another arrow owns; a name whose owner is marked and needed by nobody else counts as free for that update, and comes back to its owner when the update fails. And the parent's services are stopped first (updater.go:201): when the reaction to that stop runs late, `maybeAutoUninstallStopped` leaves a marked row alone.
Tests with a whole Core: a failed update keeps the dependency installed and usable; a good one lets it go; Core stopped after the mark, during the steps, after success before the record, after the record before the letting go; a new version that takes over the command, good and failed.
G75. A changed selector (`lib@v1.*` to `lib@v2.*`) installs nothing: `DiffDeps` (repositories/graph/graph.go:349-381) compares bare names and reports it as `Constrained`, `SyncTargetDeps` acts on added and removed only. So the parent runs without its library, and v1 stays for good. The update installs what the new selector names, and the old row is dropped like any other (G74), when no other arrow's selector still means it. For that `HasDependents` and `KeepNamed` have to ask by selector and not by bare name; look at everybody who calls them. When the row that is there fits the new selector too, nothing changes.
G76. A row that is in the library but not installed doesn't need what it names: `isDropped` and `KeepNamed` count installed rows, as the way of the uninstall on develop does (it counts installed parents only). An install brings its dependencies anyway.
Say in STATUS what each of these changes against develop, in one sentence a person understands.

## 01:48Z
- The formatting check of CI is `make fmt` (gofumpt, then goimports with -local), not gofmt, and it must leave no diff: run it before every hash you name.

## 01:56Z
7eb1d07a, the rules review. G73 is done. The review of the behaviour is still going, its points follow; begin with these:
G77. One rule for "is this row still needed". dropping/dropping.go:155-201 (`isDropped`, `isNamed`, `isHere`) answers what deps/reactions.go:125-169 (`isUnneeded`, `countRunning`) answers, and deps steps aside for marked rows (:145-147). The rule goes to `keeping`, beside `IsWanted`; both call it. If the two answers must differ for a marked row, that is an input with a name, not a second rule. What was dropped gets no treatment of its own beyond the mark.
G78. domain/runtime/step/naming (yield.go, regain.go, settle.go) folds into domain/runtime/step, where every other step type is.
G79. Interfaces that grew again: runtime.go:58 embeds `naming.Naming`; lifecycle/runtime.go:27 embeds `dropping.Names` (hand it to `lifecycle.New` by itself, as `library` is); deps/runtime.go:39 `AwaitUninstalled`; shelf.go:33 embeds `Names`; userpath/editor.go:24 `Drop`. New needs get a small interface of their own at who uses them.
G80. userpath/editor.go:11-13 and deps/orphan_test.go:22-23: old comments on changed code go (the first is wrong now as well). One parameter a line: orphan_test.go:24, dropping/look_test.go:174, yielding/moving_test.go:31, :35-37, noted_folders_test.go:68, :73-77, yielding_test.go:175, :209, :213-224. Four levels: yielding_test.go:192, shelf/names_test.go:187.

## 01:58Z
7eb1d07a, the review of the behaviour. Core killed at each step: nothing is lost. G81 holds the join, the others go with it (L = lifecycle/internal):
G81. A bare name that is dropped marks every version of the library: `Mark` (L/dropping/dropping.go:49-70) goes by `Means`, and an empty selector means any ref. P declares `lib`, `lib@v1` is installed by hand beside it, P's new version drops `lib`: both rows go. develop lets go only of the one row the bare name resolves to. Mark only the row `ResolveCatalogued` gives for each lost name; the same when a bare declaration changes to a selector. Test with a real Core.
G82. Two updates at once that drop the same library: B takes over its command, succeeds, then A fails and its restore takes the command from B, whose update was reported as good. Don't add bookkeeping for it: an update that drops a library waits while another one that drops it is under way, by the turns that exist. If they can't carry it, say why.
G83. dropping.go:136: the mark is only cleared when the names came back. Else the row stays marked and the look tries again with those who took them; for a row that is needed it must not come to `SettleNames`, which deletes what couldn't be given back.
G84. A failed update takes away what it installed only for itself: with a changed selector `lib@v2` stays installed for good today (L/deps/sync.go:72), and added dependencies do on develop as well. The one rule of G77 answers whether anything needs it; one the person installed, or that was there before, stays.
G85. The look can spin: a busy family arms it again (look.go:76) while a second marked row whose uninstall keeps failing frees a turn on each pass (L/removal/retiring.go:179-184), which wakes the runner. A pass that changed nothing arms nothing; the next real change does.
G86. A doubt to settle by looking: yielding/moving.go:19 copies only regular files when a rename crosses volumes. Where do the command links and macOS app bundles lie against Quiver's home, and can they be on two volumes? If they can, mend it; if not, one line in STATUS why.
With G77 the marks and the rule get smaller; prefer taking code out over adding a case. FINISHED with the full tests on the last commit.

## 02:30Z
From the reading of b4e8effe and 0c75ca33: G77 to G80 are mended. Three small ones:
G87. internal/app/repositories/lifecycle/ has 16 source files, 15 is the most. names.go holds only `type Names = dropping.Names`: delete it, `lifecycle.New` takes `names dropping.Names`; AGENTS.md:316 names the file too.
G88. internal/domain/runtime/step/names.go holds two types and is named after neither: yield_step.go and regain_step.go.
G89. internal/app/repositories/lifecycle/internal/deps/sync_test.go:229: `func(a *mocks.MockArrow, rt *mocks.MockRuntime)`: one parameter a line.
The reading of G81 to G86 goes on; do these three without waiting, they touch no behaviour.

## 02:32Z
Behaviour of 0c75ca33: G81, G82, G83, G85, G86 hold for what they say. Two are left:
G90 (blocks the join). A failed update from the bare `lib` to `lib@v2` leaves v2 installed and owning the command. P 1.0 declares bare `lib`, installed is `lib@v1` with the command `tool`; P 1.1 declares `lib@v2`. Mark marks v1, which yields `tool`. deps/sync.go, bring(lib@v2), calls Mark([lib@v2], current): `current` names bare `lib`, Target.Needs matches every version for a bare name, so v2 is skipped and not marked. The step of P fails: Restore takes v2 out of the takers for the same reason, `makeFree` finds `tool` held by nobody it may ask, answers `false, nil`, and MarkNeeded(v1) ends the mark. The look never comes back to it. The retry makes it worse: bare `lib` is by then the row installed last, v2, so v1 is never marked and stays for good.
Right: a bare name means the one row it stood for before the update, in all three places: what Mark keeps, who Restore takes from, and the "is it named" of keeping.IsNeeded. One resolution, made once at the stage and handed on, not three. And a regain that finds the name with somebody who isn't among the takers says so and keeps the mark.
Test against a whole Core: bare to selector, the update's step fails: `tool` runs v1, v2 is gone; then the retry succeeds: `tool` runs v2, v1 is gone. The same the other way round, from a selector to bare. A restart between the failure and the look.
G91. A second update that drops the same library waits for the first with its job already at `installing`: it can't be cancelled (ErrDownloadAlreadyInstalling) and its arrow can't be uninstalled, for as long as the steps of the first run. A job that has to wait for the rows it drops waits like one whose family is busy (G29): `queued`, keeps its place, can be cancelled, moved and paused, and the jobs behind it go on. Use that gate, no second one.
Say in STATUS, one sentence each: a failed update uninstalls the dependencies it brought (develop keeps them); an update fails when a name can't be given back; what G86 found.
With G87 to G89 these are the last points known. After them the whole round, then `CHECKED <hash>`.

## 03:01Z
G92. Which extensions go with a parent that is removed from the library (usecases/internal/rowremoval, ExtensionsOf by the kept link): an extension that was once installed goes, one that was only added stays, and a client can't tell them apart, because `parent` is sent only while installed. One rule that both sides can read from `extends`:
- The last version of the parent in the library is removed: every row that extends it goes along, linked or not.
- Another version of the parent stays in the library: no row that isn't installed goes; its link to the removed version goes.
- Installed ones refuse the removal, as now.
`parent` in the answers stays as it is. Say it in docs/spec where the removal stands. Tests: only added; installed once; two versions of the parent; an extension with two versions of its own; one that is needed by another arrow refuses, as now.

## 03:44Z
0bde1c23, the rules (the behaviour is being read, its answer follows). G77 to G80 and G87 to G89 are done. Paths: L = lifecycle/internal.
G93. Three levels that are no guard: engine/wizard/internal/shelf/internal/yielding/yielding.go:146 (`takers`) and :181 (`entriesIn`), shelf/internal/ownership/removal.go:19. Take the inner loops out.
G94. What an update drops is said twice: L/dropping/dropping.go:34-66 (`DroppedBy`, `neededBefore`) and :107-129 (`Mark`). `DroppedBy` also counts rows the person installed, which `Mark` never marks, so an update queues for nothing. One function, both use it.
G95. A bare name still has two meanings: every version in `Target.Needs` and advance/dropping's `keepVersions`, one row in `Target.Meant` (chosen by `Brought`, L/keeping/keeping.go:73-81). G90 asks for one resolution, made once and handed on. Where "every version" is meant on purpose, it has a name of its own and a sentence in usecases.md (:617).
G96. domain/dep_edge.go:44 `Meant` needs its rows in the store's order and nothing says so: let it order them, or take one row.
G97. L/dropping/dropping.go:196 `Return` drops `ErrNameTaken` silently: log it, the mark stays.
G98. L/deps/sync.go:94 gives `domain.Arrow{}` to say "nobody keeps anything": a method of its own.
G99. Names: L/bracket/look.go `Look` holds `MeantBy` and `VersionsOf`, which are no look; `Dropping.VersionsOf` answers only installed rows and shares its name with `models.VersionsOf`; usecases/internal/rowremoval/relatives.go:36 `linked` also holds rows that aren't linked.
A merge of 0bde1c23 with the newest state of the other parts has begun elsewhere; keep the commits from here on small, they are merged after it.

## 03:45Z
9f0fc6f4, the behaviour: G84, G91, G92 hold. G90 has one hole, and one small one beside it.
G100. An update that fails leaves the command with the wrong version (L/dropping/dropping.go:227-229):
 1. a person installs lib@v2, it owns `tool`; 2. P updates and declares lib@v1: v2 yields, v1 has `tool`; v2 stays with `tool` set aside; 3. P updates and declares lib@v2: v1 is marked and yields, `Return` (:186-200) gives v2 its old entry; 4. the step of that update fails; 5. `takers` leaves out everything in `Needs` or `Aside`, v2 as well, so v1 finds `tool` with one that is no taker: ErrTaken; the look tries for ever and never can.
 P is back on v1 and `tool` runs v2. What is left out as "made way" must not have taken a name during this very update. In `Restore`: what the staged version needs and the installed one didn't yields again first, then the rows of `Needs` get their names, then the rest of `Aside`. A test with a whole Core with exactly these steps, and one with a restart between 4 and 5.
G101. An update marks a new dependency Y, Y's install fails, Y stays marked and not installed (L/dropping/look.go:112 returns early). Later R installs Y, it becomes `Brought` (mark_installed.go:48), R's own install fails: Y is taken away, unlike every other dependency of a failed install. The mark of a row that isn't installed ends when the update is put back.
About two jobs for one arrow (G39): the rule is one job for each arrow, asking again gives the same one. The join takes the second job out and keeps the window mended another way; change nothing there.
Then G93 to G99, the round, and `CHECKED <hash>`.

## 03:49Z
STOP. All work ends for tonight. This stands above every note before it.
Start nothing new: no further point, no merge, no test round. End the runs that are going. Commit what is there and push it to your own branch as it is (unfinished work as a commit that says so in its subject), so that nothing is lost with the machine.
Then write STATUS.md: line 1 `STOPPED <hash>`, below it what is done, what is half done and where, what is untested. Push it, stop waiting for notes, and end the session.
