package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWord_AsWrittenAndWhetherItAssigns(
	t *testing.T,
) {
	tests := map[word]struct {
		written      string
		isAssignment bool
	}{
		{text: "app"}:                 {"app", false},
		{text: "a b", isQuoted: true}: {`"a b"`, false},
		{text: "A=1"}:                 {"A=1", true},
		{text: "=1"}:                  {"=1", false},
		{text: "--a=1"}:               {"--a=1", false},
		{text: "/opt/a=1/app"}:        {"/opt/a=1/app", false},
		{text: "A=1 2", isQuoted: true, isNameRaw: true}: {`"A=1 2"`, true},
		{text: "A=1", isQuoted: true}:                    {`"A=1"`, false},
	}
	for w, want := range tests {
		t.Run(want.written, func(
			t *testing.T,
		) {
			assert.Equal(t, want.written, w.asWritten())
			assert.Equal(t, want.isAssignment, w.isAssignment())
		})
	}
}
