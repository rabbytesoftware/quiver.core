package side_test

import (
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainRuntime "github.com/rabbytesoftware/quiver.core/internal/domain/runtime"
	domainStep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
)

func testNs() domain.Namespace {
	return "github.com/user/repo@v1.0.0"
}

func program(
	pid int,
) domainRuntime.ProcessID {
	return domainRuntime.ProcessID{PID: pid, Birth: "1"}
}

func started(
	pid int,
) domainRuntime.Process {
	return domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(pid), Group: pid}}
}

func busyRow(
	state domain.ArrowState,
	method string,
) domainRuntime.ArrowRuntime {
	row := domainRuntime.ArrowRuntime{
		Ref:            testNs(),
		State:          state,
		LastReturn:     &domainRuntime.Return{ExecutionID: "before", Method: domain.MethodExecute},
		SideRun:        &domainRuntime.Execution{ID: "side", Method: "backup", Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(50)}},
		LastSideReturn: &domainRuntime.Return{ExecutionID: "side-before", Method: "backup"},
		Process:        &domainRuntime.Process{Family: domainRuntime.Family{ProcessID: program(4821)}},
	}
	if method != "" {
		row.Execution = &domainRuntime.Execution{ID: "main", Method: method, Steps: shellSteps(), Family: domainRuntime.Family{ProcessID: program(4821)}}
	}
	return row
}

func shellSteps() []domainRuntime.StepProgress {
	return []domainRuntime.StepProgress{{Step: domainStep.NewRunStep("Go", "go", false, "", true), Status: domainRuntime.StepStatusPending}}
}

func isMethodRunning(
	err error,
	method string,
) bool {
	code, _, detail := apperrors.Describe(err)
	return code == "method_running" && detail["method"] == method
}
