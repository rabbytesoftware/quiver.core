package v0_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
)

const orderedMethods = `schema: "arrow@v0"
metadata:
  name: ordered
  description: Methods in an order of their own
targets:
  _common:
    methods:
      zip: &method
        available_in: [ready]
        steps:
          - type: run
            title: Run it
            command: echo it
            timeout: 1m
      restore: *method
      backup: *method
  linux/amd64:
    lifecycle:
      install: []
      uninstall: []
    methods:
      seed: *method
      migrate: *method
      backup: *method
      verify: *method
      audit: *method
  darwin/*:
    base: _common
    lifecycle:
      install: []
      uninstall: []
    methods:
      seed: *method
      backup: *method
      audit: *method
  windows/*:
    lifecycle:
      install: []
      uninstall: []
    methods:
      seed: *method
      <<: [{zip: *method, seed: *method}, {audit: *method}]
      check: *method
  linux/arm64:
    lifecycle:
      install: []
      uninstall: []
`

func TestSelectTarget_MethodOrder(
	t *testing.T,
) {
	tests := []struct {
		name string
		os   domain.OS
		want []string
	}{
		{name: "as written", os: domain.OSLinuxAMD64, want: []string{"seed", "migrate", "backup", "verify", "audit"}},
		{name: "the base target's first", os: domain.OSDarwinARM64, want: []string{"zip", "restore", "backup", "seed", "audit"}},
		{name: "through a yaml merge", os: domain.OSWindowsAMD64, want: []string{"seed", "zip", "audit", "check"}},
		{name: "no methods", os: domain.OSLinuxARM64},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, targets, err := v0.Map([]byte(orderedMethods))
			require.NoError(t, err)
			target, err := v0.SelectTarget(targets, tt.os)
			require.NoError(t, err)
			assert.Equal(t, tt.want, target.MethodOrder)
			assert.Len(t, target.Methods, len(tt.want))
		})
	}
}

func TestMap_MethodsThatAreNotAMapping(
	t *testing.T,
) {
	_, _, err := v0.Map([]byte("schema: \"arrow@v0\"\ntargets:\n  linux/amd64:\n    methods: [backup]\n"))

	require.Error(t, err)
}
