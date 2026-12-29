package errors_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
	"github.com/rabbytesoftware/quiver.core/internal/engine/manifold/resolver"
)

type description struct {
	code     string
	sentence string
	detail   map[string]any
}

func describe(
	err error,
) description {
	code, sentence, detail := apperrors.Describe(err)
	return description{code, sentence, detail}
}

func TestDescribe_NamedErrors(
	t *testing.T,
) {
	testCases := map[string]struct {
		err      error
		code     string
		sentence string
	}{
		"ErrStateUnreadable": {
			apperrors.ErrStateUnreadable, "state_unreadable", "the state of this arrow can't be read; remove the arrow and add it again",
		},
		"ErrNotFound":             {apperrors.ErrNotFound, "not_found", "not found"},
		"ErrAlreadyExists":        {apperrors.ErrAlreadyExists, "already_exists", "already exists"},
		"ErrStateViolation":       {apperrors.ErrStateViolation, "state_violation", "state violation"},
		"ErrMethodNotFound":       {apperrors.ErrMethodNotFound, "method_not_found", "method not found"},
		"ErrFetchFailed":          {apperrors.ErrFetchFailed, "fetch_failed", "fetch failed"},
		"ErrInvalidNamespace":     {apperrors.ErrInvalidNamespace, "invalid_namespace", "invalid namespace"},
		"ErrDependentsExist":      {apperrors.ErrDependentsExist, "dependents_exist", "other arrows depend on this arrow"},
		"ErrPlatformNotSupported": {apperrors.ErrPlatformNotSupported, "platform_not_supported", "no target for the current platform"},
		"ErrMissingVariable":      {apperrors.ErrMissingVariable, "missing_variable", "required variable not provided"},
		"ErrReservedVariable":     {apperrors.ErrReservedVariable, "reserved_variable", "variable is reserved by quiver and cannot be set"},
		"ErrInvalidConfig":        {apperrors.ErrInvalidConfig, "invalid_config", "invalid config"},
		"ErrInvalidManifest":      {apperrors.ErrInvalidManifest, "invalid_manifest", "invalid manifest"},
		"ErrChannelNotFound":      {apperrors.ErrChannelNotFound, "channel_not_found", "channel not found"},
		"ErrInvalidPairingCode":   {apperrors.ErrInvalidPairingCode, "invalid_pairing_code", "invalid or expired pairing code"},
		"ErrUnauthorized":         {apperrors.ErrUnauthorized, "unauthorized", "unauthorized"},
		"ErrFolderInUse":          {apperrors.ErrFolderInUse, "folder_in_use", "the folder of this arrow can't be moved; close every program that uses it and try again"},
		"ErrNoSurface":            {apperrors.ErrNoSurface, "no_surface", "arrow has no open surface"},
		"ErrOutputNotFound":       {apperrors.ErrOutputNotFound, "output_not_found", "method has no output"},
		"ErrExtensionNotAccepted": {
			apperrors.ErrExtensionNotAccepted, "extension_not_accepted", "the extended arrow doesn't accept this extension",
		},
		"ErrExtensionRemovalFailed": {apperrors.ErrExtensionRemovalFailed, "extension_removal_failed", "an extension could not be removed"},
		"ErrExtensionParentMissing": {
			apperrors.ErrExtensionParentMissing, "extension_parent_missing", "the arrow this one extends isn't installed or is being changed right now",
		},
		"ErrExecutionSuperseded": {apperrors.ErrExecutionSuperseded, "execution_superseded", "internal error"},
	}
	named := map[string]string{}
	for name, tc := range testCases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, description{code: tc.code, sentence: tc.sentence}, describe(tc.err))
		})
		named[tc.code] = name
	}
	assert.ElementsMatch(t, declaredErrors(t), slices.Collect(maps.Values(named)), "every error has a row and a code of its own")
}

func declaredErrors(
	t *testing.T,
) []string {
	t.Helper()
	sources, err := filepath.Glob("*.go")
	require.NoError(t, err)

	names := []string{}
	for _, source := range sources {
		if !strings.HasSuffix(source, "_test.go") {
			names = append(names, errorsIn(t, source)...)
		}
	}
	require.NotEmpty(t, names)
	return names
}

func errorsIn(
	t *testing.T,
	source string,
) []string {
	t.Helper()
	content, err := os.ReadFile(source)
	require.NoError(t, err)
	file, err := parser.ParseFile(token.NewFileSet(), source, content, parser.SkipObjectResolution)
	require.NoError(t, err)

	names := []string{}
	ast.Inspect(file, func(node ast.Node) bool {
		names = append(names, errorNamesOf(node)...)
		_, isFunction := node.(*ast.FuncDecl)
		return !isFunction
	})
	return names
}

func errorNamesOf(
	node ast.Node,
) []string {
	spec, ok := node.(*ast.ValueSpec)
	if !ok {
		return nil
	}
	names := []string{}
	for _, name := range spec.Names {
		if strings.HasPrefix(name.Name, "Err") {
			names = append(names, name.Name)
		}
	}
	return names
}

func TestDescribe_WrappedErrors(
	t *testing.T,
) {
	needed := []domain.Namespace{"github.com/acme/site@stable"}
	namespaces := map[string]any{"namespaces": []string{"github.com/acme/site@stable"}}
	testCases := []struct {
		name string
		err  error
		want description
	}{
		{
			"an error nobody named",
			errors.New("unexpected"),
			description{code: "internal", sentence: "internal error"},
		},
		{
			"a cyclic dependency",
			fmt.Errorf("sync: %w", deptree.ErrCyclicDependency),
			description{code: "cyclic_dependency", sentence: "cyclic dependency"},
		},
		{
			"context stays out of the sentence",
			fmt.Errorf("catalog: %w", apperrors.ErrNotFound),
			description{code: "not_found", sentence: "not found"},
		},
		{
			"a repository too large says so",
			fmt.Errorf("add: %w: %w", apperrors.ErrFetchFailed, resolver.ErrRepositoryTooLarge),
			description{code: "fetch_failed", sentence: "fetch failed: the repository is too large"},
		},
		{
			"a manifest too large says so",
			fmt.Errorf("add: %w: %w", apperrors.ErrFetchFailed, resolver.ErrManifestTooLarge),
			description{code: "fetch_failed", sentence: "fetch failed: the manifest is too large"},
		},
		{
			"a state violation says why",
			fmt.Errorf("uninstall: %w", apperrors.NewStateViolation("stop", "ready")),
			description{code: "state_violation", sentence: "cannot stop: arrow is ready"},
		},
		{
			"a reserved variable is named",
			fmt.Errorf("install: %w: %q", apperrors.ErrReservedVariable, "WORKDIR"),
			description{
				code:     "reserved_variable",
				sentence: `install: variable is reserved by quiver and cannot be set: "WORKDIR"`,
			},
		},
		{
			"a missing variable is named",
			fmt.Errorf("start: %w: %q", apperrors.ErrMissingVariable, "SERVER_NAME"),
			description{code: "missing_variable", sentence: `start: required variable not provided: "SERVER_NAME"`},
		},
		{
			"a channel is named",
			fmt.Errorf("switch channel: channel foo: %w", apperrors.ErrChannelNotFound),
			description{
				code:     "channel_not_found",
				sentence: "switch channel: channel foo: channel not found",
			},
		},
		{
			"a setting is named",
			fmt.Errorf("patch config: %w: %s", apperrors.ErrInvalidConfig, "logger.level"),
			description{
				code:     "invalid_config",
				sentence: "patch config: invalid config: logger.level",
			},
		},
		{
			"the arrows it is about are in the detail",
			fmt.Errorf("remove: %w", apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, needed)),
			description{
				code:     "dependents_exist",
				sentence: "other arrows depend on this arrow", detail: namespaces,
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(
			t *testing.T,
		) {
			assert.Equal(t, tc.want, describe(tc.err))
		})
	}
}
