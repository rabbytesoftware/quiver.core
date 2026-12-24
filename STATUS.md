WORKING checks
2026-12-24T16:49:32Z

Open question, not blocking: internal/engine/wizard/wizard_linux_test.go, TestStop_TheAppAndTheBrowserItOpenedBothRun_OnlyTheAppEnds. It failed once in one full run of the unchanged base (ef042e40). The shell says "ready" before the child it forked has become the browser, so a stop that is quick enough ends that child while it is still a shell. The product is right, the test asks too early. I leave it as it is, because the base has it too. I'd let the browser itself say that it runs: it is a copy of cat, so it can print a greeting file into the pipe before it waits.
