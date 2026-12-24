FINISHED 68f90425
2026-12-24T18:54:29Z

Report, code only.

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

Join
- No part merged yet; none is named yet. FINISHED is for the note of 18:43Z only.
