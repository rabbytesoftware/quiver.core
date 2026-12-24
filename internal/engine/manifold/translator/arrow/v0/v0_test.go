package v0_test

import (
	_ "embed"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xeipuuv/gojsonschema"
	"gopkg.in/yaml.v3"

	v0 "github.com/rabbytesoftware/quiver.core/internal/engine/manifold/translator/arrow/v0"
)

//go:embed testdata/schema_before_extensions.json
var schemaBeforeExtensions []byte

const (
	wholeArrow = "schema: arrow@v0\nmetadata: {name: jira}\ntargets: {\"*\": {}}\n"
	extends    = "extends: {arrow: github.com/char2cs/crowbar, type: theme}\n"
	extensions = "extensions: {theme: {label: Theme, plural: Themes, install: {run: add *}}}\n"
)

func fitsSchema(
	t *testing.T,
	schema []byte,
	manifest string,
) bool {
	t.Helper()
	var read map[string]any
	require.NoError(t, yaml.Unmarshal([]byte(manifest), &read))
	written, err := json.Marshal(read)
	require.NoError(t, err)
	result, err := gojsonschema.Validate(gojsonschema.NewBytesLoader(schema), gojsonschema.NewBytesLoader(written))
	require.NoError(t, err)
	return result.Valid()
}

func TestSchema_BeforeExtensions_RefusesBothKeys(
	t *testing.T,
) {
	testCases := []struct {
		name       string
		manifest   string
		wantBefore bool
	}{
		{name: "a whole arrow", manifest: wholeArrow, wantBefore: true},
		{name: "an extension", manifest: wholeArrow + extends},
		{name: "a parent", manifest: wholeArrow + extensions},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantBefore, fitsSchema(t, schemaBeforeExtensions, tc.manifest))
			assert.True(t, fitsSchema(t, v0.New().Schema(), tc.manifest))
		})
	}
}

func TestSchema_ExtensionKeys(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		written string
		want    bool
	}{
		{
			name:    "every key of a type",
			written: "extensions: {theme: {label: a, plural: b, install: {fetch: a, run: [b, c]}, update: {}, uninstall: {}, execute: {}, stop: {}, methods: {}, allow: [ports, dependencies]}}\n",
			want:    true,
		},
		{name: "no type", written: "extends: {arrow: github.com/char2cs/crowbar}\n"},
		{name: "no arrow", written: "extends: {type: theme}\n"},
		{name: "a key extends does not have", written: "extends: {arrow: a, type: b, version: c}\n"},
		{name: "no types", written: "extensions: {}\n"},
		{name: "no install", written: "extensions: {theme: {label: a, plural: b}}\n"},
		{name: "no label", written: "extensions: {theme: {plural: b, install: {}}}\n"},
		{name: "no plural", written: "extensions: {theme: {label: a, install: {}}}\n"},
		{name: "a method no arrow has", written: "extensions: {theme: {label: a, plural: b, install: {}, preinstalled: {}}}\n"},
		{name: "a step that needs no entry", written: "extensions: {theme: {label: a, plural: b, install: {extract: a}}}\n"},
		{name: "an empty list", written: "extensions: {theme: {label: a, plural: b, install: {run: []}}}\n"},
		{name: "a text for each platform", written: "extensions: {theme: {label: a, plural: b, install: {run: {linux/amd64: a}}}}\n"},
		{name: "something else to allow", written: "extensions: {theme: {label: a, plural: b, install: {}, allow: [expose]}}\n"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, fitsSchema(t, v0.New().Schema(), wholeArrow+tc.written))
		})
	}
}
