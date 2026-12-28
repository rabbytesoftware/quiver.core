package health_test

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/v0/dto/health"
)

func TestDTO_JSON_LeavesOutWhatIsNotKnown(
	t *testing.T,
) {
	tests := map[string]health.DTO{
		`{"status":"ok"}`:                                           {Status: "ok"},
		`{"status":"ok","started_by":"0f8b"}`:                       {Status: "ok", StartedBy: "0f8b"},
		`{"status":"starting","reason":"wait","started_by":"0f8b"}`: {Status: "starting", Reason: "wait", StartedBy: "0f8b"},
	}

	for want, answer := range tests {
		t.Run(want, func(
			t *testing.T,
		) {
			got, err := json.Marshal(answer)

			require.NoError(t, err)
			assert.Equal(t, want, string(got))
		})
	}
}
