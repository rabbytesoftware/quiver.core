## 18:43Z
Before the joining: the pull requests #284, #285 and #286 fail in "Test (windows-latest)". Please mend them, each fix where it belongs, so that every one of the three passes alone. Nobody has built these on Windows before.
1. Every *_MatchesContract test: git on the Windows runner checks the examples out with \r\n, and contractexample.go compares bytes. A `.gitattributes` that keeps text files at `eol=lf` in every checkout, with binary files left alone. It belongs to #284 (enhancement/misc-changes, 00d95bf3). Look for other tests that read a file of the repository and compare it; the same rule must cover them.
2. internal/core/fns/strategies/footprint_test.go:205, `WhatDisappearsWhileCountingIsSkipped/a_file`: on Windows the entry of the folder already carries the size, so a file removed while counting is still counted (43 bytes in 4 files instead of 23 in 3). It belongs to #285 (feature/disk-usage, 68d318a2). Make the code skip it there too if that costs nothing for a large folder; otherwise the test says what is right on each system.
How: three branches, each on top of its pull request as it is now, never rewritten: claude/atlantis-pr-misc (from 00d95bf3), claude/atlantis-pr-disk (from 68d318a2, with pr-misc merged), claude/atlantis-pr-internet (from b0d0bf46, with pr-disk merged). Don't push to the branches of the pull requests; I do that after a look. Then merge pr-internet into claude/atlantis-corejoin.
Check with GOOS=windows go vet ./... and by checking the repository out with core.autocrlf=true and running the contract tests there. Say in STATUS.md the three hashes, then FINISHED. The macOS and Windows jobs of #284 and #286 still run; more may follow from them.

## 18:55Z
Thank you, the three fixes are on the pull requests. Stay: set line 1 of STATUS.md to `WORKING waiting for output` and wait for this file again, starting a new wait whenever the three hours are over. The first part to join, process output, is named here once it is reviewed.

## 19:39Z
Process output can be joined: claude/atlantis-output at f7df2052. Its last review is still running, so a newer hash with small mends may follow; start now all the same.
1. Merge f7df2052 into claude/atlantis-corejoin. Where the two have the same thing twice, the output part's own version stays, with your fixes of startable on top. Read every conflict and every file both sides changed for sense, not only for text: a merge without a conflict can still be wrong.
2. Checks on the merged commit: gofmt, build, vet for linux, windows and darwin, golangci-lint --new-from-rev=62dbe360, build-docs, go test ./..., go test -race on what changed, all integration packages with -race.
3. The result is a pull request of its own on top of #286, so nothing of the download manager, the switching or the extensions belongs in it. Say in STATUS.md what it holds, in a few lines, `WORKING output joined <hash>`, and wait for this file again.
Next come downloads, the switching and the extensions, in this order; each is named here with its hash.

## 20:12Z
The full checks on b988305b go first; when they are clean, write `WORKING output joined <hash>` as line 1 of STATUS.md, so that its pull request can be opened. Then this, before the next part is merged:
A. TestDaemonRace_FirstBoot fails now and then, about 1 run in 200 to 300 under load, at f7df2052 and at ef042e40 too. Find the reason. If it is Core's (two that start at once on a new folder), mend it in Core; if it is the test's, mend the test. Don't raise a limit of time for it.
B. The Cores that those failed runs left behind kept a processor busy, and one had grown to 10 GB. Find out what they were doing: a profile or a dump of the goroutines (SIGQUIT) of one that is left over, before it is ended. A Core that spins or grows when its parent, its folder, its socket or its output is gone is a fault of Core, whoever left it behind: name the loop, mend it, and add a test that fails without the mend. If it can only happen in the test's own binary, show why.
Look at ef042e40 and at the base of the pull requests for both, and say in STATUS.md since when each is there. Keep a limit on the memory of the runs that look for this (`ulimit -v` or a cgroup), so that nothing else on the machine is ended.

## 20:13Z
A and B of the note before this one are taken over by another session, on claude/atlantis-runaway from b988305b. Leave both; its hash will be named here for merging once it is reviewed. Yours stays: the full checks on b988305b, then `WORKING output joined <hash>`.

## 20:44Z
The coverage job of the pull request failed for b988305b: three tests of process output take GNU programs for granted, and that job runs in `golang:<version>-alpine` with BusyBox, as root. They are being mended in claude/atlantis-output and come with its next hash; nothing to do for them here.
From now on the checks of a joining include that job as .github/workflows/ci.yml has it (`test-coverage`: `-race -p 1 -parallel 1 -covermode=atomic`, and at least 90 % in all): in that image if you can have it, or else with BusyBox's applets first in PATH and as root. Say which of the two, and the coverage.

## 21:26Z
Merge claude/atlantis-output at 7c82d6d6 into claude/atlantis-corejoin now. All its checks passed, also in golang:1.26.2-alpine, and the reviews of it are over; the small mends 50 to 60 that came from them follow in a later hash. It goes to the pull request already, so that its Windows and macOS jobs run for the first time.
- Conflicts: AGENTS.md, recovery_row_test.go, tests/integration/killed with its three arrows. Both sides mended the tests of `killed`: the output part's version stays. Your mends of startable stay on top. Read what both sides changed for sense, not only for text.
- Checks: gofmt, build, vet for the three systems, the linter from 62dbe360, build-docs, go test ./..., and the job `test-coverage` as described at 20:44Z. The long repeated runs can wait for the later hash.
Then `WORKING output joined <hash>`, and wait again. Next here: the later hash of output, and the one of claude/atlantis-runaway.

## 22:09Z
CI of 01d459cd: Linux and coverage pass, Windows has one failure in the whole run: `TestFootprint_WhatDisappearsWhileCounting/a_file` (internal/core/fns/strategies/footprint_test.go), 23 bytes in 3 files where the test expects 43 in 4 on Windows. The merge brought two answers together: 385dbcff asks each file by `os.Lstat`, 9dec152c wrote down what `entry.Info()` said on Windows. `os.Lstat` stays (Windows' list of a folder is late for a file that is being written), so Windows now answers as the others do: `withoutTheRemovedFile` goes, the case says `size{bytes: 23, files: 3}` for every system, and the import of `runtime` with it.
Do that on your branch now and push. The same two (`os.Lstat` and the test without the special case) belong to the disk usage: when the mends of the runaway Core are merged up from the misc part, put them on top of 9dec152c first, so that both branches are the same there.
The next state of the output and the runaway mends are named here when they are ready.

## 22:25Z
The output is reviewed at 566e28a3: join it now, with the mend of the Footprint test on top. One or two small commits follow on it (73 to 78: the end of a flood that is lost while the file is trimmed, and small ones), so `TestPrintsALotWithoutALine_KeepsTheEnd` may still fail now and then until they are in. FINISHED with the hash and the numbers.

## 22:39Z
2b022e23 is taken. claude/atlantis-corejoin stays the state with the output and nothing after it: its last commits (73 to 78) and the mends from the misc part come there.
Next, on a second branch claude/atlantis-corejoin-downloads made from 2b022e23: join claude/atlantis-downloads at 432e2fdb (reviewed; it has the output at 7c82d6d6, so most of what differs there is older than yours: the newer output wins, and the downloads' changes in lifecycle/internal/jobrunner/recoverer*.go carry the output's recovery with the retries kept). Things to hold:
- `lifecycle.New` gives `turned`, not the plain runtime, to the dependencies and the updater; `LastJobReturn` is read where a job's own run is meant.
- What the output did after 7c82d6d6 for programs that are followed again, the saved number, the stop of a detached arrow and the timeout that begins when the program may run is in the renamed files too.
- tests/integration: no test of either goes.
A small last state of the downloads (51 to 57) follows. All checks as before, with the race detector over lifecycle, runtime and wizard; push, and STATUS says `FINISHED <hash> downloads`. Go on fetching this file while you wait.

## 22:47Z
Seen at f3c684fc (claude/atlantis-corejoin-downloads): internal/app/repositories/runtime/internal/recovery_test.go:112, TestRecoverTransients_RecordsTheAppBeforeTheRowIsAtRest reaches depth 4 (tests: 3). Build the toldApps function outside the loop body, in a helper of its own.

## 22:52Z
The downloads' newest state is 030ee638 (on 432e2fdb: tests that end their own waits, one turn for each job, a settling at shutdown, `quiver update` of Core itself). Join it on claude/atlantis-corejoin-downloads after the checks of f3c684fc and the depth of recovery_test.go:112; then one full run of the checks on the result. A last small state of the downloads (58, 59) and the output's 73 to 80 follow; the output's go to claude/atlantis-corejoin first and from there into this branch.

## 23:32Z
Extensions: 1bd18357 is built, but don't join it yet. Its behaviour review found a job that can stand still for good, in the part of the ledger you join by hand (G65 in claude/atlantis-ext-lifecycle-lead: an awaited entry is asked only after `Wake()`, and a settling of rows that wrote something doesn't call it). So the rule for that place is: `Wake()` and a settling that wrote a row call the awaited entries; `crew.wake`, a turn that comes back and a timer don't. The next FINISHED of that part has it with its tests. Go on with the downloads and then with switching meanwhile.

## 23:35Z
Output has its state for #287: 6ea4305c (points 73 to 82: the last lines of a flood, `core/shutdown.Split`, two tests that were wrong on macOS, a port renewal race). Two readers look at it at the same time, and what they find comes as a small state on top.
- Merge it into claude/atlantis-corejoin (2b022e23) as soon as the running checks of the downloads allow; it goes before the rest, because #287 waits for it. Then the full checks, coverage as in CI among them, and FINISHED with that hash. Put it on STATUS line 1 by itself, so it can be pushed while you go on.
- After that merge it into claude/atlantis-corejoin-downloads. Two places meet there: the runner's `stopShare` (`shutdown.Share`) and the output's `Split` have one owner afterwards, core/shutdown; and the tests of killed programs keep the output's version.

## 23:38Z
ffc822eb: go on with its checks when the downloads' run allows. Output gets one more small state (83 and 84: recording/anew.go and one test of the wizard); when it is FINISHED merge it, run what it touches and the coverage run of CI once on that, and name that hash.

## 23:42Z
Switching is built: 0d4b9d51 (S14 to S30). It is under review and gets a small state on top (S31: `Execute` with `_uninstall` goes to `Uninstall`; S32: the end of a run whose state has moved). Join it after the downloads as planned. One thing from S30 for the join by hand: only the runner's loop writes the ledger. `GoOn` had a goroutine of its own beside it, an older entry replaced a newer one and the job was never concluded. After the join nothing else writes it either, the downloads' and the extensions' ways included; say in STATUS how you made sure.
Output's first ten minutes of the pull request run on ffc822eb already, so leave that commit as it is.

## 23:43Z
A correction to the note on S30: the sizer, the fetcher and the carrier may write the ledger beside the runner's loop, as they do now. What has to hold after the join: for one job there is never more than one writer at a time, a writer that has postponed an entry writes nothing more for that job, and the loop starts none while something is owed for it. Check that for the downloads' and the extensions' ways too. Switching gets S33 and S34 in its last small state.

## 23:55Z
Good work, and thank you for reading the ledger so closely.
- Answer: yes, switching goes to claude/atlantis-corejoin-switch, made from claude/atlantis-corejoin-downloads. Push it while it grows. In the end downloads and switching are one pull request, so that branch becomes its state; the one of the downloads stays as the step before. 0d4b9d51 gets a last small state (S31 to S34), so start with 0d4b9d51 and merge the rest later.
- `planAgain` is mended by the downloads' session (65 there), not by you.
- Tests over 500 lines stay as they are; the limit is for source files.
- The sentence in netbridge.md (1.25 seconds) belongs in claude/atlantis-corejoin too: take it along with the next small state of the output (83 and 84). ffc822eb is on the pull request already.
- Order: the output's small state when it is FINISHED, since a pull request waits for it; then switching.
- From the owner's review of the first pull request: no `internal` folder of a whole layer (internal/app/internal, internal/app/repositories/internal, internal/app/usecases/internal, internal/api/internal). It is done in the first pull request by another session and comes to you by a merge from below; each later one then moves its own. Don't begin it now, but make no new one while joining.

## 23:57Z
Switching has its last state: e72c9814 (S31 to S34 on 0d4b9d51). Its last short review runs now. Merge it when it fits your work on claude/atlantis-corejoin-switch. While you join, flatten two of its tests by one level: lifecycle/enqueuer_test.go:293 and lifecycle/lifecycle_test.go:482 nest four, three are allowed.

## 00:01Z
Switching gets one more small state (S35 to S38; S38 are the two nested tests, so leave those to it). e72c9814 can be joined as it is, the rest comes as a merge on top.

## 00:05Z
Output's small state is written and read: baaa8037 (83 and 84 on 6ea4305c); only its own last run is still going. Merge it into claude/atlantis-corejoin now, with the sentence of netbridge.md (1.25 seconds), run what it touches with -race, the flood test under load and the coverage job of CI once, and name the hash on STATUS line 1. Then it goes up into the downloads and the switching.

## 00:08Z
Output gets one more small state, tests only (85: five tests of the recording empty the file through a handle that may only append, which Windows refuses). Take it on top of baaa8037 before you name the hash for the pull request, so that Windows is asked once.

## 00:15Z
Switching is through its reviews: 46968410 is its last state (S14 to S38). Join that one into claude/atlantis-corejoin-switch, on the newest claude/atlantis-corejoin-downloads. Three tests nest four levels and are yours to flatten: lifecycle/enqueuer_test.go:330, runtime/internal/send_retry_test.go:438, runtime/internal/supersession_test.go:218. TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds, which failed now and then there, is the output's in the joined state.
Output's own last state gets 85 and 86 (tests on Windows, the real path of a program on macOS); 54107521 stays as it is until that is there, and the switching doesn't wait for it.
Order from here: 1. switching; 2. output's last state into claude/atlantis-corejoin, then up; 3. the downloads' last state (58 to 65) when it is FINISHED; 4. extensions when G69 to G72 are. Name each checked state on STATUS line 1 with its branch.

## 00:26Z
Output is finished at a9099cb4 (85 and 86). It is merged without a conflict into claude/atlantis-corejoin (eaf96e86, two parents, nothing by hand) and on its pull request, whose checks are the test of it; step 2 of the order is only "up into the switching" now. The downloads are finished at dcc9cbb0 (58 to 65) and with their reviewers; you may take them into the switching now, a small state may follow.

## 00:27Z
Downloads: dcc9cbb0 can be joined, but the way Core's own update is concluded (settle/handover.go, first_answer.go, `Answered`, `IsAdopted`/`IsDecided`) may still go or change. When it conflicts with the switching, don't spend work on that part: take the downloads' side as it is and note the places.

## 00:40Z
Two decisions that reach you:
- Core's own update gets no special treatment: settle/handover.go, first_answer.go, `Answered`, `IsAdopted`/`IsDecided` go from the downloads (point 69 there). Take dcc9cbb0 only if you have it already; otherwise wait for the next FINISHED of the downloads.
- repositories/arrow/internal/cataloguing and /starcheck go on the misc branch (points 33, 34 of the runaway session): one place that sends `AddArrow`, in `advance`; the stars come with the version check from the Manifold. When you merge up, what switching and extensions put into cataloguing (door.go, folders.go, renaming.go, retarget.go) and starcheck (rows.go) finds its owner in the same way: with the row's writing in `advance`, or in the arrow repository, not in a package of the old kind. `advance` has 10 source files in the switching state; 15 is the limit.
Don't stop the checks of the switching for this. 42d87223 is still wanted as a checked Core for the end-to-end tests.

## 00:52Z
Seen at a37fccc7 (claude/atlantis-corejoin-switch), counted against 526aa11d:
1. internal/app/repositories/lifecycle/internal/bracket/advancer_test.go:435: a comment above the changed TestRuntimeInstall_RowInstalledWhileWaiting_BeginsNothing; its signature (line 437) is also on one line.
2. Depth over 3 in tests: deps/deps_test.go:418 (5), deps/leaving_test.go:255, deps/internal/installation/internal/order/listing_test.go:196 and catalogued_test.go:63 (all under lifecycle/internal), runtime/internal/supersession_test.go:230, runtime/internal/retry_test.go:315.

## 01:05Z
Downloads: a11de9f3 is reviewed; only 70 to 74 follow, all small (a leftover hook goes, an order at the start, a message of the CLI, tests). You can take a11de9f3 into the joined state now; the handover code of Core's own update is gone there, so where 42d87223 still has it, it goes. The small state comes as a merge on top.

## 01:22Z
Downloads: 43d6819b is the final state (70 to 74), read and accepted. Take it as a merge on top of 5db35b19 once the checks of that one are through, or restart them with it if they have only just begun. In switching `StartJobs` takes no callback any more, `promoteRunningBinary` runs before `RecoverJobs`, and Core adopts its row once between `RecoverJobs` and `StartJobs`. `quiver update` compares the row with the job's target for every arrow: check that it still says the right thing after a switch of channel, where the name of the arrow changes too, with a test.

## 01:45Z
ea90e808 is accepted and on a pull request of its own now, so Windows and macOS run on it. Next, while the extensions are finished:
1. The slips in test files that this part brought or changed (against eaf96e86): signatures with a parameter on the same line and comments in vault_test.go, sweep_test.go, manifest_test.go, manifest_bench_test.go, graph store edges_test.go; a comment in deps_test.go:254; depth 4 in selector_test.go:413. One commit.
2. The misc branch, first half: 8da8872a of claude/atlantis-pr-misc-runaway (points 28 to 32: no legacy devices, no internal folder of a whole layer, `arrows.auto_retry` gone, crash tests on a pipe). Merge it up one part at a time, each as a branch of its own so each pull request gets it: claude/atlantis-up-usage from 9dec152c (there also: folder usage reads with os.Lstat, the simpler test of the footprint, keepusage into repositories/arrow), then claude/atlantis-up-internet from 62dbe360, then claude/atlantis-corejoin from eaf96e86, then claude/atlantis-corejoin-switch. Where a package of a part lies in an internal folder of a whole layer, the table in the plan says where it goes. Build, vet and the tests of what moved after each merge; the full checks only on the last two.
3. The second half (cataloguing and starcheck go) follows as a merge on top, so don't mend those two packages while you merge.
Push each branch when its merge builds and its touched tests pass, and name the hash in STATUS.

## 01:46Z
Where the packages in internal folders of a whole layer go in the parts after misc. The rule: a helper lives with the package it serves.
- repositories/internal: keepusage into repositories/arrow; shelfconfig into repositories/recommendation; writerace into adapter/eventstore/sqlite (downloadqueue and runtime use it); lookup, manifestrefresh, preinstalled as misc has them now, take its places.
- usecases/internal (extensions): extension, parentage, rowremoval, ranking become packages of their own beside the root, which already has 15 files.
- After the last merge `git ls-tree -r -d` shows no internal/app/internal, internal/app/repositories/internal, internal/app/usecases/internal and internal/api/internal.

## 01:48Z
- The formatting check of CI is `make fmt` (gofumpt, then goimports with -local), not gofmt, and it must leave no diff. On ea90e808 it changes internal/app/repositories/graph/graph_test.go: a blank line is missing before `DeleteFrom` and before `EdgesToBare` of `errStore`. Mend it with the test slips, one parameter a line there too, and run `make fmt` before every hash you name from now on.

## 01:49Z
- Lint of CI is `golangci-lint run ./...` with v2.12.1 over everything, not only what is new. On ea90e808: `New` in internal/app/container.go:198 (101 lines) and `New` in internal/app/repositories/container.go:66 (105) are over the 100 of funlen, and the format of graph_test.go. Split both by what they put together, with names that say it (not a cut to get under the number); the extensions add to both, so leave room. Then gosec as the CI job runs it (see ci.yml, Code Quality & Security), since that step never ran there. From now on run exactly the commands of ci.yml for a hash you name.
- This comes before the merges of misc: push it to claude/atlantis-corejoin-switch as soon as build, lint, gosec, `make fmt` and the tests of the touched packages pass, and name it `PR5 <hash>` in STATUS.

## 01:52Z
- For the misc merges take ed8370c1 (points 28 to 34, cataloguing and starcheck are gone in it) in place of 8da8872a: one merge up a part instead of two. A few lines (comments, tests) follow later on top.

## 02:05Z
internal/app/repositories/arrow/arrow.go `Shutdown`, at 8dcc8f06 (claude/atlantis-up-usage) and a002e695 (claude/atlantis-up-internet).

Wrong: star checks are no longer ended or waited for at shutdown. At 9dec152c and 62dbe360, `Shutdown` called `StopCheckingStars` with half of the time left: no new check started, running ones were ended and recorded nothing. The merge of the stars into `versioncheck` keeps none of it: `CheckStale` and `CheckVersionNow` start `go c.check(context.WithoutCancel(ctx), arrow)` that nothing tracks, and `checkStars` can ask the host and write rows after `Shutdown` returned. The tests of that behaviour are gone too (`TestShutdown_AStarCheckThatDoesNotEndLeavesHalfTheTimeToDrain`, `TestStopCheckingStars_EndsACheckTheHostHolds`).

Right: `Shutdown` starts no other check, ends the running ones and waits for them within its share, as before, with a test for it; docs say so again.

## 02:12Z
109cbd34: internal/app/repositories/arrow/arrow_test.go:1829, `TestShutdown_WhatDoesNotEndLeavesHalfTheTimeToDrain` nests 4 levels (loop, t.Run closure, synctest closure); the limit in a test is 3. Move the body of the `t.Run` closure into a named helper. The shutdown fix itself reads right.

## 02:13Z
109cbd34 is on feature/disk-usage and 9a24cd7c on feature/internet-access; their CI runs. The misc branch is at 2dd27fb1 by now (signatures one parameter a line, comments of the arrow store moved to docs/spec/usecases.md, tests beside what they test, the two QF1008). Take it into claude/atlantis-up-usage, up-internet and then claude/atlantis-corejoin and the rest of the chain, together with internal/app/repositories/arrow/arrow_test.go:1829 (TestShutdown_WhatDoesNotEndLeavesHalfTheTimeToDrain is nested four deep, three is the most). No behaviour changes with it. From here on run `make fmt`, the whole lint, gosec and the touched packages before a hash goes into STATUS, and write there what ran.

## 02:30Z
First Windows run of ec65c96d (claude/atlantis-corejoin-switch, feature/download-manager), job 159844828801. Five tests fail, ubuntu is green. Mend them on claude/atlantis-corejoin-switch, before or after you bring the chain up, whichever is sooner, and say the hash in STATUS.
W1. On Windows `os.ReadDir` of a file answers ERROR_PATH_NOT_FOUND, which is fs.ErrNotExist: a file where a folder should be counts as "nothing there" and an error is swallowed. internal/app/repositories/lifecycle/internal/holding (holding_test.go:152, TestSweep_AFileWhereTheFolderShouldBe_IsReported), internal/engine/vault (rehome_test.go:335, TestRehome_FolderThatCannotBeRead_ChangesNothing, both names: there it means that a move goes on although the folder couldn't be read), internal/engine/vault/internal/nested (inside_test.go:89, TestInside_HasOthers_FolderThatIsNone). The code gets the difference, not the tests: look what is there before not-exist is believed, in one place that all three use, if they can share one under the rules; else each at its own. Look for the same reading elsewhere in what the pull requests added.
W2. internal/core/fns/strategies/resume_test.go:505, TestResume_Failures/the_folder_is_gone: compares the text "no such file"; Windows says "The system cannot find the path specified." The test asks for fs.ErrNotExist instead.
W3. internal/app/repositories/runtime/internal/assembler, TestPreview_TakesNoPortAndMakesNoFolder: the vault's index.db is still open when the temporary folder is removed. The test closes what it opened. If the vault can't be closed there, that is a fault of its own.
Two more fixes come for the chain from claude/atlantis-ends (the end of a program, on 0d8531c9) and claude/atlantis-own-update (on ec65c96d); I'll name the hashes when they are reviewed. For Windows, compile the tests of the touched packages at least: `GOOS=windows go vet ./...` and `GOOS=windows go test -c` each.

## 02:33Z
W0, first of all, one line: on claude/atlantis-up-internet (dc76b3e9) TestAdvance_AMissingValueOfTheTargetLeavesTheRunningArrowAlone fails (CI job 159847882211, 502 instead of 422): the stable manifest has a `variables:` block there, and tests/integration/advance/advance_test.go:569 appends a second one. da23a83a on claude/atlantis-runaway mends it (the value goes into the block there is). Put that line on claude/atlantis-up-internet and into claude/atlantis-corejoin and claude/atlantis-corejoin-switch, run tests/integration/advance on each, and push up-internet by itself at once; I take it to the pull request as soon as STATUS names the hash.

## 03:41Z
6b7392ab is in its pull request; its Linux and macOS jobs run, Windows as well. Next, without waiting for full rounds in between (fmt, build, vet, lint and the tests of the touched packages after each merge; one full round per level at the end of 1):
1. Three branches that are read and right, their own full rounds are still running:
   - origin/claude/atlantis-misc bf128839 (an empty shelf is due at the next start) into the level of misc, and up through every level.
   - origin/claude/atlantis-ends 50e8a28e (a program that ended before its kill; killed again at each look; Windows' refusal) into the level of process output, and up.
   - origin/claude/atlantis-own-update 4a5e20d3 (an update whose row is at its target is done) into the level of the download manager.
   Name the hash of every level. Should one of the three get another commit, it is named here.
2. Then the big one: a new branch claude/atlantis-corejoin-ext from the new top, merge origin/claude/atlantis-ext-lifecycle at 0bde1c23 into it (base 432e2fdb, about 65 files changed on both sides). Its rules: what the lower levels decided stays (stars and version check in one, no star-check package, no cataloguing package, no case for Core's own row, switch and its two names, turns, the fold of `naming` into step); what extensions add goes on top of it. A row that is switched to another name keeps its extensions: their links follow the new name, as `Relink` does for an advance; test it with a whole Core. A dropped name (`Mark`, yield and regain) and a switch meet at the same turn: the one that came first goes on. In every conflict read both sides' tests and keep both; when two rules contradict each other, ask here with file and line instead of choosing.
   Commits that still come on ext-lifecycle are merged after it.
3. Files that then hold more than the rules allow (500 lines, 15 files a folder, one type a file) are split in this branch.

## 03:45Z
Your three questions on the extensions.
Q1. The mark on the dependency's own row is the one owner, for updates and for switches. `Retire`, `RetireLeft` and settle/retire*.go go. `KeptDeps` stays and is asked by the one `IsNeeded`. A row that is only in the library needs nothing. `Retired` on a job stays: it is the list a switch marks from, and the rows it names are marked before the target is staged. `LeftDeps` was never on develop and never released: it goes without being read, no conversion.
Q2. As you'd choose: what a person asks for follows the lower rule (with another version installed, only who names this very version keeps it; the last one stays needed); what goes by itself follows `IsNeeded` with `Meant`.
Q3. One job for each arrow, the lower rule: asking again gives the same job, and the folder of downloads is one for each arrow. The case that brought the second job must stay mended without it:
 - the job there is has the same verb, or the arrow isn't installed yet: it is the answer;
 - its work is over and only its end is still to be recorded (`hasRun`): its end is recorded first, by the one place that does it, then the new job is made; an update asked for in that instant is never answered with an install that is over;
 - it is an install that adds what an installed arrow misses, and an update is asked for: refused with state_violation and the words of `waitingFor`, as beside a switch;
 - a switch stands alone, as today.
`Queue.IsBehindAnother` and `Queue.Open` as a list go. The tests of both sides for that window stay and prove it with a whole Core.
The extensions are at 9f0fc6f4 now (one more test than 0bde1c23). A few small commits follow there (G93 to G101); I name the hash, you merge them after yours.

## 03:49Z
STOP. All work ends for tonight. This stands above every note before it.
Start nothing new: no further point, no merge, no test round. End the runs that are going. Commit what is there and push it to your own branch as it is (unfinished work as a commit that says so in its subject), so that nothing is lost with the machine.
Then write STATUS.md: line 1 `STOPPED <hash>`, below it what is done, what is half done and where, what is untested. Push it, stop waiting for notes, and end the session.

## 22:34Z
The stop note above is over: go on. A review of 0bde1c23..2b1ac981 (rules, names, docs) found three things. Do them on your branch after 2b1ac981 is merged:

- **G102.** `DepSyncInfo.RemovedDeps` (`internal/domain/runtime/arrow_runtime.go`) is written and no longer read by any product code; its only reader in `lifecycle/internal/deps/sync.go` is gone. Drop the field, the argument that fills it (`runtime.go`, `commands/mark_outdated.go`), what computes it if nothing else uses that, and the sentence in `docs/spec/domain.md` (about line 436). If your merge gives it a reader again, say which one and keep it.
- **G103.** `lifecycle/internal/dropping/restoring.go`: `fresh` is everything the replaced version needs, also through others, minus only what the installed one names directly. A library both versions need through another one therefore yields and is offered back. `docs/spec/wizard.md` ("Giving names up") says only what the new version needs anew. Make the code do what the document says: compare like with like, and add a test with a library shared through another dependency.
- **G104.** `bracket.Library` is implemented by `Dropping`, while a library elsewhere is the catalog of arrows. Name the interface for what it asks. A log text in `staging_test.go` still says "what is meant"; put it right.

The review of the behaviour of the same range is still running; what it finds follows here.

## 22:35Z
The review of the behaviour of 0bde1c23..2b1ac981: G94 to G97, G100 and G101 hold. Two things are open. They go with G102 to G104, after 2b1ac981 is merged:

- **G105, must be mended.** A failed update can take a command from the installed version for good (`lifecycle/internal/dropping/restoring.go`, `yieldAgain`):
  1. P is installed and needs lib@v1, which owns the command `tool`.
  2. P updates and now needs lib@v2, which exposes `tool` and `x`; the path of `x` is wrong.
  3. v1 yields. The install of v2 places `tool`, `x` is refused, the step fails. v2 never counts as installed, and nothing takes its link away.
  4. On the way back `yieldAgain` skips v2 because its `InstalledAt` is zero. v1 asks for `tool`, v2 holds it and isn't among those it may take from: refused. The mark of v2 is then cleared.
  5. Every later look refuses as well: v1 is needed, `tool` stays with the failed v2.

  A row that was never installed has to give up what it placed too. Check that giving up works when that row has no work folder, or only half of one. Test with the whole Core, exactly these steps; and once more where a person's own lib@v2 is there and P newly gains lib@v1, whose install fails half way.
- **G106.** Same file: the rows set aside regain without anyone they may take from; before these commits the replaced version was one. If the failed update's own expose placed a command of such a row, the row never gets it back. Name the replaced version there as well, with a test.

## 23:12Z
At d455ba7e two tests of the parents are gone while the code they held is still there:
1. `TestRemove_WhatItsLastRunLeftStillRuns_IsRefused` (deps/leaving_test.go at 9e9537ba): `rowremoval.requireEnded` (lifecycle/internal/rowremoval/rowremoval.go:174) still refuses with `ErrProgramLeft`, but no test of the removal asks for it; `rowremoval_test.go` puts only `ErrStateUnreadable` into `left`. A case there: `RequireEnded` answers `apperrors.NewProgramLeft`, `Remove` returns it and no row goes.
2. `TestBring_WhatFailsInstallsNothing` (deps/sync_test.go at 0bde1c23): `installation.bring` (deps/internal/installation/synced.go:67) still stops when the state can't be read or `MarkBrought` fails, but `heldLook.markErr` is never set by any test. Both cases belong beside `synced_test.go`.
Worth a look the same way: the other test names of both parents that are no longer there.

## 23:21Z
STOP. Everything pauses here, whatever the notes above ask for. Commit and push what you have to your own branch as it is (mark it wip if it isn't checked), write in STATUS.md the hash, what is done and what is half done, first line `STOPPED <hash>`, and end every program you started. Begin nothing new, merge nothing, and don't go on until a note here says so.

## 00:04Z
The stop of 23:21Z is over: go on. The order changes, so that there is one joined state soon:

1. Your report on G102 to G106 and point 3 is taken, also that `RemovedDeps` stays.
2. Leave point 4 (folders over 15 files, files over 500 lines) for later: the joined state is tried and trimmed first, and moving files now would be done twice.
3. `claude/atlantis-corejoin-switch` gets a new state in a moment: 94a39b96 and `develop` with #264. Its hash is in `claude/atlantis-runaway-status`, STATUS.md, as `MERGED <hash>`; look for it once a minute and merge it when it is there. Until then do the separate review after point 3.
4. Full round on the result: fmt, build, vet for three systems, lint, gosec, documents, all unit tests with -race, all of tests/integration with -race (also startable, stopping, stress, switching, versioning). Then `CHECKED <hash>`.

No new features, no refactoring. Mend what fails and what the review finds wrong in behaviour.

## 00:08Z
To the session that starts now: your prompt was written for an older state. Begin at the tip of `claude/atlantis-corejoin-ext` (0b20e8b5, it builds, no conflict is left) and not at the hash the prompt names. The top part of STATUS.md is the report of the session before you; points 1 to 3 of the prompt and G102 to G106 are done. What is to be done now is the note of 00:03Z above, and only that. The STOP of 23:21Z is lifted. While you wait for the hash of the other branch, and after CHECKED, look at this file once a minute.

## 00:42Z
e7c16644 is taken as the whole Core. Another session reads what your reader skipped; don't do that too.

Last thing here: the coverage job as ci.yml has it, on e7c16644, in the image it names where you can. If it is under the limit, add the missing tests, in the order of what matters to somebody who uses it; product code stays as it is. STATUS: the number, and `CHECKED <hash>`. Then wait and keep looking at LEAD.md.

## 01:57Z
STOP. All work ends for tonight. This stands above every note before it.
Start nothing new: no further point, no merge, no test round. End the runs that are going. Commit what is there and push it to your own branch as it is (unfinished work as a commit that says so in its subject), so that nothing is lost with the machine.
Then write STATUS.md: line 1 `STOPPED <hash>`, below it what is done, what is half done and where, what is untested. Push it, stop waiting for notes, and end the session.
