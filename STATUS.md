FINISHED 1e1444f8542ffb614fcfe2caf1884fe26e8becf7
2026-12-25T00:44:09Z

Open questions: none that stop anything. What I'd like looked at is under "Choices" and "Not certain".

Report, last commit 1e1444f8542ffb614fcfe2caf1884fe26e8becf7. It holds 432e2fdb of claude/atlantis-downloads.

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
- G62 done, as G69 changed it. After a start Core looks once (`lifecycle/internal/cleanup`), at the first moment when no job is `installing` and no manifest is still to be put back.
- G63 done: bracket/advancer_test.go, graph.go (`childrenOf`), variable_refs.go, and the comments on the interface methods of the two discovery files. The four functions with a level too many are all the downloads part's, and I left them: `Erase` in bind/internal/eraser, `openPrintout` in runtime/internal/reactions.go, `textWriter` in cli/commands/runtime/output.go, and `neverOutOfPatience` in a test of the wizard's processes.
- G64: see "For who joins 030ee638" below.
- G65 done. A settling that wrote a row counts as a call in the same `goOn`, whoever did the settling: `ResumeRecovery` says whether one did. A write counts also when more is left to do for the row. Tested for a first write after a start that fails, and for a call that comes before the late end is written.
- G66, G67 done together. An uninstall has no list of extensions any more. The parent of a job is read under the lock that hands out turns, and it alone says whom the job belongs to. Before each job is cancelled, the link is read again. The extensions are asked before the parent now. Tests: a move before the uninstall has its place, and one after the family was read; and that the parent is read under the lock.
- G68 done. The order of a search is `usecases/internal/ranking`, and its reasons are in usecases.md. usage_test.go too.
- G69 done. An update marks every dependency it drops on its own row (`Dropped`), all of them before it lets the first one go, and the look takes marked rows only. A mark that can't be written fails the update. The mark ends when the manifest of an arrow that is added, advanced or staged names the dependency for this system, when `LetGo` finds that something needs it (another arrow or an extension), when a person adds, installs or adopts it, and with its uninstall. The other checks of `LetGo` are as they were, also the second look in its turn.
  - A stop of Core in between: before the mark, the manifest that was installed is put back, and it names the dependency still. `PendingDepSync` stays until `BeginUpdate`. After the mark, the next start finds it. If the update is undone, the manifest that is put back ends the mark.
  - Tests over a restart: an arrow that a failed install left and one that runs, neither with the flag nor with a parent in the library any more, are as before after the start and after another install later; the dropped one goes. With the rule from before, that test fails. One that is named again and one that a person added again stay.
  - "Installed by hand without the flag" is made in the test by a failed install and by removing the arrow that named it, because no way through the API leaves such a row any more. The row is the same: installed, without `UserInstalled`, named by nobody.
  - A dependency a person installed by hand, on develop: installing it sets `UserInstalled`, so it stays when an update drops it. One that a person only started: develop stops it and uninstalls it once it has stopped; one that is ready is uninstalled at once. Both are kept like that. In the last stable release installing didn't set the flag, so an arrow installed by hand there goes when an update drops it, on develop and here.
- G70 done. `ParentTurn.WithdrawFrom` reads the link and holds the extension still under the lock of the turns; `Join` and `Return` wait on a channel until the job is cancelled. The second place that cancels jobs, while the extensions are being removed, had the same gap and goes through it too. The tests stop exactly between the two.
- G71 done. `LetGo` is in `lifecycle/internal/dropping`, and taking a dependency away in `lifecycle/internal/retirement`. `Deps` has 18 methods. `lifecycle.New` takes a `Library` (list, and the two marks) beside `Arrow`, which embeds nothing of the look any more.
- G72 done.

For who joins 030ee638 (one turn for each job):
- jobrunner/ledger.go. There, an entry without a pause is ready at every wake, and `endPause` deletes the pause when it is over. Mine tells an awaited entry from a held one by whether it has a time (`isNext`). With `paused` a held entry whose pause is over looks like an awaited one, so it needs a mark of its own (a set of awaited ids, written by `await`, deleted by `forget`). Otherwise either a held entry waits for a call that never comes, or an awaited one is asked at every wake and two ledgers spin. `call`, set by `Wake` and by a settling, stays.
- `jobrunner.New` has `families` and `settleRows` with two answers here, and `after` there. My tests in ledger_test.go build a ledger and a runner without `after`.
- lifecycle.go: `turned.inTurn` in place of `whileNothingBegins`. The uninstall of a parent cancels jobs while it has its place in the family's queue (`removal/turn_taking.go`), so it waits for the turn of a job there. A job takes its own turn while it has its family's. That is one order only as long as nobody asks for a family's turn inside a job's turn; nobody does today.
- A refusal of `inTurn` is the client's context there. Mine runs without the client, so it waits until the begin is over.
- settle: an outcome that is `ErrInterrupted` isn't published there, so the job keeps its family's turn until the runner stops. That is right at a shutdown. The look of G62 also waits then, because Core's own job stays `installing` for the next start.
- recovery.go keeps the family's turn while a step lives (`turns`). It isn't touched by a turn for each job, but both must be given back.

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
- Two tests of a dependency that waits for its family let the wait begin only by chance. They wait behind a job now.
- A dependency could have been let go by the table of dependencies alone, also when a write to that table had failed. The manifests on the rows are asked too.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference; the asyncapi file hasn't changed since it was validated.
- go test ./...: 331 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 164 pass. tests/integration with -race: all 24 pass.
- The CI job in `golang:1.26-alpine` ran last on 3afe0cec (328 pass, only the two IPv6 tests fail), not again on this commit.
- One reader who wrote nothing read the change. Two small points were right and are fixed: a row that is gone but still listed held up the arrow that names it, and one case of a test couldn't tell a failure from a success. Two more are under "Not certain".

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
- A row that is only in the library, not installed, counts as needing what it names, as on develop. So a dependency that is dropped while such a row names it loses its mark, and stays when that row is removed later.
- An update that asks for another selector of the same dependency (`lib@v1.*`, then `lib@v2.*`) drops nothing in the sense of `RemovedDeps`, as on develop. The old row stays installed and isn't marked.
- An update lets go of what it dropped before its own steps run, as on develop. If they fail then, the old manifest is back and the dependency may be gone; the next install or update brings it. With the mark it could wait until the update has succeeded. I'd do that, but it changes what develop does, so I left it.
- A write that fails for good keeps the family of its job waiting only when it isn't known whether a step lives; otherwise the turn is given back.
- In single quotes and behind a backslash a dependency's name shows as `${QUIVER_TEXT_n}`; in a second shell inside double quotes it is an error.
- Folders that had more than 15 files before still have: api/v0/dto, app/models, domain, ruleset/arrow, tests/kit.
- Nothing was run on Windows or macOS, only vet.
