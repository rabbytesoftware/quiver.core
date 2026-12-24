WORKING merge of the domain types
2026-12-24T16:31:40Z

Open question 1: the code of the refusal to remove an installed arrow from the library.
Where: internal/app/errors/errors.go (`ErrArrowInstalled`), used in internal/app/usecases/row_removal.go.
None of the existing codes says it: `state_violation` answers "arrow is ready", and `arrow_running` is about running. I built and pushed `arrow_installed`, 422, "still installed, uninstall first: <names>", with `detail.namespaces` naming the arrow, or the extensions that are still installed. An arrow that runs or installs still answers `state_violation` as before. If you want another name or sentence, it is one constant, one line in the table and the docs.
