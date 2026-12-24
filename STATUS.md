FINISHED 1cb0fd57
2026-12-24T17:16:43Z

Report, code only.

Commits on 8e5c1add: 2b58da1d, 63bc26f5, 4bf03d2f, 74ad6699, fc4f6ed0, merge 42dfc18d (ef042e40), f39e1915, 67ea8e09, 679f8e80, 5b55fa9b, 5f628b8e, 1cb0fd57.

- domain.Arrow.StartBlock is the one rule; Startable and the refusal of a start both use it. ErrNoApp answers 422 no_app, before any service or step starts.
- arrow.app_recorded writes AppPlaced; the list and the stream follow. An uninstall clears it. A refreshed manifest's message takes it from the row.
- When a run ends, wizard.HasApp looks for the app the way a start does. runtime/internal/placement decides what to record; docs/spec/commands.md has the table.
- The three points on nesting and types are done in 5f628b8e, the one on the nested test in 1cb0fd57.

Chosen
- An interrupted or failed install that left no app becomes nil, not false: the arrow is absent.
- An update or uninstall that failed leaves the value when the app is there, except that a known false becomes true; without the app it becomes false.

Checks on 1cb0fd57 (Go 1.26.2, golangci-lint 2.12.1, Linux)
- gofmt, build, vet (linux, windows, darwin, integration tag): clean.
- go test ./...: only engine/netbridge TestIsListenedOn and TestIsAnswered fail; this machine has no IPv6, and ef042e40 fails the same way.
- go test -race on the changed packages: passed. tests/integration with -race: all passed on 5f628b8e; on 1cb0fd57, which changes two unit test files only, Go answered them from its cache.
- golangci-lint --new-from-rev=ef042e40: 1 finding, internal/api/v0/dto/arrow.go:59 (QF1008), a line from 9759eee4. Left alone.
- build-docs: no difference.
- On fc4f6ed0, before the merge: all passed except integration/preinstalled NotDetected. That was this change: the record held back the install stamp. Fixed in 679f8e80; 0 of 288 runs failed under load, 13 of 288 before.

Unsteady on ef042e40 too, not touched: process tests in engine/wizard and its runtime/internal/program; exposure TestStartRenewal_CoreStopsMeanwhile_NeverStarts (15 of 300).

Not done or not certain
- methodlist still lists execute in the detail's methods for an arrow without an app.
- macOS and Windows: vetted and tested with fakes, never run there.
- The API doesn't show AppPlaced, so the integration test can't tell a recorded true from nil; the placement test with the real shelf does.
- Four files in placement that only declare a type, and runtime/record_app_fn.go, have no test file.
