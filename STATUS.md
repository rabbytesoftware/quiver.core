FINISHED 1bd183576427e7b8696b8693064970b30bd4f779
2026-12-24T23:25:22Z

Open questions: none that stop anything. What I'd like looked at is under "Choices" and "Not certain".

Report, last commit 1bd183576427e7b8696b8693064970b30bd4f779. It holds 432e2fdb of claude/atlantis-downloads.

Points (the ones before G26 stand as reported for 229e6b35, apart from what these change):
- G26 done. The cause is the test's. Closing "as in a crash" only closed the HTTP side; that Core went on living in the test process, and its stop step (`sleep 1`) ended by itself. It recorded `ready` before the second Core opened the store. The second Core then had nothing to recover and sent no event, and the test waited for that event until its limit. Nobody in Core waits for anybody. The four tests that crash in the middle of a step had the same gap. Their step now stays until the test is over, and the crashed Core is ended after the test. 48 runs of the four, 12 at a time, passed; before, 12 of 14 parallel starts hung. 1aadf292 is something else: there Core was ended too early, here too late.
- G27, G28, G42 done. New interfaces have at most three methods, embedded ones counted; admission, removal, keeping, parentturn, the graph's links and the gate are structs, and who uses them declares what it needs. JobRunner is back at four. The composites lifecycle.Arrow, Graph and Runtime are as before.
- G29, G36 done. An update, or an install of an extension, whose family is busy stays `queued` and keeps its place; the jobs behind it go on, and it can be cancelled, moved and paused. The runner is woken when the turn is given back (`jobrunner/internal/gate`). Parent and release are chosen again before the install. Tested with a held update, an install, an update and an unrelated job, cancelled, paused, and over a restart, in the unit tests and against a whole Core (the pause only in the unit tests).
- G30, G37 done. Removing a parent is refused at once with `state_violation`, and `namespaces` names the extension or the other version that is busy. Jobs that only wait or download are cancelled.
- G31, G41 done. An adoption asks nobody. The second check, familylinks and the nil branches are gone; the arrow repository gets `ParentOf` from the graph's links, which are built first.
- G32 done. A name in a shell default is no reason for `missing_variable`. A port named there still counts as used, and for an extension the name still has to be plain.
- G33, G35, G38, G39, G40 done. `manifold.NewerReleases` leaves out what is known to be older. An install looks at the newest releases each time. A refused plan puts the link back and hasn't moved the row. An update asked for while an install concludes gets a job of its own behind it.
- G34 done: place, mark, queue.
- G43 done. An adoption with a commit that differs from the row, or on a new row, stamps `InstalledAt`, and the size is measured again. The same version again changes nothing.
- G45 done. What the queue couldn't take has a time of its own. A family that becomes free doesn't bring it forward; only its timer and a change of the queue do. Tested with an end that can't be written for good, counting the tries.
- G46 done. A dependency is resolved at the identity its edge declares (`DependencyEdge.Identity()`). Tested with a default version that isn't judged, and with a cycle in the right one.
- G47 done. A removal asks all it needs first and withdraws jobs only then.
- G48 done. An arrow found with a job is marked as wanted also when the client has left.
- G49 done. An adoption that moves a row to another version stamps `InstalledAt`, also without a commit. The docs say it.
- G50 done, the style items too.
- G51 done. The job that downloads, or the paused one, is always first; one that is taken past others moves there. A family that becomes free doesn't put a running download back. "Download now" on a job that has to wait puts it behind the one that downloads or is paused, and ends no pause.
- G52 done. Pause and resume take only the first job again. `requeueReplaced` stays, because a download whose family became busy still needs it. Tested with a pause while another waits, a family that becomes free, and a resume by the same id, also over a restart.
- G53 done. Only what belongs to the version that goes holds up its uninstall. Tested with two versions, with and without extensions.
- G54 done. A removal that waits goes before the jobs of the family.
- G55 done. The link of an extension and the job that installs it move to another parent in one step, under the lock that hands out turns (`ParentTurn.Join`). An uninstall of the former parent that waits goes on.
- G56 done. An uninstall is registered once and counts from then on, waiting or not. A second one of the same arrow is refused at once, with the uninstall as the reason and not the job both are in the way of.
- G57 done. `Choose` leaves out a parent whose uninstall has or waits for the turn, and the link can't be written to one. When it begins to leave between the choice and the link, the extension chooses again. Tested with the uninstall before, between and after the choice.
- G58 done. The uninstall takes its place before it cancels the family's jobs. The test asks for the turn at the moment the job in its way is cancelled.
- G59 done. The three places have edges whose declared version isn't the default one; each test fails without `Identity()`.
- G60 done.
- G61 done. `JobMover` and `MovableQueue` stand alone, and `Lifecycle` and `Queue` are without them. `lifecycle.New` also gives the function that says whether a job's family is free, which `NewJobMover` takes. `noParentOf` has its file and test; the signatures are one parameter a line.

The merge, conflict by conflict:
- jobrunner/ledger.go: the downloads' `due` and `pauses` for each entry. From mine only a flag that somebody called from outside (`call`), which `Wake` sets and a turn given back doesn't; it is for entries that are awaited. `hurry` is gone, so a change of the queue doesn't try a failed write earlier any more. `isRefusal` keeps the exception for a conclusion that is put off. My test for G45 calls five times and sees one try.
- jobrunner/recovery.go: the downloads' `conclude`, ending in `finishWell`. More than asked: a job whose step lives, or about which that can't be found out, keeps the turn of its family until it is concluded. Otherwise another job of the family could begin while the step still writes. Test: a step that lives is asked about once for each call and not at all for other wakes; without both protections it is asked 21 times instead of once.
- jobrunner/jobrunner.go: both; which download runs is read before the queue.
- lifecycle.go: both. The dependencies and the updater get `turned`. open_jobs.go reads `LastJobReturn`.
- deps/reactions.go: the downloads' errors and `TakeNeeds`, with my rule about who is wanted. The uninstall of a dependency nobody needs begins at once when its family is free and says how that went; when it waits, the need stays on the row. "Which extensions need it can't be read" is an error now where it was a yes, so the need stays on the row; the dependency stays either way.
- deps/install.go, install_planner.go, install_place.go: both. What an extension needs must also have ended (`RequireEnded`).
- arrow/advance: the downloads' reading of a target, then my check whether the parent accepts it.
- runtime/assembler: the downloads' order in place of the options; the names left as written are in `domainRuntime.ResolvedExecution`.
- usecases, removing a row: the downloads' rules moved to `rowremoval` and hold for the extensions too: what their last run left is settled first, and a program that is left refuses the whole removal. An arrow nobody can read can still be removed.
- wizard, run step: both.
- tests/kit and the crash tests: the downloads' version, which kills a real Core. A crashed Core in the test process is still ended after its test.
- Tests: no test name of either part is gone that the other part hadn't replaced itself, except one of mine about waiting uninstalls, which G56 changed. Adapted: an arrow is `absent` instead of `ready` in one row of TestArrowRemove_WhatIsStillToBeWritten_IsSettledFirst, because an installed arrow can't be removed; one row of TestIsWanted; the awaited entry in TestLedger_AnUnrelatedWake_LeavesAnEntryItsOwnTime is asked after a call.

Faults found on the way, fixed:
- After an adoption, an extension that already didn't fit would have held back every update of the parent. Only one that fits now and would stop fitting does.
- TestShared_WhatWasInstalledMeanwhile_IsNotWaitedFor failed once: it took for granted that one job installs before the next one downloads. Both begin at the same time, and the test takes them in either order now.
- A download that ended while the runner was deciding could be fetched a second time: seen once in 144 runs under load when its family had become busy, and found by a reader for one that failed. The runner notes which download runs before it reads the queue, and passes over that one. Two tests hold the runner at exactly these moments; without the fix each fails 30 times of 30.
- "Download now" on a waiting job was forgotten when its family became free during a pause.
- Who has the turn was named outside the lock while the link moves; a copy is made inside now, with a test for the race detector.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference; asyncapi valid.
- go test ./...: 326 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 158 pass. tests/integration with -race: all 24 pass.
- The CI job's tests in `golang:1.26-alpine`, as root, with -race, four packages at a time in place of one: 326 pass, and only the same two IPv6 tests fail. tests/integration wasn't run in that image.
- The tests of the job runner, 12 processes at a time with 4 rounds each, twice: all pass.
- One reader that wrote nothing went through the merge and found six things (a program left by an extension, the turn named outside the lock, two long files, two gaps in the docs, a turn given back too early). They are fixed in 3ef303bc, which that reader has read too. The last commit after it, three sentences in the docs and the layout of a mock, only I have read.

Choices:
- A waiting job says `queued`; the API has no stage `waiting`, and I added none.
- A download whose family becomes busy goes on to its end and waits then, with its files kept.
- A job without files installs during a pause, unless it had to wait for its family before; then it waits for the end of the pause.
- "Download now" on a waiting job while nothing downloads and nothing is paused puts it first, until the next one begins to download.
- Jobs of all versions of an arrow still go one after another.
- An uninstall of an extension itself, while its own job installs, is answered with `download_already_installing`.
- An arrow without extensions can be uninstalled while another version of it updates.
- A second request to uninstall the same parent is refused while the first one runs; before, it waited.
- A new row adopted without a commit (seeded, or from a collection) doesn't get `InstalledAt`. Neither does an adoption of the very version the row already names, also when nothing was ever installed from that row.

Not certain:
- A dependency an update dropped stays installed when Core stops while its uninstall waits for its family; nothing on a row remembers it. After an uninstall that is remembered.
- A write that fails for good keeps the family of its job waiting only when it isn't known whether a step lives; otherwise the turn is given back.
- Four functions of the downloads part have one level of nesting more than the rules allow (bind/internal/eraser, runtime/internal/reactions.go, cli/commands/runtime/output.go, a test of the wizard's processes). I left them as they are.
- In single quotes and behind a backslash a dependency's name shows as `${QUIVER_TEXT_n}`; in a second shell inside double quotes it is an error.
- Folders that had more than 15 files before still have: api/v0/dto, app/models, domain, ruleset/arrow, tests/kit.
- Nothing was run on Windows or macOS, only vet.
