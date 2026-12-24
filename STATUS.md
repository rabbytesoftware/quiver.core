WORKING windows fixes of #284, #285 and #286
2026-12-24T18:43:21Z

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

Join
- Nothing merged yet; waiting for the first part.
