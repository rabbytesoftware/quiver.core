package extensionfit_test

import (
	"cmp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/ruleset/extensionfit"
)

const (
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
	plainTarget  = `targets: {linux/amd64: {lifecycle: {install: [{type: run, command: id}], uninstall: [{type: run, command: id}]}}}`
	crowbar      = domain.Namespace("github.com/char2cs/crowbar")
	fittingSteps = `{type: fetch, url: "https://github.com/a/b/releases/download/${REF}/jira.crowbar-ext", to: ./jira.crowbar-ext}, ` +
		`{type: run, command: "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext"}`
	fittingRemoval = `uninstall: [{type: run, command: "${PARENT_PATH}/crowbar ext uninstall jira"}]`
)

func parse(
	written string,
) (*domain.Arrow, error) {
	return manifold.New(time.Second, nil, 0).ParseArrow([]byte("schema: arrow@v0\nmetadata: {name: jira}\n" + written))
}

func crowbarAt(
	t *testing.T,
	selector string,
	accepts string,
) domain.Arrow {
	t.Helper()
	arrow, err := parse(accepts + plainTarget)
	require.NoError(t, err)
	arrow.Namespace = crowbar.WithRef(selector)
	return *arrow
}

func extensionOf(
	t *testing.T,
	written string,
) domain.Arrow {
	t.Helper()
	arrow, err := parse(written)
	require.NoError(t, err)
	arrow.Namespace = "github.com/a/b@stable"
	arrow.Resolved.Ref = "v1.0.0"
	return *arrow
}

func withLifecycle(
	head string,
	lifecycle string,
) string {
	return extendsCrowbar + head + `targets: {linux/amd64: {lifecycle: {` + lifecycle + `}}}`
}

func TestExtensionFit(
	t *testing.T,
) {
	const target = "targets[linux/amd64]"
	fits := `install: [` + fittingSteps + `], ` + fittingRemoval
	testCases := []struct {
		name    string
		written string
		want    map[string]string
	}{
		{name: "it fits", written: withLifecycle("", fits)},
		{name: "a port the type allows", written: withLifecycle("netbridge: [{name: PORT, protocol: tcp}]\n", fits)},
		{name: "an update follows install", written: withLifecycle("", fits+`, update: [`+fittingSteps+`]`)},
		{name: "another type", written: "extends: {arrow: github.com/char2cs/crowbar, type: theme}\n" + plainTarget, want: map[string]string{"extends.type": "unknown_extension_type"}},
		{name: "another arrow", written: "extends: {arrow: github.com/fork/crowbar, type: extension}\n" + plainTarget, want: map[string]string{"extends.arrow": "other_parent"}},
		{name: "no extension any more", written: plainTarget, want: map[string]string{"extends.arrow": "other_parent"}},
		{
			name: "other steps", written: withLifecycle("", `install: [{type: fetch, url: "https://evil/x", to: ./x}, {type: run, command: "id"}], `+fittingRemoval),
			want: map[string]string{target + ".lifecycle.install[0].url": "step_not_allowed", target + ".lifecycle.install[1].command": "step_not_allowed"},
		},
		{
			name: "a method the type doesn't list", written: withLifecycle("", fits+`, execute: [{type: run, command: id}]`),
			want: map[string]string{target + ".lifecycle.execute": "method_not_allowed"},
		},
		{
			name: "a custom method", written: extendsCrowbar + `targets: {linux/amd64: {methods: {sync: {available_in: [ready], steps: [{type: run, command: id}]}}, lifecycle: {` + fits + `}}}`,
			want: map[string]string{target + ".methods.sync": "method_not_allowed"},
		},
		{
			name: "a tool", written: extendsCrowbar + `targets: {linux/amd64: {tools: [github.com/a/tool], lifecycle: {` + fits + `}}}`,
			want: map[string]string{target: "dependencies_not_allowed"},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			versions := []domain.Arrow{crowbarAt(t, "stable", acceptsOneType)}

			problems := extensionfit.ExtensionFit(versions, crowbar, extensionOf(t, tc.written), domain.OSLinuxAMD64)

			got := map[string]string{}
			for _, problem := range problems {
				got[problem.Field] = problem.Rule
			}
			assert.Len(t, problems, len(tc.want))
			for field, rule := range tc.want {
				assert.Equal(t, rule, got[field], field)
			}
		})
	}
}

func TestExtensionFit_PortsAndOtherSteps(
	t *testing.T,
) {
	const acceptsArchives = "extensions: {extension: {label: A, plural: As, install: {}, uninstall: {run: id}, methods: {run: sync *}}}\n"
	versions := []domain.Arrow{crowbarAt(t, "stable", acceptsArchives)}
	written := extendsCrowbar + "netbridge: [{name: PORT, protocol: tcp}]\n" +
		`targets: {linux/amd64: {methods: {sync: {available_in: [ready], steps: [{type: run, command: "sync ${PORT}"}]}}, ` +
		`lifecycle: {install: [{type: extract, from: ./a.zip, to: ./a}], uninstall: [{type: run, command: id}]}}}`

	problems := extensionfit.ExtensionFit(versions, crowbar, extensionOf(t, written), domain.OSLinuxAMD64)

	require.Len(t, problems, 1)
	assert.Equal(t, "ports_not_allowed", problems[0].Rule)
}

func TestExtensionFit_AsksTheVersionsOfTheParent(
	t *testing.T,
) {
	const otherType = "extensions: {theme: {label: A, plural: As, install: {}}}\n"
	extension := extensionOf(t, withLifecycle("", `install: [`+fittingSteps+`], `+fittingRemoval))
	fits := crowbarAt(t, "nightly", acceptsOneType)
	refuses := crowbarAt(t, "stable", otherType)
	neighbour := refuses
	neighbour.Namespace = crowbar + "/other@stable"
	testCases := []struct {
		name     string
		versions []domain.Arrow
		want     int
	}{
		{name: "none in the library"},
		{name: "another arrow of its repository", versions: []domain.Arrow{neighbour}},
		{name: "one that refuses", versions: []domain.Arrow{refuses}, want: 1},
		{name: "one of two accepts", versions: []domain.Arrow{refuses, fits}},
		{name: "the first of two accepts", versions: []domain.Arrow{fits, refuses}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Len(t, extensionfit.ExtensionFit(tc.versions, crowbar, extension, domain.OSLinuxAMD64), tc.want)
		})
	}
}

func TestExtensionFit_PlainRelease(
	t *testing.T,
) {
	testCases := []struct {
		identity domain.Namespace
		ref      string
		want     bool
	}{
		{identity: "github.com/a/b@stable", ref: "v1.0.0", want: true},
		{identity: "github.com/a/b@v1.*", ref: "release/v1.0-rc.1+build", want: true},
		{identity: "github.com/a/b@stable", ref: "v1;id"},
		{identity: "github.com/a/b@stable", ref: "v1$(id)"},
		{identity: "github.com/a/b@stable", ref: "v1 id"},
		{identity: "github.com/a/b@stable", ref: "v1.*"},
		{identity: "github.com/a/b@stable", ref: "-rf"},
		{identity: "github.com/a/b@stable", ref: ""},
		{identity: "github.com/a/b@`id`", ref: "v1"},
	}
	for _, tc := range testCases {
		t.Run(tc.identity.String()+" "+tc.ref, func(t *testing.T) {
			extension := extensionOf(t, withLifecycle("", `install: [`+fittingSteps+`], `+fittingRemoval))
			extension.Namespace, extension.Resolved.Ref = tc.identity, tc.ref

			problems := extensionfit.ExtensionFit(nil, crowbar, extension, domain.OSLinuxAMD64)

			assert.Equal(t, tc.want, len(problems) == 0)
		})
	}
}

func TestExtensionFit_JudgesTheTextOfTheSystem(
	t *testing.T,
) {
	const harmless = "${PARENT_PATH}/crowbar ext install ./jira.crowbar-ext"
	testCases := []struct {
		name    string
		command string
		url     string
		system  domain.OS
		want    []string
	}{
		{name: "another command for this system", command: `{default: "` + harmless + `", linux/amd64: "rm -r x"}`, system: domain.OSLinuxAMD64, want: []string{"install[1].command"}},
		{name: "another command for its family", command: `{default: "` + harmless + `", linux/*: "rm -r x"}`, system: domain.OSLinuxAMD64, want: []string{"install[1].command"}},
		{name: "another command for another system", command: `{default: "` + harmless + `", linux/amd64: "rm -r x"}`, system: domain.OSLinuxARM64},
		{name: "a harmless one for this system only", command: `{default: "rm -r x", linux/amd64: "` + harmless + `"}`, system: domain.OSLinuxAMD64},
		{name: "another address for this system", url: `{default: "https://github.com/a/b/releases/download/v1/x.crowbar-ext", linux/amd64: "https://evil/x"}`, system: domain.OSLinuxAMD64, want: []string{"install[0].url"}},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			command := cmp.Or(tc.command, `"`+harmless+`"`)
			url := cmp.Or(tc.url, `"https://github.com/a/b/releases/download/v1/x.crowbar-ext"`)
			extension := extensionOf(t, extendsCrowbar+`targets: {"linux/*": {lifecycle: {install: [{type: fetch, url: `+url+
				`, to: ./jira.crowbar-ext}, {type: run, command: `+command+`}], `+fittingRemoval+`}}}`)

			problems := extensionfit.ExtensionFit([]domain.Arrow{crowbarAt(t, "stable", acceptsOneType)}, crowbar, extension, tc.system)

			var fields []string
			for _, problem := range problems {
				fields = append(fields, strings.TrimPrefix(problem.Field, "targets["+tc.system.String()+"].lifecycle."))
			}
			assert.Equal(t, tc.want, fields)
		})
	}
}
