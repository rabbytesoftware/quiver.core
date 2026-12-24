package contractexample_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/internal/contractexample"
)

type body struct {
	Name string `json:"name"`
}

type recordingTB struct {
	testing.TB
	failed bool
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Errorf(
	string,
	...any,
) {
	r.failed = true
}

func (r *recordingTB) FailNow() {
	runtime.Goexit()
}

func fails(
	t *testing.T,
	path string,
	produced any,
) bool {
	t.Helper()
	recorder := &recordingTB{TB: t}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		contractexample.ContractExample(recorder, path, produced)
	}()
	<-finished
	return recorder.failed
}

func TestContractExample_Compares(
	t *testing.T,
) {
	testCases := []struct {
		name     string
		example  string
		produced any
		want     bool
	}{
		{"the same text passes", "{\n  \"name\": \"crowbar\"\n}\n", body{Name: "crowbar"}, false},
		{"another value fails", "{\n  \"name\": \"blender\"\n}\n", body{Name: "crowbar"}, true},
		{"another layout fails", "{\"name\":\"crowbar\"}", body{Name: "crowbar"}, true},
		{"a value json cannot hold fails", "{}\n", make(chan int), true},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(contractexample.RewriteVariable, "")
			path := filepath.Join(t.TempDir(), "example.json")
			require.NoError(t, os.WriteFile(path, []byte(tc.example), 0o600))

			assert.Equal(t, tc.want, fails(t, path, tc.produced))
		})
	}
}

func TestContractExample_MissingExampleFails(
	t *testing.T,
) {
	t.Setenv(contractexample.RewriteVariable, "")

	assert.True(t, fails(t, filepath.Join(t.TempDir(), "absent.json"), body{Name: "crowbar"}))
}

func TestContractExample_RewritesTheExampleWhenAsked(
	t *testing.T,
) {
	t.Setenv(contractexample.RewriteVariable, "1")
	path := filepath.Join(t.TempDir(), "example.json")

	contractexample.ContractExample(t, path, body{Name: "crowbar"})

	written, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{\n  \"name\": \"crowbar\"\n}\n", string(written))
}
