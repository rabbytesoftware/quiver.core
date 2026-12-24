package runtime_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/download"
	"github.com/rabbytesoftware/quiver.core/internal/cli/output"
)

const switchRequest = "POST /v0/arrow/github.com%2Fuser%2Fapp/switch"

func TestSwitch_ReadsTheNewNameWhenTheJobEnds(
	t *testing.T,
) {
	queues := make(chan download.QueueDTO, 1)
	queues <- download.QueueDTO{Jobs: []download.JobDTO{{
		ID: "job-1", Stage: "done", Namespace: "github.com/user/old", SwitchTo: testNS, FinishedAt: new(time.Time{}),
	}}}
	close(queues)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	f := &fakeDaemon{
		t: t, wsHold: hold, jobID: "job-1", queues: queues,
		runtimeDetail: `{"namespace":"` + testNS + `","state":"ready","last_return":{"method":"_update","outcome":"success"}}`,
	}

	out, err := runCLI(t, f, "json", "switch", testNS, "nightly")

	require.NoError(t, err)
	run := output.Run{}
	require.NoError(t, json.Unmarshal([]byte(out), &run), out)
	assert.Equal(t, "switch", run.Method)
	assert.Equal(t, "success", run.Outcome)
	assert.Equal(t, "ready", run.State)
	assert.Equal(t, []string{switchRequest}, f.recorded())
}

func TestSwitch_WithoutARunToFollow(
	t *testing.T,
) {
	testCases := []struct {
		name   string
		status int
		args   []string
		want   string
	}{
		{name: "nothing installed", status: http.StatusOK, args: []string{"switch", testNS, "nightly"}, want: "switched, nothing of it is installed"},
		{name: "not waited for", status: http.StatusAccepted, args: []string{"switch", testNS, "nightly", "--detach"}, want: "started, not waiting"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDaemon{t: t, mutationStatus: tc.status}

			out, err := runCLI(t, f, "json", tc.args...)

			require.NoError(t, err)
			assert.Contains(t, out, tc.want)
			assert.Equal(t, []string{switchRequest}, f.recorded())
		})
	}
}

func TestSwitch_RefusesWhatItCantSend(
	t *testing.T,
) {
	testCases := []struct {
		name string
		args []string
	}{
		{name: "no version", args: []string{"switch", testNS}},
		{name: "a namespace that is none", args: []string{"switch", "app", "nightly"}},
		{name: "a value without a name", args: []string{"switch", testNS, "nightly", "--data", "80"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeDaemon{t: t}

			_, err := runCLI(t, f, "json", tc.args...)

			require.Error(t, err)
			assert.Empty(t, f.recorded())
		})
	}
}
