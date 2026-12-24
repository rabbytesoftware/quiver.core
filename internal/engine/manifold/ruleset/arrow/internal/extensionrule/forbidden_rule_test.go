package extensionrule_test

import (
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/domain/runtime/step"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/aerrors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/arrow/internal/extensionrule"
)

const (
	name    = "schema: arrow@v0\nmetadata: {name: jira}\n"
	extends = "extends: {arrow: github.com/char2cs/crowbar, type: extension}\n"
	fetch   = `{type: fetch, url: "https://a/b", to: ./b}`
)

func onLinux(
	targetExtras string,
	install string,
) string {
	return `targets: {linux/amd64: {` + targetExtras + `lifecycle: {install: [` + install + `], uninstall: [{type: run, command: id}]}}}`
}

func TestForbiddenRule_Manifests(
	t *testing.T,
) {
	const (
		first = "targets[linux/amd64].install[0]"
		never = "no extension may have this"
	)
	refused := func(field, rule, message string) aerrors.RuleErrors {
		return aerrors.RuleErrors{{Field: field, Rule: rule, Message: message}}
	}
	testCases := []struct {
		name    string
		written string
		want    aerrors.RuleErrors
	}{
		{name: "nothing forbidden", written: extends + onLinux("", fetch)},
		{name: "a port, which its parent may allow", written: extends + "netbridge: [{name: PORT, protocol: tcp}]\n" + onLinux("", fetch)},
		{name: "a tool, which its parent may allow", written: extends + onLinux("tools: [github.com/acme/tool], ", fetch)},
		{name: "the same parts in a whole arrow", written: "variables: [{name: TOKEN}]\n" + onLinux("", `{type: run, elevated: true, command: id}, {type: fetch, url: "https://a/b", to: /b}`)},
		{name: "variables", written: extends + "variables: [{name: TOKEN}]\n" + onLinux("", fetch), want: refused("extends", "variables_not_allowed", never)},
		{
			name:    "extensions of its own",
			written: extends + "extensions: {theme: {label: a, plural: b, install: {}}}\n" + onLinux("", fetch),
			want:    refused("extends", "extensions_not_allowed", never),
		},
		{
			name:    "a port without a plain name",
			written: extends + "netbridge: [{name: \"x}; id\", protocol: tcp}]\n" + onLinux("", fetch),
			want:    refused("extends", "ports_not_allowed", never),
		},
		{name: "expose", written: extends + onLinux("expose: {cli: [{name: jira, path: auto}]}, ", fetch), want: refused("extends", "expose_not_allowed", never)},
		{
			name:    "a preinstalled step",
			written: extends + "targets: {linux/amd64: {lifecycle: {preinstalled: [{type: run, command: id}], install: [" + fetch + "], uninstall: [{type: run, command: id}]}}}",
			want:    refused("targets[linux/amd64].preinstalled", "method_not_allowed", never),
		},
		{name: "elevated", written: extends + onLinux("", `{type: run, elevated: true, command: id}`), want: refused(first, "elevated_not_allowed", never+`: "id"`)},
		{name: "ui", written: extends + onLinux("", `{type: run, ui: {static: web}, command: id}`), want: refused(first, "ui_not_allowed", never+`: "id"`)},
		{name: "a download into the folder above", written: extends + onLinux("", `{type: fetch, url: "https://a/b", to: ../x}`), want: refused(first, "outside_folder", never+`: "../x"`)},
		{name: "a download to a full path", written: extends + onLinux("", `{type: fetch, url: "https://a/b", to: /x}`), want: refused(first, "outside_folder", never+`: "/x"`)},
		{name: "an archive into the folder above", written: extends + onLinux("", `{type: extract, from: ./a, to: ../x}`), want: refused(first, "outside_folder", never+`: "../x"`)},
		{name: "an app into the folder above", written: extends + onLinux("", `{type: portable, from: ./a, to: ../x}`), want: refused(first, "outside_folder", never+`: "../x"`)},
		{
			name:    "a step of a custom method",
			written: extends + `targets: {linux/amd64: {methods: {sync: {available_in: [ready], steps: [` + fetch + `, {type: run, elevated: true, command: id}]}}}}`,
			want:    refused("targets[linux/amd64].sync[1]", "elevated_not_allowed", never+`: "id"`),
		},
		{
			name:    "on another system than this one",
			written: extends + `targets: {windows/arm64: {lifecycle: {install: [{type: run, elevated: true, command: id}], uninstall: [{type: run, command: id}]}}}`,
			want:    refused("targets[windows/arm64].install[0]", "elevated_not_allowed", never+`: "id"`),
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := manifold.New(time.Second, nil, 0).ParseArrow([]byte(name + tc.written))

			broken, _ := errors.AsType[aerrors.RuleErrors](err)
			assert.Equal(t, tc.want, broken)
			assert.Equal(t, tc.want != nil, err != nil)
		})
	}
}

func TestForbiddenRule_ParentsFolder_IsNoManifest(
	t *testing.T,
) {
	_, err := manifold.New(time.Second, nil, 0).ParseArrow(
		[]byte(name + extends + onLinux("", `{type: fetch, url: "https://a/b", to: "${PARENT_PATH}/x"}`)),
	)

	broken, _ := errors.AsType[aerrors.RuleErrors](err)
	require.Len(t, broken, 2)
	assert.ElementsMatch(t, []string{"outside_folder", "unresolved_variable"}, []string{broken[0].Rule, broken[1].Rule})
}

func TestForbiddenRule_Validate_EverySystemOnce(
	t *testing.T,
) {
	elevated := domain.Target{Lifecycle: domain.TargetLifecycle{Install: step.StepList{step.NewRunStep("", "id", true, "", true)}}}
	extension := &domain.Arrow{
		Extends:   &domain.Extends{Arrow: "github.com/char2cs/crowbar", Type: "theme"},
		Variables: []domain.Variable{{Name: "TOKEN"}},
		Targets:   map[domain.OS]domain.Target{domain.OSWindowsAMD64: elevated, domain.OSLinuxAMD64: elevated},
	}

	assert.Equal(t, aerrors.RuleErrors{
		{Field: "extends", Rule: "variables_not_allowed", Message: "no extension may have this"},
		{Field: "targets[linux/amd64].install[0]", Rule: "elevated_not_allowed", Message: `no extension may have this: "id"`},
		{Field: "targets[windows/amd64].install[0]", Rule: "elevated_not_allowed", Message: `no extension may have this: "id"`},
	}, extensionrule.ForbiddenRule{}.Validate(extension))
}
