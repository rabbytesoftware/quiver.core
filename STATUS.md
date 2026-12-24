QUESTION
2026-12-24T17:04:19Z

Open question 2: a value left as written on stop and uninstall.
Where: internal/app/repositories/runtime/internal/assembler/extension_run.go (`filledIn`).
A dependency's value that isn't plain stays in the command as `${github.com/acme/library.TOOL}`. `sh` answers "Bad substitution" and the whole command fails, so an uninstall that names such a value fails each time, also as part of the parent's. `${REF}` left as written becomes an empty text in the shell. I built it as asked. I'd choose to skip a run step that names such a value on stop and uninstall, with a note on the step, because then the extension can always go and no command runs with a part missing.
Another question about the vault's folder names is in the report of the session.
