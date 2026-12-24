package shelltext

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWriter_WhatANameBecomesWhereItStands(
	t *testing.T,
) {
	carried := map[string]string{"QUIVER_TEXT_0": "${REF}", "REF": "${REF}"}
	testCases := []struct {
		name string
		at   kind
		ref  string
		want string
		env  map[string]string
	}{
		{"a value", command, "FOLDER", "/quiver", map[string]string{}},
		{"kept in a command", command, "REF", `"${QUIVER_TEXT_0}"`, carried},
		{"kept in backticks", backtick, "REF", `"${QUIVER_TEXT_0}"`, carried},
		{"kept in double quotes", double, "REF", "${QUIVER_TEXT_0}", carried},
		{"kept in arithmetic", arithmetic, "REF", "${QUIVER_TEXT_0}", carried},
		{"kept in a document", document, "REF", "${QUIVER_TEXT_0}", carried},
		{"kept in single quotes", single, "REF", "${REF}", map[string]string{"REF": "${REF}"}},
		{"without a value", command, "OTHER", `"${QUIVER_TEXT_0}"`, map[string]string{"QUIVER_TEXT_0": "${OTHER}", "OTHER": "${OTHER}"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			w := &writer{
				reader: &reader{frames: []frame{{kind: tc.at}}},
				vars:   map[string]string{"FOLDER": "/quiver", "REF": "v1;reboot"},
				kept:   []string{"REF"},
				env:    map[string]string{},
			}

			w.carry(tc.ref, "QUIVER_TEXT_0")

			assert.Equal(t, tc.want, w.textOf(tc.ref, "QUIVER_TEXT_0"))
			assert.Equal(t, tc.env, w.env)
		})
	}
}

func TestWriter_ThePlainNameOfAVariableCounts(
	t *testing.T,
) {
	for _, names := range [][]string{{"DIR", "DIR:-/"}, {"DIR:-/", "DIR"}} {
		w := &writer{reader: &reader{frames: []frame{{kind: single}}}, env: map[string]string{}}
		for _, name := range names {
			w.carry(name, "")
		}

		assert.Equal(t, map[string]string{"DIR": "${DIR}"}, w.env)
	}
}
