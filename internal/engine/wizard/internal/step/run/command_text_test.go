package run_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	domainstep "github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	steprun "github.com/rabbytesoftware/quiver.core/internal/engine/wizard/internal/step/run"
)

func TestHandler_Execute_TheTextOfACommand(
	t *testing.T,
) {
	const command = `rm "${FOLDER}/${REF}" ${HOME}`
	carried := map[string]string{"REF": "${REF}", "QUIVER_TEXT_1": "${REF}", "QUIVER_TEXT_2": "${HOME}"}
	testCases := []struct {
		name    string
		os      domain.OS
		kept    []string
		want    string
		wantEnv map[string]string
	}{
		{"every value is filled in", domain.OSLinuxAMD64, nil, `rm "/quiver/v1;reboot" ${HOME}`, nil},
		{"names stay on linux", domain.OSLinuxAMD64, []string{"REF", "HOME"}, `rm "/quiver/${QUIVER_TEXT_1}" "${QUIVER_TEXT_2}"`, carried},
		{"names stay on macos", domain.OSDarwinARM64, []string{"REF", "HOME"}, `rm "/quiver/${QUIVER_TEXT_1}" "${QUIVER_TEXT_2}"`, carried},
		{"names stay on windows", domain.OSWindowsAMD64, []string{"REF", "HOME"}, `rm "/quiver/${REF}" ${HOME}`, nil},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			started, req := &capturingRuntime{}, testReq()
			req.OSArch, req.Vars = tc.os, map[string]string{"FOLDER": "/quiver", "REF": "v1;reboot"}
			step := domainstep.NewRunStep("remove", command, false, "", true).LeavingAsWritten(tc.kept)

			_ = steprun.NewHandler(started).Execute(t.Context(), req, step)

			require.NotNil(t, started.got)
			assert.Equal(t, []string{tc.want}, started.got.Command)
			assert.Equal(t, tc.wantEnv, started.got.Env)
			assert.Equal(t, "v1;reboot", req.Vars["REF"])
		})
	}
}
