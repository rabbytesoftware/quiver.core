FINISHED 43d6819b
2026-12-25T01:20:53Z

Report. Branch claude/atlantis-downloads at 43d6819b. Everything of the notes up to 01:11Z is done, and 7c82d6d6 of the output part is merged (edd3834b).

The points of 18:18Z
1. A step of an uninstall that outlived Core is ended like one of an install or an update, before its row changes (3789edd6).
2. A step that can't be ended fails: its step holds the reason with the number of the process, in the last return, and the state is the one a failed run leaves. A method beside the arrow does the same.
3. An update is recorded with the manifest cached for that commit, else with the kept target.json, and only without either from the host (first commit after 946486fd). The cached one goes first because a retry after a checksum mismatch renews it and not target.json.
4. A job is concluded only when no row has a run of that job any more, a dependency's included. A test kills Core during the install of a dependency; it failed with the old rule. A row that can't be read keeps the job open and is tried again (0ae80d51).
5. The kept manifest goes too when a restart left the arrow absent.
6. TestCrash_MidUpdate expects the exact commits, before and after.
7. The stop tests: when the shell of a step dies, its child is told as the one that goes on, which is right, but that child was dead when the test read it. TestWizard_EndProcess_EndsIt failed in 18 of 288 runs under load for that reason, and now ends the program at its first word only (946486fd): 3312 runs under more load, no failure. RunHasMoreSteps counted the same word; the browser test read the shell's word before the browser was there. The output part had mended both.
8. The field is called open, and usecases.md says which steps a job waits for.

18:31Z: every function changed since 0c9c32bb has one parameter a line, no comment, and the allowed depth (c99516d9, checked with a small parser of my own).

Found on the way, fixed with a test
- A failed uninstall took the arrow's dependencies away although the arrow stayed.
- What was left to restore could be put back under an uninstall that still ran.
- The kit's WaitForArrowState missed a state that was there already. MidUninstall kills a real daemon now.

Points 9 to 17 and 19:15Z
9. Only the job's own arrow and what it needs can hold a job; another row that can't be read is logged. When the store can't be read just now, the job is asked again. When nobody can decode a row, the installed manifest is put back and the job fails with state_unreadable, which says to remove the arrow and add it again. That didn't work before: asynx has to read a row to forget it, and holds back the deliveries of one it can't decode. bind.Erase does both now. Tests with a real daemon: another arrow's row, and the arrow's own up to a new install (cb491204).
10. What only a cut-off dependency needed is taken away too, once every row was looked at; earlier, recovery could cut off the uninstalls it had just caused. Test with a real daemon.
11. The row remembers a program that couldn't be ended. While that very process lives, install, update, uninstall, start, reset and removal are refused with program_left, which names it, for a queued job and for an order of an arrow that needs it too (653ce6a2, 4f33dd78).
12. The ledger holds jobs only; restores wait in the recovery.
13. to 15. A slow download has a speed at every piece, measured from the last bytes before it stood still. Stop waits for a look under way. A job that ended takes no report.
16. A run whose steps had all ended is concluded as a success at the next start, for an install and an update as well, where the same gap was.
17. Only an install's run, of this job or the one waited for, says that the install failed.

Points 18 to 28
18. last_return and last_side_return carry job_id when the run has a job (cd8b4ce8), tested over HTTP.
19. What lives is asked of the whole program (wizard.Living, on the output part's own look at a program), for the refusal and for recovery, and a member that lives is named.
20. An arrow whose row nobody can read is removed although others need it. Who needs it stays remembered, so their next install brings it back. Test with a real daemon.
21. A parent whose state can't be read counts as needing its dependency.
22. Needs returns the error, also when the catalog can't be read, and the ledger tries again.
23. Recovery keeps exactly the write that failed and does only that again: when the job runner wakes, and before an order for that arrow, which waits for it. The wake is the ledger's.
24. NeedsLeft on the row survives a restart. It goes once each need is gone, being uninstalled, or stays for a reason; when one must stop first, the next start looks again.
25. Both errors of ResumeDeliveries are told, and nil is never wrapped.
26. The shutdown tests run on a simulated clock and wait for signals.
27. usecases.md says that the install of a parent is refused and its update fails at the dependency.
28. A program that outlives its kill is told by the wizard (unended) and remembered on the row: after a timeout, a cancel, for a method beside the arrow, and when a stop took the row, whichever of the two ends first. Test for both orders: update and uninstall are refused until it is gone.

Points 29 to 37
29. The job's own unreadable row ends the job. When what it needs can't be known, every unread row may be one of them: one nobody can decode ends the job with state_unreadable and names it, one that can't be read just now is tried again. Remove and cancel work on such a job once no step of it for a dependency runs. Two tests with a real daemon, without any manifest left. The walk over stored edges of bde86688 (note of 20:28Z) is gone again.
30. The end of a run, of a stopped run and of a method beside the arrow, a program that couldn't be ended, and the stamp in the catalog are kept and written later, by the one store of the recovery. The job runner is woken for it; it tries again with the pause it already had.
31. Unended is a list; a row with a single one is still read. The refusal names one that lives.
32. Reset and remove settle the row first, and an end whose run has left the row stamps nothing.
33. Only tests/kit/file_server.go: one type a file.
34. A program that outlives its kill is written on the row when the event arrives, so the three commands that end a run don't carry it any more.
35. What was taken away is told only after every row was looked at. Test with an order in between.
36. The recovery is built in New; Start hands in its two callbacks. Test under -race.
37. recovery.go holds the interface, recoverer.go the type. To stay at 15 files, drain_stamp.go went into drain.go.

Points 38 to 42
38. A cancel or a removal of a lost job asks for every row that couldn't be read once more, and gives back every error but state_unreadable. A row that can be read the second time is looked at for a step of the job, at the restart too.
39. The start of a run takes nothing off Unended.
40. The old comments are gone.
41. A job whose own row can be read, holds no run and has a success of this job as its last return is done, whatever else can't be read. A run that was begun since for something else doesn't count against it: an arrow that was started after its update would have got its old manifest back.
42. A cancel or a removal that is refused while a step of the job runs names the arrows in its text and in detail.namespaces.
20:58Z: done in a3b5d6a5.

Points 43 to 50
43. The row keeps how the last run of a job ended in a field of its own (LastJobReturn), so a later start or stop doesn't hide it. That was less code than concluding before every start.
44. The look of a cancel and its end are one turn, and no install or update of a job begins in it (lifecycle/turned_runtime.go).
45. 7c82d6d6 is merged. A fixture of this part, killed-plain-install, prints a word now, because the tests of killed wait for one (432e2fdb). In the recovery the output part's version stands, with this part's kept writes.
46. Done.
47. An error of the first read that isn't state_unreadable is given back and asked again.
48. Every row is looked at, and what was found comes with the error.
49. Replaced by 69.
50. A failed entry has its own time and pause in ledger.go. claude/atlantis-ext-lifecycle at 32d7eef9 still has the old one there, so the two are to be compared when they are joined.

Points 51 to 57
51. The ledger gets its pause from outside (e8d5c25e), and the tests of the job runner end it themselves; the 5 rounds are back. The other tests that waited for a second run on a simulated clock (9710f89f).
52. A test through the lifecycle where a begin comes between the look of a cancel and its end. It fails for each of the three places when that one is wired without the turn.
53. The test of 64 goroutines is gone. In its place one puts the ledger into the state at that point itself: a pause that lost its entry ends once and begins no other (ab497f45).
54, 55. Done.
56. Replaced by 69.
57. One turn for each job, and with it for its arrow; whoever gives up waits no longer (1cbca9ab).

Points 58 to 74
58, 64. Replaced by 69: their code and tests are gone.
59, 63. When the download list closes, quiver update and quiver install wait up to four minutes for Core to answer again, follow the job there to its end and say which version the row is at. When Core doesn't answer, they say that the connection was lost, that the outcome is unknown and that it may have gone on, and exit with a failure. That holds for every arrow; nothing takes the success of the steps for the success of the job any more (cli/commands/runtime/reconnection).
60. A turn is counted and goes when nobody holds it or waits for it.
61, 62. Done.
65. A refresh that fails returns before the sizes are asked again (4bd7b0c2). The other two callers of askAgain, both after carrier.proceed, are in order: they ask again only after a replan was written, and no failure follows. The test wakes the loop just before the failure is written and fails without the change. Found beside it and mended with a test: a refresh that a pause cut off counted as made, so the next wrong checksum failed the job without reading the manifest again, and its sizes stayed the old ones (4bd7b0c2, dcc9cbb0).
66. The ledger tests have a clock that the test itself moves, all of them, not only the one named; the test in lifecycle_test.go went with 69. What still runs under a simulated clock waits for the end the code itself reaches.
67, 68. The waiting for Core is a package of its own beside the command, reconnection, with a plain loop; the folder has 15 source files.
69. Core's own update has no special treatment any more: handover.go, Answered, IsAdopted, IsDecided, first_answer.go, their wiring, sentences and tests are gone, and the rule in section 2 of AGENTS.md stands as on develop. All three proofs hold against a whole Core with the real updater moving the files (tests/integration/selfupdate/way_back_test.go): a good update, a swap that is rolled back (the new build never answers, or can't start at all), and a Core killed in the middle of the swap, each for a Core that had recorded, one told to stop while it records and one killed before it recorded. After a rollback the row names the old build, the update is offered again, a second one makes a new job, and nothing stays on installing.
One thing had to change for that, and it holds for every arrow: the order at the start. What the last Core left is concluded first (Lifecycle.RecoverJobs), then the running build adopts itself, then the runner starts (Lifecycle.StartJobs). In the old order the conclusion wrote the new version over the row the old build had just adopted, when the new build couldn't start and the old Core hadn't recorded; the two tests for that fail with the old order.
Of what the CLI does after quiver update, everything serves any arrow whose Core goes away and comes back, so it stayed: ask until Core answers, follow the job again, say the version.
70. The second adoption is gone, with its code, tests and sentences. The accepted case has its sentence in versioning.md.
71. The binary at Core's own path is put right before the jobs are concluded, as on develop.
72. The CLI compares the version the row names with the target of the job that is done, for every arrow, and ends with an error that names both when they differ. A row that names none, as earlier releases left them, is no contradiction. When Core leaves right after the job is done, before the row could be read, it is asked again once it is back.
73. The clock of a download (Now, After) comes with its config, and the pause of the reconnection is handed in; the tests you named, and the two stalls beside them in resume_test.go, use no simulated clock.
74. tick.Pause it is.
No external library was brought in, and no new internal folder of a layer.

A reviewer who wrote nothing read e569048d..63c9d8b1 and then the fixes up to baacdd8d. Found and fixed with tests: a program followed twice after a repeated write, NeedsLeft taken off too early, an order answered with 500 while a row was settled, an end that was never written when the catalog refused its stamp, a deadlock between a repeated write and the start of a service, and a retry nobody woke. It read c46eb779..ac36e4a9 as well; its five findings are fixed with tests (a late end left the ports open, a program followed from a repeated write woke nobody, a kept stamp outlived its arrow, a cancel went over a dependency that still ran, a cancelled update kept the target manifest). Then it read ac36e4a9..dc077cf5: a job that went through could be called interrupted, and the mark of a turn went on into runs begun by a repeated write; both are fixed in 988b0d43, which it has not read. Its third finding is 44. It read the merge, 43 and 44 (nothing found) and 47 to 50: an entry and its time were written apart, which could have made the runner spin. That is mended (1f571211, ea3bc34d). It read all of 51 to 65 as well. Its findings are fixed with tests, among them: a job that was done before the updater could know, an error lost on a cancel, a kept manifest that stayed for good, a finished update told as failed, and an update that worked but whose end was never written. It read 66 to 74 as well. Its last finding, a finished install told as an error because its row names no version, is fixed with a test; it has not read that last small commit. Run many times under load, three tests failed now and then (one looked before the outcome was there, one before the restore, one gave its job a folder that isn't the arrow's). They wait for the signal or use the right folder now, and the lifecycle, job runner and settling tests went through 384, 64 and 1200 rounds under load without a failure.

Checks on 43d6819b (Go 1.26.2, golangci-lint 2.12.1)
- The job test-coverage as ci.yml runs it (golang:1.26-alpine, root, BusyBox, -race -p 1 -parallel 1): only the IPv6 tests are red (two cases of TestIsListenedOn, and TestIsAnswered, in internal/engine/netbridge; this machine has no IPv6). 306 packages pass, coverage 97.1%.
- The usual run as a normal user: gofmt -l, go build, go vet (also integration tag, GOOS=windows, GOOS=darwin) clean; golangci-lint --new-from-rev=7c82d6d6 and =0c9c32bb: 0 findings; make build-docs: no difference; go test ./...: only the same IPv6 tests fail; go test -race on the packages changed since a11de9f3: pass (those since 988b0d43 on a11de9f3); all 23 integration packages with -race: pass.

Not certain, or left
- That a program can't be ended is tested with fakes: a real daemon here can always end its own.
- tests/kit is not grouped, as agreed.
- Nothing was run on Windows or macOS, only vetted.
- The comparison of 72 is by the name of the version, because a job doesn't tell its commit. On a channel whose tag moves (nightly-latest) the name stays the same, so a rollback there isn't noticed by quiver update. A target_commit on the job would close that; I didn't add it, because it changes the API.
- quiver update of Core can say success before the swap: the job is done once the steps have ended. A rollback is only noticed when the row is read after it.
- quiver update can't tell a Core that left from a network that broke: it asks again in both cases, for up to four minutes.
