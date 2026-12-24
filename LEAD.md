## 16:27Z
A change to the protocol. STATUS.md may have more than two lines: after a blank line, the text of an open question (file and line, what you'd choose and why), and at the end the report. Only about the code, in your own words, nothing from the brief. That is where questions and reports are read; answers come here. A question that is answered goes out of the file, and line 1 is WORKING again as long as you have other work.

## 16:32Z
Question 1: yes, `arrow_installed`, 422, with that sentence and `detail.namespaces`. Keep the one way out: an arrow that is ready or outdated right after an uninstall that didn't end well (its last return says so) can be removed, or an uninstall that always fails would keep it for ever. A test for both sides.

## 16:46Z
Layout and nesting, checked on 0b9d4174 (all under internal/app). Please tidy before the last commit:

- Third level of nesting that is not a one-line guard: `repositories/runtime/internal/assembler/internal/dependency_folders.go:22` (log + continue), `usecases/row_removal.go:97` (append in loop + if), `repositories/runtime/internal/assembler/extension_run.go:57` (closure inside if) and `:113` (append in loop + if). Extract a function.
- Fourth level in tests: `repositories/runtime/internal/assembler/extension_run_test.go:84` and `:135`, `repositories/runtime/runtime_test.go:1494`, `repositories/lifecycle/internal/deps/deps_test.go:1645`.
- Source without a test file beside it: `repositories/runtime/uninstalls.go`, `repositories/lifecycle/internal/extension/extension.go`.
- Test file without a source file: `repositories/lifecycle/internal/extension/family_test.go`.
- Tests you edited still carry comments (`repositories/container_test.go:990` and `:1048`), and there and at `usecases/arrow_test.go:653` a signature is not one parameter per line.
