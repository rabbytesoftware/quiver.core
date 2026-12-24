WORKING P2
2026-12-24T16:29:33Z

Open question, not blocking: internal/engine/wizard/internal/runner/run.go:32. A step whose first process ended with 0 is now recorded as completed when Core ends while the step waits for what it left. The run itself stays cancelled, also when that was its last step, because steps() answers cancelled whenever the context has ended, and TestRun_CtxCancelledDuringLastStep_ReturnsCancelled holds it to that. So an install whose only step was over is still recorded as absent. I'd leave it: nothing after the step (exposing, for example) is known to have happened, and it is the run, not the step, that Core cut short. The other way is to answer success when every step has completed and the cause is shutdown.ErrEnding.
