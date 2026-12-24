package libs_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
)

func TestErrResponse_MatchesContract(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		example string
		body    libs.ErrResponse
	}{
		{"names the arrows it is about", "error", libs.ErrResponse{
			Error:  "other arrows depend on this arrow",
			Code:   "dependents_exist",
			Detail: map[string]any{"namespaces": []string{"github.com/acme/site@stable"}},
		}},
		{"has a code and no detail", "error_without_detail", libs.ErrResponse{
			Error:     "not found",
			Code:      "not_found",
			Namespace: "github.com/acme/site@stable",
		}},
		{"has no code", "error_without_code", libs.ErrResponse{
			Error: "body must be a json object with a q field",
		}},
		{"names the method", "error_method_running", libs.ErrResponse{
			Error:     "another method is already running beside the arrow",
			Code:      "method_running",
			Detail:    map[string]any{"method": "backup"},
			Namespace: "github.com/acme/game@stable",
		}},
		{"names what was removed", "error_extension_removal_failed", libs.ErrResponse{
			Error: "an extension could not be removed",
			Code:  "extension_removal_failed",
			Detail: map[string]any{
				"namespaces": []string{"github.com/acme/crowbar-linear@stable"},
				"removed":    []string{"github.com/acme/crowbar-jira@stable"},
				"message":    "exit status 1",
			},
			Namespace: "github.com/char2cs/crowbar@stable",
		}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			contractexample.ContractExample(t, "../v0/dto/testdata/contract/"+tc.example+".json", tc.body)
		})
	}
}
