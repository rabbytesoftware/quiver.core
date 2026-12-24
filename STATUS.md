FINISHED c0ed0941d18d8de19a58515c26ad494da01cfe6d
2026-12-24T19:28:53Z

Open questions: none that stop anything. One choice to look at is under "Not certain".

Report, last commit c0ed0941d18d8de19a58515c26ad494da01cfe6d.

Points:
- G1 taken back. The vault, the shelf and their documents have no change of this branch left.
- G3 done. ae1f0f68 is merged without a conflict, and the files that came from there are the same as there.
- G4 done. `match.extension` is left out. One integration test walks from the search to the uninstall of the parent.
- G5 to G8 done, except what G11 replaces. An add and an install take the newest of up to 10 releases that fits.
- G9 done. An extension named under `tools` or `services` fails the job with `extension_parent_missing`, with and without an installed parent, for an install and for an update. `deps/internal/joining` is gone. An extension that is installed already counts as a dependency that is there.
- G10 done. An extension that runs is stopped, then uninstalled. If the stop or the uninstall fails, it ends there and the parent isn't touched. Waiting and downloading jobs are cancelled first.
- G11 done, it replaces G2. Stop and uninstall are never refused and every step runs. A name whose value isn't plain, or that has none, reaches the program as `${REF}`: bare, in both kinds of quotes, in `$( )`, backticks and here documents. For `cmd.exe` the name is only not replaced. Install, update, start and custom methods stay refused.
- G12 done. The parent is marked as wanted when the extension is installed, not before, so a cancelled or failed job sets no mark. A cancelled job adds no dependency row either. The link stays. An extension that is installed or has a job keeps its parent from the orphan clean-up.
- 19:13Z, both done. (1) The name is also set to its own text in the environment of the step, so a second shell gets that text however it is quoted. A variable Core's process has, such as HOME, keeps its value. (2) `<<` in `$(( ))` is a shift.

Faults found on the way in shelltext, fixed with tests: a comment right after a bracket, a `#` after an escaped space, an indented end of a document that isn't `<<-`, an end of a document with a space in it, a default with a name or a command inside (`${DIR:-$(dirname "${0}")}`), escaped quotes in backticks in quotes, and `$${REF}`.

Checks on that commit:
- gofmt, build, vet for linux, windows and darwin: clean. golangci-lint from 3313fd10: 0 findings. Swagger generated again without a difference; asyncapi valid (0 errors, the file didn't change after that). These are the steps of `make build-docs`, run by hand.
- go test ./...: 289 packages pass, one fails: engine/netbridge with TestIsListenedOn and TestIsAnswered, because this machine has no IPv6.
- go test -race on the changed packages: 65 pass. tests/integration with -race: all 21 pass.
- The tests of shelltext run through dash and through bash. 26 seconds of random commands ended without a panic or a loop.
- Two readers that wrote nothing went through the new points; what they found is fixed, except the limits below. The last commit, which answers the second one, was only read by me.

Not certain:
- Nothing was run on Windows or macOS, only vet and the text that is built for them.
- Setting a name to its own text (19:13Z, 1) also shows it to the programs of the step. With `${XDG_DATA_HOME:-/x}` in a command and no such variable in Core, a program sees XDG_DATA_HOME as that text. I'd keep it: the other way a second shell gets nothing.
- A second shell still works on a text that is more than a name: `${NAME:+x}` gives `x`, `${NAME%.*}` cuts it, and a dependency's `${host/user/name.VALUE}` is an error there. docs/spec/usecases.md says so.
- `case x in a)` inside `$( )` and bash's `$'...'` aren't followed, so quotes after them can be taken wrongly. A value is never put into the command there either.
