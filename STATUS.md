QUESTION
2026-12-24T17:14:12Z

Open question 2: a value left as written on stop and uninstall.
Where: internal/app/repositories/runtime/internal/assembler/extension_run.go (`filledIn`).
A dependency's value that isn't plain stays in the command as `${github.com/acme/library.TOOL}`. `sh` answers "Bad substitution" and the whole command fails, so an uninstall that names such a value fails each time, also as part of the parent's. `${REF}` left as written becomes an empty text in the shell. I built it as asked. I'd choose to skip a run step that names such a value on stop and uninstall, with a note on the step, because then the extension can always go and no command runs with a part missing.
Another question about the vault's folder names is in the report of the session.

Report, last commit 75d7d1b6.
Done: the link, the check at install, update, start and custom methods, the parent's update, the uninstall of a parent, removal from the library with the CLI, the `parent` field, docs and swagger. Your notes of 16:46Z are done.
Merged besides 7e2c910d: 80f9a860, because rows don't hold `extends` before it and the integration test can't pass without it.
Checks: gofmt, build, vet on three systems, lint (0 findings), swagger without a difference, race on the changed packages and all of tests/integration pass. `go test ./...` fails only in internal/engine/netbridge (TestIsListenedOn, TestIsAnswered), on the base too: the machine has no IPv6.
Chosen: an extension that an arrow outside the family needs stops the parent's uninstall. A running extension isn't stopped. The version and the namespace have to be plain even when no step names them, so a row that follows `v1.*` is refused. New rule name `value_not_plain`. The CLI's uninstall has no time limit.
