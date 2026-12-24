FINISHED 030ee638
2026-12-24T22:51:52Z

Report. Branch claude/atlantis-downloads at 030ee638. Everything of the notes up to 22:20Z is done, and 7c82d6d6 of the output part is merged (edd3834b).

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
49. The row that a start adopted is the fact: nothing is recorded over it, the badge is put right, and the job is done or interrupted by the commit on the row. The container names the row, because AGENTS.md wants no special case for Core in the lifecycle. Against a whole Core, with the old and with the new build; without the mend the old build was listed with the new commit and the job said done. The drain: point 56.
50. A failed entry has its own time and pause in ledger.go. claude/atlantis-ext-lifecycle at 32d7eef9 still has the old one there, so the two are to be compared when they are joined.

Points 51 to 57
51. The ledger gets its pause from outside (e8d5c25e), and the tests of the job runner end it themselves; the 5 rounds are back. The other tests that waited for a second run on a simulated clock (9710f89f).
52. A test through the lifecycle where a begin comes between the look of a cancel and its end. It fails for each of the three places when that one is wired without the turn.
53. The test of 64 goroutines is gone. In its place one puts the ledger into the state at that point itself: a pause that lost its entry ends once and begins no other (ab497f45).
54, 55. Done.
56. When Core ends its jobs, a settling of the adopted row that hasn't recorded its target records nothing and leaves the job installing; the next start decides by 49's rule (68acc6d7, c281ad09). While Core goes on running its row is recorded as before, because a handover that fails would otherwise leave the job open for good. So one case stays: the target was recorded before Core was asked to stop, and the swap is rolled back afterwards. The adoption at the next start puts the row right, but the job already says done.
Found with it: quiver update of Core itself said "the download list closed" when Core left before the job was concluded. It now gives the result of the run, but only when the stream of the run closed too, for which it waits five seconds at most (79b3fa5a, 030ee638).
57. One turn for each job, and with it for its arrow; whoever gives up waits no longer (1cbca9ab).

A reviewer who wrote nothing read e569048d..63c9d8b1 and then the fixes up to baacdd8d. Found and fixed with tests: a program followed twice after a repeated write, NeedsLeft taken off too early, an order answered with 500 while a row was settled, an end that was never written when the catalog refused its stamp, a deadlock between a repeated write and the start of a service, and a retry nobody woke. It read c46eb779..ac36e4a9 as well; its five findings are fixed with tests (a late end left the ports open, a program followed from a repeated write woke nobody, a kept stamp outlived its arrow, a cancel went over a dependency that still ran, a cancelled update kept the target manifest). Then it read ac36e4a9..dc077cf5: a job that went through could be called interrupted, and the mark of a turn went on into runs begun by a repeated write; both are fixed in 988b0d43, which it has not read. Its third finding is 44. It read the merge, 43 and 44 (nothing found) and 47 to 50: an entry and its time were written apart, which could have made the runner spin. That is mended (1f571211, ea3bc34d). It read all of 51 to 57 too. Two findings about 68acc6d7 (the settling stood back also while Core goes on) are mended in c281ad09 and 79b3fa5a, and one about 79b3fa5a (a command that could wait forever) in 030ee638, which it read as well, with nothing found.

Checks on 030ee638 (Go 1.26.2, golangci-lint 2.12.1)
- The job test-coverage as ci.yml runs it (golang:1.26-alpine, root, BusyBox, -race -p 1 -parallel 1): only the IPv6 tests are red (two cases of TestIsListenedOn, and TestIsAnswered, in internal/engine/netbridge; this machine has no IPv6). 305 packages pass, coverage 97.1%.
- The usual run as a normal user: gofmt -l, go build, go vet (also integration tag, GOOS=windows, GOOS=darwin) clean; golangci-lint --new-from-rev=7c82d6d6 and =0c9c32bb: 0 findings; make build-docs: no difference; go test ./...: only the same IPv6 tests fail; go test -race on the packages changed since 988b0d43: pass; all 23 integration packages with -race: pass.

Not certain, or left
- That a program can't be ended is tested with fakes: a real daemon here can always end its own.
- tests/kit is not grouped, as agreed.
- Nothing was run on Windows or macOS, only vetted.
- That a clean shutdown leaves the settling of Core's own row to the next start is tested through the lifecycle, not with a whole Core: there the tests end Core by a crash.
- quiver update can't tell a Core that left from a network that broke both of its streams within five seconds. Then a run that went through is reported although its job isn't concluded yet.
