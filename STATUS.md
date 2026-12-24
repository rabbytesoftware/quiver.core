WORKING a job runner test that hung once under load
2026-12-24T23:05:09Z

## Report, at 7b42dd12
S1 to S13 are done and pushed. The report for the earlier notes is in the history of this file (at 8fb48927).

- S1 (b4b64d3c): nothing of an arrow moves while its app is open. That the steps ended well is on the job (`Stepped`), the old name is free while the job waits, and it goes on when the app has ended, also after a restart or a kill.
- S2 to S10 (a8b3718f): what a switch answers, whom it refuses, renamed rows that are added again, the CLI closing the step it was showing, commits in capitals or short.
- S11 (60d4bfdc, e485fd07): the commands of the badge and of the surface have folders of their own; 15 source files are left.
- S12 (375cd954, 7fb233c1): `Retarget`, `Installation` and what they ask of others are made of interfaces with one to three methods, by who uses them. New packages: `retarget/internal/{admission,version,rest}` and `installation/internal/{order,awaiting}`. `AppWatch` and `Cataloguing`, which this part had made longer, are split too. The queue interfaces that came from the downloads branch are still long; this part added `RecordSteps` and `RecordFailure` to them.
- S13 (9f4176ec): could not be reproduced. On a real Core an install, an update and a switch all end with `dependency_failed` and the dependency in `detail.namespaces`, also for a dependency of a dependency, and the same is read after a restart. If Desktop saw `step_failed`, please send the job. One gap was there and is closed: a Core that ended between the failure and the end of the undo left `interrupted`. The reason is now written on the job (`Reason`) before anything is undone.

Checks at 7b42dd12: build, vet (also windows and darwin), gofmt and every integration package pass.
- Unit tests: only TestIsListenedOn/6_* and TestIsAnswered in engine/netbridge fail. This machine has no IPv6, and they fail on b0d0bf46 too.
- Lint: one finding, internal/api/v0/starting/starting.go:113, left to where it came from.
- At 7fb233c1, after which only tests and documents changed: the race detector over app, domain, cli and api; switching, downloads and selfupdate twice with it; `make build-docs` without a difference; 45 seconds of the job runner and lifecycle tests side by side under load.
- A separate reader went over S1 to S13 once. Its one possible bug, that a dependency a switch added could go while the app is open, isn't one; there is a test for it now, which fails when the protection is taken out. What it found in documents and tests is fixed. Those last fixes weren't read by anyone else.

Not certain:
- The reason that survives a Core ending during the undo is covered by unit tests only; the moment is too short to hit on a real Core.
- The checksum retry in the middle of a switch is covered by unit tests only.
- The check for extensions has no interface yet: unused it would be dead code. Its places are `Admit` in `retarget/internal/admission` and the list in `moves()` of `retarget/internal/moving`.

Chosen: AGENTS.md has one sentence saying that the switch of Core's own row has a way of its own. `app/usecases/mocks` has 24 source files, because new stubs go in files of their own there.
