package manifold_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
)

const (
	manifestHead   = "schema: arrow@v0\nmetadata: {name: jira}\n"
	extendsCrowbar = "extends: {arrow: github.com/char2cs/crowbar, type: extension}\n"
	acceptsOneType = `extensions:
  extension:
    label: Extension
    plural: Extensions
    install:
      fetch: https://github.com/*/*/releases/download/*/*.crowbar-ext
      run: ${PARENT_PATH}/crowbar ext install ./*.crowbar-ext
    uninstall:
      run: ${PARENT_PATH}/crowbar ext uninstall *
    allow: [ports]
`
	plainTarget = `targets: {linux/amd64: {lifecycle: {install: [{type: run, command: id}], uninstall: [{type: run, command: id}]}}}`
)

func parse(
	written string,
) (*domain.Arrow, error) {
	return manifold.New(time.Second, nil, 0).ParseArrow([]byte(manifestHead + written))
}

func onLinux(
	steps string,
) string {
	return `targets: {linux/amd64: {lifecycle: {install: [` + steps + `], uninstall: [{type: run, command: id}]}}}`
}

func TestParseArrow_ParentOfExtensions(
	t *testing.T,
) {
	arrow, err := parse(acceptsOneType + plainTarget)

	require.NoError(t, err)
	assert.Equal(t, []domain.ExtensionType{{
		Key: "extension", Label: "Extension", Plural: "Extensions",
		Rules: map[string]domain.StepRule{
			"install": {
				Fetch: []string{"https://github.com/*/*/releases/download/*/*.crowbar-ext"},
				Run:   []string{"${PARENT_PATH}/crowbar ext install ./*.crowbar-ext"},
			},
			"uninstall": {Run: []string{"${PARENT_PATH}/crowbar ext uninstall *"}},
		},
		Allow: []string{"ports"},
	}}, arrow.Extensions)
}

func TestParseArrow_Extension(
	t *testing.T,
) {
	arrow, err := parse(extendsCrowbar + "netbridge: [{name: PORT, protocol: tcp}]\n" + onLinux(
		`{type: fetch, url: "https://a/b", to: "./b-${REF}-${PORT}"}, {type: run, command: "${PARENT_PATH}/crowbar ext install ./b"}`,
	))

	require.NoError(t, err)
	assert.Equal(t, &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "extension"}, arrow.Extends)
}

func TestParseArrow_ExtensionKeys_RefusedBySchema(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		written string
	}{
		{name: "extends without a type", written: "extends: {arrow: github.com/char2cs/crowbar}\n"},
		{name: "extends with another key", written: "extends: {arrow: a/b/c, type: d, ref: e}\n"},
		{name: "no type at all", written: "extensions: {}\n"},
		{name: "a type without install", written: "extensions: {a: {label: A, plural: As}}\n"},
		{name: "a type with an unknown method", written: "extensions: {a: {label: A, plural: As, install: {}, start: {}}}\n"},
		{name: "an unknown allowance", written: "extensions: {a: {label: A, plural: As, install: {}, allow: [expose]}}\n"},
		{name: "a rule for another step", written: "extensions: {a: {label: A, plural: As, install: {extract: x}}}\n"},
		{name: "an empty list of texts", written: "extensions: {a: {label: A, plural: As, install: {run: []}}}\n"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parse(tc.written + plainTarget)

			assert.ErrorContains(t, err, "validation failed")
		})
	}
}

func TestParseArrow_ExtensionKeys_RefusedByRules(
	t *testing.T,
) {
	testCases := []struct {
		name    string
		written string
		field   string
		rule    string
	}{
		{name: "a version of the parent", written: "extends: {arrow: github.com/a/b@stable, type: c}\n" + plainTarget, field: "extends.arrow", rule: "invalid_extends"},
		{name: "a text with two wildcards", written: "extensions: {a: {label: A, plural: As, install: {run: a **}}}\n" + plainTarget, field: "extensions.a.install.run", rule: "invalid_wildcard"},
		{name: "an elevated step", written: extendsCrowbar + onLinux(`{type: run, elevated: true, command: id}`), field: "targets[linux/amd64].lifecycle.install[0].elevated", rule: "elevated_not_allowed"},
		{name: "a download outside", written: extendsCrowbar + onLinux(`{type: fetch, url: "https://a/b", to: ../b}`), field: "targets[linux/amd64].lifecycle.install[0].to", rule: "outside_folder"},
		{name: "a download outside on this system only", written: extendsCrowbar + onLinux(`{type: fetch, url: "https://a/b", to: {default: ./b, linux/amd64: ../b}}`), field: "targets[linux/amd64].lifecycle.install[0].to", rule: "outside_folder"},
		{name: "an app outside on its family of systems", written: extendsCrowbar + onLinux(`{type: portable, from: ./a, to: {default: ./b, "linux/*": /b}}`), field: "targets[linux/amd64].lifecycle.install[0].to", rule: "outside_folder"},
		{name: "elevated on this system only", written: extendsCrowbar + onLinux(`{type: run, command: id, elevated: {default: false, linux/amd64: true}}`), field: "targets[linux/amd64].lifecycle.install[0].elevated", rule: "elevated_not_allowed"},
		{name: "an archive from outside", written: extendsCrowbar + onLinux(`{type: extract, from: /a.zip, to: ./b}`), field: "targets[linux/amd64].lifecycle.install[0].from", rule: "outside_folder"},
		{name: "an app outside", written: extendsCrowbar + onLinux(`{type: portable, from: ./a, to: ../b}`), field: "targets[linux/amd64].lifecycle.install[0].to", rule: "outside_folder"},
		{name: "the parent's folder in an address", written: extendsCrowbar + onLinux(`{type: fetch, url: "https://a/${PARENT_PATH}", to: ./b}`), field: "targets[linux/amd64].url", rule: "unresolved_variable"},
		{name: "the parent's folder in a checksum", written: extendsCrowbar + onLinux(`{type: fetch, url: "https://a/b", to: ./b, checksum: "${PARENT_PATH}"}`), field: "targets[linux/amd64].checksum", rule: "unresolved_variable"},
		{name: "a port of its parent", written: extendsCrowbar + onLinux(`{type: run, command: "${PARENT_PATH}/crowbar ext serve ${APP_PORT}"}`), field: "targets[linux/amd64].command", rule: "unresolved_variable"},
		{name: "the parent's folder without a parent", written: onLinux(`{type: run, command: "${PARENT_PATH}/a"}`), field: "targets[linux/amd64].command", rule: "unresolved_variable"},
		{name: "a variable named like it", written: "variables: [{name: PARENT_PATH, default: a}]\n" + onLinux(`{type: run, command: "${PARENT_PATH}/a"}`), field: "targets[linux/amd64].command", rule: "unresolved_variable"},
		{name: "expose", written: extendsCrowbar + `targets: {linux/amd64: {expose: {cli: [{name: jira, path: auto}]}, lifecycle: {install: [{type: run, command: id}], uninstall: [{type: run, command: id}]}}}`, field: "targets[linux/amd64].expose", rule: "expose_not_allowed"},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parse(tc.written)

			broken, isBroken := errors.AsType[aerrors.RuleErrors](err)
			require.True(t, isBroken, "%v", err)
			require.Len(t, broken, 1)
			assert.Equal(t, tc.field, broken[0].Field)
			assert.Equal(t, tc.rule, broken[0].Rule)
		})
	}
}

func TestParseArrow_ParentPath_NotInPreinstalled(
	t *testing.T,
) {
	_, err := parse(extendsCrowbar +
		`targets: {linux/amd64: {lifecycle: {preinstalled: [{type: run, command: "${PARENT_PATH}/a"}], install: [{type: run, command: id}], uninstall: [{type: run, command: id}]}}}`)

	broken, _ := errors.AsType[aerrors.RuleErrors](err)
	var rules []string
	for _, b := range broken {
		rules = append(rules, b.Rule)
	}
	assert.ElementsMatch(t, []string{"method_not_allowed", "unresolved_variable"}, rules)
}

func TestExtensionFit_ParsedManifests(
	t *testing.T,
) {
	parent, err := parse(acceptsOneType + plainTarget)
	require.NoError(t, err)
	parent.Namespace = "github.com/char2cs/crowbar@stable"
	extension, err := parse(extendsCrowbar + plainTarget)
	require.NoError(t, err)
	extension.Namespace, extension.Resolved.Ref = "github.com/a/b@stable", "v1"

	problems := manifold.ExtensionFit([]domain.Arrow{*parent}, "github.com/char2cs/crowbar", *extension, domain.OSLinuxAMD64)

	require.Len(t, problems, 2)
	assert.Equal(t, "step_not_allowed", problems[0].Rule)
}
