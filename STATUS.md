WORKING points 9 to 17 are in 653ce6a2, its full check runs; the output part's commit is awaited
2026-12-24T19:14:22Z

Report. Branch claude/atlantis-downloads at 0ae80d51. Everything of the notes of 18:18Z and 18:31Z is done but the merge: the output part has not named a newer finished commit yet.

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

Checks on 0ae80d51 (Go 1.26.2, golangci-lint 2.12.1)
- gofmt -l, go build, go vet (also integration tag, GOOS=windows, GOOS=darwin): clean. golangci-lint --new-from-rev=0c9c32bb: 0 findings. make build-docs: no difference.
- go test ./...: all pass but the two IPv6 cases of TestIsListenedOn and TestIsAnswered in internal/engine/netbridge; this machine has no IPv6, and they failed before too.
- go test -race on the packages changed since 0c9c32bb: pass. All 23 integration packages with -race: pass, none from the cache.
- One reviewer who wrote nothing read 0c9c32bb..c99516d9: no serious fault; what was right is in 0ae80d51, which nobody else has read.

Not certain
- If Core dies in the moment between the start of a process and the writing of its number, nobody knows that process afterwards. Neither point covers it.
- settle/settler_test.go has more than 500 lines; it had 791 before this round. It needs a split of settler.go to get smaller.
- Nothing was run on Windows or macOS, only vetted.
