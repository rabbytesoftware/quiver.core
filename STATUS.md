STOPPED e7c16644aae2b76e57abd11db9974a7f48e636c8
2026-12-26T01:58:14Z

Report, code only.

Stopped at the note of 01:57Z. Everything is committed and pushed, every program that was started is ended. Nothing is half done. Not begun: point 4 (long files, full folders).

Open questions: none.

Done
- claude/atlantis-corejoin-switch c0d71893 is merged into claude/atlantis-corejoin-ext as 41b122e7, without a conflict. Six files were changed on both sides; both changes are in each.
- `go vet` for Windows with the integration tag failed at 0b20e8b5 already: three tests of `extensions` made named pipes by themselves. They use `kit.Pipes` now, which skips on Windows (cdb87596).
- A second reader read 9e9537ba..41b122e7. It found no lost refusal and no deadlock. Mended since:
  - A switch that waits for its open app is `installing` for as long as the app is open, and `dropping.Look` waited until nothing is. So nothing any other update dropped went away until then. Beside such a switch the look lets go now what doesn't concern it (`dropping/beside.go`); names are given back only by the whole look afterwards. A whole-Core test in tests/integration/switching/waiting_test.go fails without it.
  - A switch that waited for a running look couldn't be cancelled for that long. It can now (`stepping.go`).
  - usecases.md §8.1 and §8.2, http-api.md and AGENTS.md say who waits for a waiting switch, that a switch asks for the fit of extensions, and that the links follow.

Checks on e7c16644
- `make fmt` (gofumpt, goimports): no difference. `go build`, `go vet` for linux, Windows and macOS, each with and without the integration tag: clean. golangci-lint 2.12.1 `run ./...`: 0. gosec with the exclusions of the Makefile: 0 in 1728 files. swagger: no difference. AsyncAPI: valid.
- `go test -race ./...`, Go 1.26.2, as a normal user: 359 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered: no IPv6 here. 344 of the results came from the test cache: they ran with -race on 41b122e7 minutes before, and nothing they are built from has changed since.
- tests/integration with -race, all 26 packages, none from the cache: passed. startable, stopping, stress, switching and versioning are among them, and `extensions` with its new tests.

Coverage on e7c16644: 97.1 % in all, the limit is 90. No test had to be added
- In the image itself, `golang:1.26-alpine` (go1.26.12), as root, with the packages and flags of ci.yml: `-race -p 1 -parallel 1 -buildvcs=false -covermode=atomic`, without `/mocks/`. The packages were split over two containers and the two profiles joined; each package only counts its own code, so the number is the same as of one run.
- 359 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered: no IPv6 here. Its lines count with what its other tests reach.

Not run, not certain
- Nothing ran on Windows or macOS, there is only vet for them.
- The integration packages ran two at a time, where the Makefile runs them one by one.
- The reader didn't read everything: not the runtime, arrow and downloadqueue repositories beyond what the lifecycle calls, nor the API, the CLI and the engines.
- While a switch waits for its app, a row it doesn't concern gets its commands back only after the switch is recorded, if they were held by something that went meanwhile. usecases.md says so.

Point 4 (long files, full folders) waits, as noted.

# Report of the session before, second

STOPPED 0b20e8b5e7b2051f7736b245ac65c0981613bc5a
2026-12-25T23:23:21Z

Report, code only. The merge of claude/atlantis-ext-lifecycle on claude/atlantis-corejoin-ext goes on from 86b5b249.

Stopped at the note of 23:21Z. Everything is committed and pushed, the hash is 0b20e8b5e7b2051f7736b245ac65c0981613bc5a. It builds. Every program that was started is ended.

Half done
- Point 4: nothing of it is changed yet, only counted. Folders this merge took over 15 source files: `lifecycle/internal/bracket` 18, `lifecycle/internal/mocks` 20, `repositories/runtime` 16. Files it took over 500 lines: `arrow/internal/store/selector.go` 504; tests `parentturn_test.go` 505, `rowremoval_test.go` 515, `ledger_test.go` 524, `planner_extension_test.go` 607; `deps/reactions_test.go` 719 was over before and grew. For `bracket` I would move staging, what an update drops and what stood before it into `bracket/internal/staging`, which leaves 15.

Not begun
- Point 5: LEAD.md names no new hash of the lower level.
- The separate review after point 3, and the full round of checks.

Checks, and what they were run on
- `go test ./...` in full before the tests were finished (7fbd5913): one failure in `repositories`, mended in 3d8e4df6, and TestIsListenedOn and TestIsAnswered, which need IPv6. Since then only the packages that changed were run, all passed. The last full run is therefore older than the last commits.
- `golangci-lint run ./...` at 6ba6c118: 2 findings, both mended in d455ba7e; not run again since.
- tests/integration with -race: begun at 3d8e4df6, ended by the stop, so NOT passed as a whole. Packages that had passed: advance, collections, concurrency, console, crash, deps, downloads, edge, extensions, failures, fletcher, guards, integrity, killed, lifecycle, oracle, output, preinstalled, reliability, search, selfupdate. `startable`, `stopping`, `stress`, `switching` and `versioning` have no result. No failure was seen. The tests of `extensions` that are new since then passed without -race.
- `go test -race -count 6` of parentturn, jobrunner and retarget passed once; a second round was ended by the stop.
- Not run: `go vet` with GOOS=windows and GOOS=darwin, gosec, `make fmt` over everything, `make build-docs` as a whole (docs/swagger was generated with swag, the AsyncAPI check wasn't run).

State
- Point 1 is done: no file has conflict marks, docs/swagger is generated anew. The checks are above.
- Point 2 is done: 2b1ac981 is merged (8d775c10).
- G102: the merge gives `DepSyncInfo.RemovedDeps` readers, so it stays: `deps/changes.go` (`changeOf`, what an earlier update that isn't settled touched), `deps/reactions.go` (`retireNeeds`, what an uninstall looks at), `runtime/internal/commands/internal/row/pending.go` (`TouchedByUpdate`) and `settle/restoring.go` (`Unkept`).
- G103 is done: what both versions need, also through others, keeps its names; test with a library shared through another dependency.
- G104 is done: `bracket.Standing`; the log text is put right.
- G105 is done: a row that was never installed gives up what it placed, with tests over the real shelf for a row without a work folder and with half of one. Not as in the steps given: an `expose` entry that is refused fails its step and never the run (`runner/run.go`, `docs/spec/wizard.md`), so lib@v2 does count as installed there, and the whole-Core test of exactly these steps passed before the change too. What reaches the hole is a run that is cancelled or cut off between the exposing and the end. Both whole-Core tests are in `tests/integration/extensions/half_exposed_test.go`.
- G106 is done: the rows set aside may take their names from the replaced version too, with a test.
- 256b77e1, 1: `RequireEnded` with `ErrProgramLeft` is asked in `rowremoval_test.go` (`TestRowRemoval_AProgramThatIsLeftKeepsTheWholeFamily`), for the arrow and for an extension. 2: done, beside `synced_test.go`. The other names that are gone were compared with both parents and the base: what the switch side or the extensions renamed or dropped themselves is left out; of the rest each has its successor, or tests code that is gone by Q1 to Q3.
- Point 3 is done.
  - The links follow: `graph.Links.RenameLinked` moves both ends in one transaction, after the new row is written and before the old one goes (`retarget/internal/moving`), also for a row nothing is installed from and for a rename that was cut off. Whole-Core tests: `tests/integration/extensions/switched_test.go`.
  - The fit: `retarget/internal/admission` asks at the request and again at the job's turn whether the arrow an extension extends accepts the version (`arrow.RequireAccepted`, the check an update has), and whether an extension of the arrow would be stranded (`admission.Stranding`).
  - The turn: a switch has the turn of its family and shares the one of a dropped name; it keeps it until it is recorded, while it waits for an open app and after a restart too. So extensions of an arrow whose switch waits for its app wait in the queue as well.
  - What a switch retires is marked before anything is installed for it. A switch doesn't stage: the row gets the new manifest with `Retarget`.

Not certain
- A row that gets its names back may take them from the replaced version (G106, and what is needed before that). When the version before the update held such a name rightly already, from an earlier update, the failed update takes it from that one. Nothing records which names a version held before an update.

Decided
- Q1: the mark on the dependency's row is the one owner. `Retire`, `RetireLeft`, settle/retire*.go, `unneeded.go` and `LeftDeps` are gone. `KeptDeps` is asked by `keeping.IsNeeded`. A switch marks what is in `Retired` before its steps, and what gives way gives its names away as in an update; a switch that fails gives them back.
- Q2: who needs a version, for a person, is in `keeping` too (`Dependents`), beside `IsNeeded`.
- Q3: `internal/answer` decides whether the job there is answers a request. When the steps of that job are over, the request waits until the job runner has recorded its end (`AwaitEnd`) and then makes its own. When that can't be written at the moment, it is refused with state_violation and the words of `waitingFor`.
- Removing a row is `lifecycle/internal/rowremoval`, reached by `lifecycle.Remove`; the use case only hands it on.

# Report of the session before

STOPPED 86b5b249b85ff4444194c40947bef37dcbf9f82c
2026-12-25T03:53:06Z

That hash is the unfinished merge on claude/atlantis-corejoin-ext: it doesn't build. The last whole hash of each level is below. All runs are ended, nothing waits.

Done
- claude/atlantis-up-usage 9a1dc227 (bf128839 in it), claude/atlantis-up-internet 9fa3c361, claude/atlantis-corejoin c10de097 (50e8a28e), claude/atlantis-corejoin-switch 9e9537ba (4a5e20d3). All pushed.
- On each of the four: make fmt (no difference), vet for linux with and without the integration tag, the whole lint (0) and gosec (0). Tests: internal/app and tests/kit on the first three (62, 67 and, with the wizard, 120 packages passed); internal, cmd and tests/contractexample on 9e9537ba, 331 packages passed, engine/netbridge failed for want of IPv6.

Untested
- No full round was finished on these four hashes. Of 9a1dc227 build, make fmt, vet for the three systems, build-docs, the whole lint and gosec passed; its tests, race, integration and coverage were ended.
- On 9e9537ba: no race, no integration, no coverage, no vet for Windows and macOS, no build-docs. The integration suites that matter for what came last are selfupdate, killed, switching, downloads and crash.
- On 9fa3c361 no vet for Windows and macOS, on c10de097 it is clean; race, integration and coverage on neither.
- The last hashes with a full round are 6b7392ab (switching) and 0d8531c9 (corejoin). Nothing ran on Windows or macOS here.

Half done: claude/atlantis-corejoin-ext 86b5b249, 0bde1c23 merged into 9e9537ba, both are its parents
- Settled, builds, tests passed: internal/engine (netbridge fails for want of IPv6 only), internal/domain, app/repositories/runtime, app/repositories/discovery. The columns of the extensions are in vault/internal/index.
- Settled, not all green: app/repositories/arrow. TestAdd_ANewRowStartsWithTheStarsKnown/adopted has to expect the InstalledAt an adoption stamps now. TestRetarget_DecidesEveryFieldOfARow has to name Extends and Extensions (new version), Dropped and Brought (carried over). arrow/keepfolder only waits for usecases/mocks to build.
- Settled, never compiled or tested: app/repositories/downloadqueue (one job for each arrow, `Open` and `IsBehindAnother` are gone; its tests from the extensions that expect a second job have to go or change), app/repositories/usage.go, api/v0/dto. app/errors and app/models were built, but not tested.
- Decided there: the arrow store stays the one source for advance, so the small interfaces of the extensions beside it are gone; a new release is looked for that fits before the door is entered; Retarget carries Dropped and Brought over; a row that was switched ends the marks of what it names; DepDiff has full names, its `Lost` and `Gained` are `Removed` and `Added`; FromCache is gone, because putting a manifest claims no folder any more; a stop by what a run recorded leaves names as written for an extension too, with a test.
- 70 files still have conflict marks: app/repositories/lifecycle (44), graph (3), container.go and its test, app/usecases (7), the runtime handlers and their test, docs/spec (8), AGENTS.md, docs/swagger (3, to be generated anew).
- Left over from the extensions, to be moved into installation/ or deleted: lifecycle/internal/deps/install.go, install_planner_test.go, install_test.go, needs_test.go, orphan_test.go, and brackets.go in internal/kin and in internal/installation.
- Your answers Q1 (the mark is the one owner; Retire, RetireLeft, settle/retire*.go and LeftDeps go), Q2 and the four rules of Q3 aren't carried out in lifecycle yet. Q3 is only in the queue's command. The rows a switch retires aren't marked yet.
- Not begun: the links of an extension that follow a switched name with the test on a whole Core, the turn a dropped name and a switch share, the turn and the fit check of a parent that is switched, 9f0fc6f4 and what follows it, the split of files that are too long, the last review.

Report, code only.

Join: output at baaa8037, 54107521, on claude/atlantis-corejoin
Merged on ffc822eb without a conflict; netbridge.md says 1.25 seconds. The output's next state (85, 86) comes on top before a hash is named for the pull request.

Checks on 54107521
- gofmt, build, vet for the three systems and the integration tag, golangci-lint from 62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 286 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered: no IPv6 here.
- go test -race on transcript, wizard and the runtime repository: 72 packages passed. tests/integration with -race: 23 passed.
- The flood tests of the recording with -race, three at a time for 60 seconds: 172 runs, 0 failed.
- test-coverage in golang:1.26-alpine itself, as root, with the flags of ci.yml, the packages split over two containers: 286 passed, the same one failed; 97.0 % in all.
- Not run on macOS or Windows.

Join: downloads, on claude/atlantis-corejoin-downloads
432e2fdb merged on 2b022e23 as f3c684fc, 030ee638 as d0752e75, the output at 6ea4305c (ffc822eb) as 74f003c6; 526aa11d on top.

Decided
- Recovery asks `Living` first, whether anybody of a program lives, and `Successor` only when nobody does: who goes on in its place. `Living` answers only while somebody known is still in the group, `Successor` has the strict check.
- What a run left of an arrow's app is recorded on each way a run can end now: when Core sees the end, and in recovery when it is concluded, failed or cut off; after the catalogue is stamped, before the row leaves its state.
- An update or uninstall that was cut off leaves its arrow `ready` now, as a failed one does. So a missing app is recorded as missing, by the rule of a failed run. Before the join it became "not known", which would offer a start that can't work. `RunInterrupted` is gone; commands.md and runtime.md say the new rule.
- The refusal of a start without an app is in the assembler as the downloads have it, with run orders.
- Shares of a shutdown have one owner, core/shutdown: the runner and the containers only name their parts.
- TestBegin_OneRunIsAssembledAndBegunBeforeTheNext, from the downloads, mixed up its two begins: 43 of 97 stress runs of 20 failed at 432e2fdb, 0 of 69 now.
- No test of either side is lost; two were renamed or folded into tables. A second reader found no fault in the code; the documents it named are corrected.

Checks on d0752e75
- gofmt, build, vet for the three systems and the integration tag, golangci-lint from 62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 306 packages passed, engine/netbridge failed for want of IPv6. go test -race on all 92 packages that changed, lifecycle, runtime and wizard among them: passed. tests/integration with -race: 24 passed, none from the cache.
- test-coverage in golang:1.26-alpine as root: 306 packages passed, the same one failed; 97.1 % in all.

Checks on 526aa11d
- The same static checks: clean. go test ./...: 306 packages passed, engine/netbridge failed for want of IPv6. go test -race on 97 packages and tests/integration (24) passed. test-coverage as above: 97.1 %.

Join: switching, on claude/atlantis-corejoin-switch
0d4b9d51 merged on 526aa11d as 062a4f4a, 46968410 as 42d87223. The downloads at 455d62ae (dcc9cbb0 and the output at eaf96e86) as c61d9cda; a37fccc7 on top.

Decided
- One owner each: how a job whose steps ended is finished is the switching's `conclusion`; whether a step of the last Core still lives is asked before it by the downloads' `leftover`, for a switch under both its names. The question is asked by the runner's own loop and only the conclusion runs beside it, else a switch whose old step still lives would wake the runner again and again.
- The ledger keeps a pause for each job that grows to a minute, also for what runs beside the loop: that such work was begun no longer counts as done.
- The rule about one writer: while the loop owes something for a job, or a conclusion runs beside it, the job is `installing`, which sizer and fetcher never take; what runs beside the loop writes either the end or one postponed entry, and returns. A conclusion of a job that ended meanwhile, by a cancel, writes nothing.
- How a job's run ended is read from `LastJobReturn` everywhere, so an app that was started since hides nothing; the switching read `LastReturn`.
- A run is begun in the turn of its job, and the begin itself isn't cut off with its caller. A cancel that comes before the turn begins nothing.
- A switch whose row nobody can decode is undone and ends as `state_unreadable`; a cancel lets its names go. Before, it would have been asked again for ever with both names held.
- A switch moves nothing while a program that couldn't be ended still lives (`program_left`); it is tried again.
- A removal goes through the switching's one rule about who needs a version, and keeps the downloads' exception for a row nobody can read.
- What an uninstalled arrow needed stays noted until it is really gone, also what an update had left.
- An update keeps the installed manifest until the dependencies are settled too. A detached arrow keeps what an update touched.
- `AppPlaced` goes to the new name with a switch.
- Edges to an arrow that is removed stay, as the downloads have it: who needs it is still known when it is back.
- Runtime repository and commands were over 15 files: `heritage`, `jobend`, `rest` and `commands/needs` are folders of their own. No new folder of a whole layer.
- No test of either side is lost; some moved with their source or were folded into tables. The three tests that nested four levels are flat.

Checks on 42d87223
- gofmt, build, vet for the three systems and the integration tag, build-docs (no difference): clean. golangci-lint from 62dbe360: 4 findings (imports, an unused file); none any more since 838404f9.
- go test ./...: 339 packages passed, engine/netbridge failed for want of IPv6. go test -race on 97 packages: passed. tests/integration with -race: 25 passed. test-coverage in golang:1.26-alpine as root: 339 packages passed, the same one failed; 97.1 % in all.

A second reader read both merges; mended since
- An arrow nobody can decode kept every other arrow from being uninstalled, and dependencies from being taken away. It keeps nothing now: it can't run, only be removed (908e027f).
- A switch whose row nobody can decode was put back on the runner's loop. It is done beside the loop now, as every other end of a switch (c61d9cda, test in a37fccc7).
- A dependency whose install a switch's hold refused only said that it was interrupted; the refusal is named too (e80f8586).
- From the switching itself, small: moves that were taken back ran in reverse, so forgetting the new name gave up its ports and its output before they were moved. They are undone in the order they were made, the state last (9613d3be).
- usecases.md named an option that is gone, and left out that a job ends with its written reason.
- Not mended: a cancel of a switch looks only at its old name when it asks whether nobody can read the row. When only the new name can't be decoded it answers 422. The runner ends such a job by itself first.

Checks on a37fccc7
- Static checks clean, golangci-lint 0 findings. go test ./...: 340 packages passed, engine/netbridge failed for want of IPv6. test-coverage: the same, 97.1 % in all.
- tests/integration with -race: TestSwitch_CoresOwnRow_TheSettingAndTheNextStartAgree failed once after 61 seconds, `interrupted`. By reading, the settling waited its minute for a build that takes over, which a11de9f3 removes. -race on the packages didn't run there, by a mistake in my script; it runs on 5db35b19.

The downloads at a11de9f3
- Merged into claude/atlantis-corejoin-downloads as 15bccfc6 without a conflict (built, not checked in full), and that into the switching as 81b54b48.
- Everything about the handover of Core's own update is gone: settle/handover.go, adoption.go, `Answered`, `IsAdopted`, `IsDecided`, and what the switching's `conclusion` had for them.
- Start: the folders, the edges and `RetireLeft` of the switching, then `RecoverJobs`, the adoption, `StartJobs`. 
- The CLI's `reconnection` asks for the version under the name the arrow has after a switch.
- The points of 00:52Z are done in 56261ffe, with the signatures of the other test functions the join changed.

Checks on 5db35b19
- tests/integration selfupdate, switching and versioning with -race: passed, the switch of Core's own row among them. Static checks and lint clean. -race on 107 packages: passed.
- go test ./...: besides the IPv6 one, jobrunner hung in TestSwitch_ARuntimeThatCannotBeRead_EndsNothing. The test's fault: when the first read failed before the test healed it, the next try waited for a pause that the test never ended. It and two like it wait for that pause now. The rest was stopped for the next state.

The downloads at 43d6819b
- Merged into claude/atlantis-corejoin-downloads as 37f971f6 without a conflict (not checked in full), and that into the switching as ea90e808.
- Start: `RetireLeft`, `promoteRunningBinary`, `RecoverJobs`, one adoption, `StartJobs` without a callback.
- The CLI compares the row with the job's target under the name the arrow has at the end: the new name of a switch that is done, else the name of the job. For Core's own switch that is the job's own name, which is the new one already. Four cases in following_test.go: done, failed, cancelled, Core's own.

Checks on ea90e808
- gofmt, build, vet for the three systems and the integration tag, golangci-lint from 62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 341 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered: no IPv6 here. go test -race on the 109 packages that changed since 526aa11d: passed. tests/integration with -race: 25 passed.
- test-coverage in golang:1.26-alpine as root: 341 packages passed, the same one failed; 97.1 % in all.
- Not run on macOS or Windows.

A second reader read 42d87223..ea90e808: no serious fault, no behaviour lost. After it, in 8ace0a61
- The turn of a job uses internal/core/turn; the copy of it that came with the downloads is gone.
- AGENTS.md names `RetireLeft`; versioning.md says that the CLI also waits when Core stops answering while it reads how the job ended.
- For the downloads, not changed: with the special handling gone, an update of Core whose end was never written ends as `interrupted` at the next start, also when the new build runs. The adoption still sets the row right. By reading; not tried whether the end can be missed before `quiver self-update` shuts Core down.

PR5: ec65c96d, on 8ace0a61
- As ci.yml runs them: `make fmt` (gofumpt and goimports) leaves no diff; golangci-lint 2.12.1 `run ./...` over everything: 0 issues; gosec with the exclusions of the Makefile: 0 issues in 1496 files (7 excluded by path). Build, vet with and without the integration tag, and the tests of the touched packages (app, repositories, vault) pass.
- `app.New` is split into the event stores (`openFacts`, facts.go) and the rest; `repositories.New` opens the catalog, the runtime, the search, the auth and the lifecycle each in a function of its own, one after the other (`inOrder`). A new part is one more of them.
- The slips in the test files are mended, errStore of graph_test.go too, and the depth 4 of selector_test.go.
- 8ace0a61, the commit before it: static checks clean, -race and tests/integration passed; its unit tests failed only for want of IPv6. Its test-coverage still runs.

Misc up, ed8370c1
- claude/atlantis-up-usage 109cbd34 (from 9dec152c), claude/atlantis-up-internet 9a24cd7c (from 62dbe360), claude/atlantis-corejoin 453a0de3 (from eaf96e86). After each: build, vet, the unit tests and golangci-lint `run ./...` clean, only engine/netbridge without IPv6 fails. No internal folder of a whole layer is left in them.
- The search for what nobody named (`ResolveFoundManifest`, never clones) is a second store over the same database with `manifold.Found`, in the split form this part has.
- `keepusage` is `arrow.KeepUsage`; footprint.go reads with os.Lstat, its test has no case for Windows.
- Rows are written in `advance` (`add.go`), with `AppPlaced`; the stars are asked by the version check. `ListRepository` stays the query of the disk usage, not a read of the whole catalog.
- 02:05Z was right: my merge had lost it. A shutdown starts no other version or star check, ends the running ones and waits for them and for the walks within half of its time. Tests on both levels; subscriptions.md says it.
- 2dd27fb1 on top, with the shutdown test at three levels: the hashes of line 1. No behaviour changes. The tests misc put beside named.go and searching.go are in store_test.go, since this part has those questions in packages of their own, with tests of their own.
- What ran on each of them: `make fmt` (gofumpt, goimports) without a change, vet with and without the integration tag, golangci-lint 2.12.1 `run ./...` 0 issues, gosec 0 issues, and the tests of internal/app (with core and netbridge for up-internet, and manifold for corejoin): passed, netbridge fails for want of IPv6.
- crash_test.go: three tests that misc changed are gone in the output's part already, which kills Core in every state instead; they stay gone.

The ledger, by the corrected note of 23:43Z, read at 526aa11d
- The loop starts the sizer or the fetcher only for a job with nothing owed (`ledger.holds`) that nobody carries out; the fetcher only once the sizer is through; recovery writes before either begins. A writer whose entry was postponed returns without another write.
- The gap in fetcher.go, `planAgain`, is mended by the downloads (4bd7b0c2).
- The extensions' ways are checked when they are joined.

Not done or not certain
- Files over 500 lines that came with the downloads (among them recoverer_test.go, drain_test.go, harness_test.go in runtime/internal) aren't split.

Based on 1cb0fd57, the tip of claude/atlantis-startable: 5f628b8e plus one commit that changes two test files.

Startable
- 2f9900e7: `methods` lists execute exactly when `Arrow.Startable` is true; stop is unchanged. Table test with an app placed, not placed, not known, and a plain program with and without. domain.md, http-api.md and usecases.md say so.
- record_app_test.go: 1cb0fd57 had already flattened it; it reaches three levels now. Nothing left to change.
- 6d1889a8: QF1008 in dto/arrow.go is gone.
- f2c9a06e: the integration test reads the detail's methods with and without an app. usecases.md says that a service that isn't startable adds no ports to the consent of the arrow that uses it; that follows from the first point.

Checks (Go 1.26.2, golangci-lint 2.12.1, Linux amd64)
- On f2c9a06e: gofmt, build, vet with the integration tag, golangci-lint --new-from-rev=ef042e40 (0 findings), build-docs (no difference): clean.
- tests/integration with -race: 23 packages passed, with the tests of f2c9a06e.
- On 6d1889a8, from which f2c9a06e differs only in one integration test file and one document: vet for linux, windows and darwin clean; go test ./...: 285 packages passed, 1 failed, engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6; go test -race on app/repositories/runtime/..., app/repositories/arrow and api/v0/dto/...: 28 packages passed.
- A second reader found no fault in the behaviour; its two small points are in f2c9a06e.

Not done or not certain
- internal/placement has four files that only declare a type, and runtime/record_app_fn.go, without a test file. They come from the part as it was finished; not touched.
- macOS and Windows are vetted only, never run.

Windows fixes of the pull requests
- claude/atlantis-pr-misc 1414726d, on 00d95bf3 (#284): .gitattributes with `* text=auto eol=lf` and `*.png binary`.
- claude/atlantis-pr-disk 9dec152c, on 68d318a2 (#285), with pr-misc merged: footprint_test.go says what each system counts, vault.md too.
- claude/atlantis-pr-internet 62dbe360, on b0d0bf46 (#286), with pr-disk merged.
- Merged into claude/atlantis-corejoin as 68f90425, without a conflict.

Why
- With core.autocrlf=true the contract tests failed on Linux as they do on Windows, and so did three tests of tests/releasetags that read a script of a workflow. The rule covers every text file, so both are gone. No file in the repository was stored with CRLF; nothing was renormalized.
- Footprint: the code stays. Skipping the removed file on Windows needs a stat, so an open and a close, for every file, which is not free in a large folder. The test expects 43 bytes in 4 files on Windows and 23 in 3 elsewhere. It lost "IsSkipped" in its name.
- The Windows logs of #284, #285 and #286 show no failure but these two causes.

Checks, each branch in a clone with core.autocrlf=true
- No file with CRLF after the checkout.
- go test ./...: pr-misc 240 packages passed, 0 failed; pr-disk 250 passed, 0 failed; pr-internet 260 passed, 1 failed, engine/netbridge with the two IPv6 tests.
- gofmt, vet for linux, windows and darwin, golangci-lint against the head of the pull request (0 findings), build-docs (no difference): clean on all three.
- Not run: any of it on Windows itself. That 43 in 4 is right there comes from the failed job, not from a run of the new test.
- macOS: #285 and #286 passed. The job of #284 was cancelled after waiting in the queue, not failed, so #284 alone has no macOS result; #285 and #286 are on top of it. Nothing was started again.

Checks on 68f90425
- gofmt, build, vet (linux with and without the integration tag, windows, darwin), golangci-lint --new-from-rev=ef042e40 (0 findings), build-docs (no difference): clean.
- go test ./...: 285 packages passed, 1 failed, engine/netbridge with the two IPv6 tests. go test -race on core/fns/... and methodlist: 5 packages passed.
- tests/integration with -race: 23 packages passed. The merge changes .gitattributes, one document and one unit test file, so Go answered 22 of them, and the unchanged unit packages, from its cache of the runs above.

Join: output at 566e28a3, 2b022e23
On 7d4b9adb, with its mend of the Footprint test on top.

Decided
- Git found no conflict; seven files were changed by both and read for sense.
- recovery_row_test.go had 545 lines after the merge. What an interrupted run left of an app is tested in recovery_test.go now, beside RecoverTransients: 488 and 487 lines. Nothing else was changed by hand.
- A launcher that ended while Core was away: the row is taken up with who goes on. The record of the app isn't touched by it, because only rows that install, update or uninstall change it.

Checks on 2b022e23
- gofmt, build, vet (linux with and without the integration tag, windows, darwin), golangci-lint --new-from-rev=62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 286 packages passed, 1 failed, engine/netbridge with TestIsListenedOn and TestIsAnswered: no IPv6 here.
- go test -race on the packages the merge changed: 13 passed.
- test-coverage in golang:1.26-alpine itself, as root, with the flags of ci.yml, the packages split over two containers: 286 packages passed, the same one failed; 97.0 % in all.
- tests/integration with -race: 23 packages passed, none from the cache.
- TestPrintsALotWithoutALine_KeepsTheEnd didn't fail in these runs. That says little: it ran a few times only.
- Not run on macOS or Windows; no long repeated runs.

Not done or not certain
- internal/engine/wizard/internal/step/run/handler_test.go has 550 lines, from the output part itself. Not touched, because commits on that part still follow.
- The commits for 73 to 78 aren't in it.

On 01d459cd: 7d4b9adb, for the one failure on Windows
- 385dbcff asks each file by os.Lstat, so a file that disappears isn't counted on Windows either. The test expects 23 bytes in 3 files on every system now; withoutTheRemovedFile and the sentence on Windows in docs/spec/vault.md are gone. The import of `runtime` stays: two other tests of the file skip on Windows by it. That these two answers came together was missed in the first merge of output.
- To do with the mends of the runaway Core: os.Lstat and this test on top of 9dec152c, so that the disk usage is the same on both branches.
- Checks on 7d4b9adb: gofmt, build, vet for the three systems and the integration tag, golangci-lint from 62dbe360 (0 findings), build-docs (no difference): clean. go test ./...: 286 packages passed, engine/netbridge failed for want of IPv6; what didn't change came from the cache. core/fns with -race: passed. The coverage job and tests/integration weren't run again; only a test and a document changed.

Join: output at 7c82d6d6, 01d459cd
On b988305b, whose report follows below.

Decided
- tests/integration/killed and its three arrows are those of the output part.
- AGENTS.md names internal/savednumber and internal/placement in the same sentence.
- recovery_row_test.go keeps the tests of both: whose a saved number is, and what is recorded of an arrow's app when a run was cut off. 498 lines.
- Read for sense: a detached row whose number was given anew is now interrupted at a start. It records nothing of the app, because only rows that install, update or uninstall do. runtime/internal has 14 source files.
- The mends of startable on top are unchanged. The four test files without a source are gone with the output part.

Checks on 01d459cd
- gofmt, build, vet (linux with and without the integration tag, windows, darwin), golangci-lint --new-from-rev=62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 286 packages passed, 1 failed, engine/netbridge with TestIsListenedOn and TestIsAnswered: no IPv6 here.
- test-coverage in golang:1.26-alpine itself, as root, with the flags of ci.yml: 286 packages passed, the same one failed; 97.0 % in all. The packages were split over two containers, each with -p 1 -parallel 1. The three tests that failed there before pass.
- tests/integration with -race: 23 packages passed, none from the cache.
- Not run on macOS or Windows; no long repeated runs, as said.

Join: output, b988305b
f7df2052 merged as 080fbbba; b988305b mends a test on top.

What it holds, on top of 62dbe360 (#286): 666 files
- What a run prints is kept, read and followed: engine/transcript, GET /v0/runtime/{ns}/output.
- Programs are followed to their end, taken back after a restart, and don't run before Core has saved their number. A detached arrow's program is never signalled. A starting Core says so.
- Startable: `startable` in the list and the stream, no_app for a start without an app, `methods` by the same rule.
- No commit of the downloads, the switching or the extensions. The download DTOs in it were in #286 already.

Decided
- Git found no conflict; 13 files were changed by both and read against both parents.
- seedRow and seededRow were the same test command: output's seededRow stays.
- runtime/internal had 17 source files and wizard_test.go 545 lines after the merge. app_record.go went into drain_stamp.go and recovery_row.go, ender.go into processes.go, HasApp into has_app.go. 15 files now, and 487 lines.
- Two tests of startable started a program without answering that its number is saved, which output asks for, and failed after 10 seconds. They answer now. A second reader found this; it found no fault in the code itself.
- commands.md: the rows on an interrupted run are about what Core finds when it starts, not about its orderly end.
- From output itself: tests/integration/killed ended Core between the saving of a number and the release of the program, which then rightly never runs. Under load the two tests failed in 15 of 34 runs at f7df2052, 0 of 30 at ef042e40. They wait for what the program prints now: 0 of 42.

Checks on b988305b
- gofmt, build, vet (linux with and without the integration tag, windows, darwin), golangci-lint --new-from-rev=62dbe360 (0 findings), build-docs (no difference): clean.
- go test ./...: 285 packages passed, 1 failed, engine/netbridge with the two IPv6 tests. Unchanged packages came from Go's cache of the runs on 080fbbba.
- go test -race on the changed packages: 98 passed. engine/wizard/internal/runtime/internal/job has only Windows files: vetted, not run.
- tests/integration with -race: 23 packages passed, none from the cache.
- Not run on macOS or Windows.

For the session on claude/atlantis-runaway; nothing of it is changed here
- TestDaemonRace_FirstBoot under load: 4 of 2423 runs failed at ef042e40, 4 of 1152 at f7df2052, 5 of 2449 on the merge. The base of the pull requests wasn't measured.
- Reason, by reading core/gateway/transports/socket.go: between bind and listen the socket exists and refuses. handleStale of the second Core takes that for a stale one, removes it and binds its own. Then the second waits for the folder's lock, and the first can't be reached any more. The check and the bind need one lock.
- Memory: the 10 GB Core itself left no dump. One started by hand whose folder was removed after 1 second, with network, went from 0.3 to 1.4 GB in 40 seconds. Its dump shows discovery.verifyOne > gitFetcher.Fetch > cloneRepo > go-git CloneContext: the home refresh clones a repository. Once in one try; the same start with its folder kept stayed at 0.33 GB, and so did, without network, the ones that lost folder, socket or output. Whether the lost folder matters or only which repository is cloned isn't known.

Not done or not certain
- The coverage job fails on b988305b with three tests of output that ask for GNU programs; they are mended in that part. From the next join on the checks include that job. Docker works on this machine, so it runs in golang:1.26-alpine itself, as root. A trial on b988305b: 283 packages passed; engine/wizard (the browser test, and one that hangs until the 10 minutes are over), its process package (`ps -p`) and netbridge (IPv6) failed; coverage 96.8 %, without what the hanging package would have added.

W0
- da23a83a is on claude/atlantis-up-internet as 2083536b, merged into claude/atlantis-corejoin as 2acfde22; both pushed. Only tests/integration/advance/advance_test.go changes against dc76b3e9 and 0d8531c9.
- tests/integration/advance with -race: passed on 2083536b (61 s) and on 2acfde22 (64 s).
- go test ./... on 0d8531c9: only engine/netbridge failed, for want of IPv6. Its race and integration runs aren't finished.

W1 to W3, on claude/atlantis-corejoin-switch 6b7392ab
- W1: `fns.Entries` reads a folder and, when the system says "not there", looks what is there: a file in its place answers `ErrNotAFolder`, a missing folder still answers fs.ErrNotExist. holding, vault/internal/nested (and by it Rehome) use it, and the transcript's archive, where such a file was passed over without the warning it gets on other systems.
- Read for the same: cachedCollections and the holding folder of the download step look first already; the places of the vault that also count ENOTDIR as "not there" answer the same on every system. Vault's listVersions has the reading from before the pull requests and is unchanged.
- W2: the case is a test of its own that asks for fs.ErrNotExist. No other test that was added compares a text of the system.
- W3: the vault can be closed; the test closes it and asks that this works.
- The rule for Windows is tested on every system with the answer Windows gives; the five tests themselves weren't run on Windows here.
- Ran: make fmt (no difference), the whole lint (0), gosec (0), vet for linux with and without the integration tag; vet with GOOS=windows of core/fns, vault, transcript and internal/app, and `GOOS=windows go test -c` of the six touched packages; tests of core, vault, transcript, lifecycle, assembler, the arrow repository and the wizard: passed.

The chain on claude/atlantis-corejoin-switch: 0dfa94ec merges claude/atlantis-corejoin 0d8531c9, 2c0c328d brings W0
Decided
- Adding a row, its release name and going over to another selector lie together in arrow/internal/advance; a row enters the door before it is asked whether the arrow is installed already.
- No folder internal/app/internal, app/repositories/internal, app/usecases/internal or api/internal is left. The rule of the arrows that are kept is in repositories/graph, the kept folders in repositories/arrow/keepfolder, the lost race of a write in adapter/eventstore/sqlite, the switching of the use cases in usecases/switching. The refresh of a manifest is repositories/runtime/refresh, because the runtime's own folder would have had 18 files.
- tests/integration/edge: a second install while one runs was expected to be refused. With the download queue it answers 202 with the same job, as http-api.md says; a test of its own asks for that now.
- No test of either side is lost but those the misc branch itself took away.
Checks
- On the merge: make fmt, vet, the whole lint, gosec: clean. go test of internal, cmd and tests/contractexample: 331 packages passed, engine/netbridge failed for want of IPv6.
- tests/integration with -race: advance and crash passed on 2c0c328d, edge on 6d3b2602.
- 0d8531c9: go test -race passed on every changed package that has files for this system; its integration and coverage runs go on.

Full checks on claude/atlantis-corejoin 0d8531c9; 2acfde22 changes one integration test on top
- make fmt (no difference), build, vet for the three systems and the integration tag, the whole lint (0), gosec (0), build-docs (no difference): clean.
- go test ./...: 280 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered for want of IPv6.
- go test -race on the changed packages: 125 passed; the job package of the wizard has only Windows files.
- tests/integration with -race: 22 packages passed, advance failed with the one test W0 mends; on 2acfde22 advance passed.
- test-coverage in golang:1.26-alpine as root: 280 packages passed, netbridge failed for want of IPv6; 96.9 % in all.
- Not run on Windows or macOS.
- The full checks of claude/atlantis-corejoin-switch 6b7392ab are below.

Full checks on claude/atlantis-corejoin-switch 6b7392ab
- make fmt (no difference), build, vet for the three systems and the integration tag, the whole lint (0), gosec (0), build-docs (no difference): clean.
- go test ./...: 333 packages passed, engine/netbridge failed with TestIsListenedOn and TestIsAnswered for want of IPv6.
- go test -race on the packages changed since 526aa11d: 137 passed, 0 failed; the job package of the wizard has only Windows files.
- tests/integration with -race: 25 packages passed, none from the cache.
- test-coverage in golang:1.26-alpine as root: 333 packages passed, netbridge failed for want of IPv6; 97.1 % in all.
- Not run on Windows or macOS: whether the five Windows tests pass now is for CI to say.

Three branches up the chain
- claude/atlantis-up-usage 9a1dc227 (bf128839), claude/atlantis-up-internet 9fa3c361, claude/atlantis-corejoin c10de097 (50e8a28e), claude/atlantis-corejoin-switch 9e9537ba (4a5e20d3). The first three are pushed: make fmt (no difference), vet with and without the integration tag, the whole lint (0) and gosec (0) are clean on each; the tests of internal/app and tests/kit passed on each (62, 67 and, with the wizard, 120 packages); vet for Windows and macOS on c10de097 is clean. A full round for each level follows.
- One conflict, internal/app/container.go on the switching level: the lower level gave a function another signature and lost its comment, right beside `GoOnWithJobs`. Both stay.
