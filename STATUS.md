WORKING 4f33dd78 is checked, all points up to 19:15Z are done; the merge waits for the output part
2026-12-24T19:29:26Z

Report. Branch claude/atlantis-downloads at 4f33dd78. Everything of the notes up to 19:15Z is done but the merge: the output part has not named a newer finished commit yet. A trial merge of 463221a7 had four small conflicts (three in documents), built, and passed the unit tests of internal/app and the wizard; it was undone.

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

Checks on 4f33dd78 (Go 1.26.2, golangci-lint 2.12.1)
- gofmt -l, go build, go vet (also integration tag, GOOS=windows, GOOS=darwin): clean. golangci-lint --new-from-rev=0c9c32bb: 0 findings. make build-docs: no difference.
- go test ./...: all pass but the two IPv6 cases of TestIsListenedOn and TestIsAnswered in internal/engine/netbridge; this machine has no IPv6, and they failed before too.
- go test -race on the packages changed since 653ce6a2 (those before were run on 653ce6a2 and cb491204): pass. All integration packages with -race: pass.
- One reviewer who wrote nothing read 0c9c32bb..c99516d9; later commits were not read by that reviewer.

Not certain
- TestSignal_EveryKind_ReachesTheChildToo/kill in the wizard failed once under load here; the output part has changed the code under it since f1d160b9.
- If Core dies between the start of a process and the writing of its number, nobody knows it afterwards. 37aad7a6 of the output part closes that, once merged.
- Nothing was run on Windows or macOS, only vetted.
