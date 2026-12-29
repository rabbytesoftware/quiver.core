package libs_test

import (
	"testing"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs"
	"github.com/rabbytesoftware/quiver.core/tests/contractexample"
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
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			contractexample.ContractExample(t, "../v0/dto/testdata/contract/"+tc.example+".json", tc.body)
		})
	}
}
