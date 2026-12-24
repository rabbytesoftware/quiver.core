package apierr_test

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs/apierr"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

const appErrorsFolder = "../../../app/errors"

type namedError struct {
	err     error
	status  int
	code    string
	message string
}

func namedErrors() map[string]namedError {
	return map[string]namedError{
		"ErrServiceFailed":             {apperrors.ErrServiceFailed, http.StatusUnprocessableEntity, "service_failed", "a service of the arrow could not be started"},
		"ErrExtensionRemovalFailed":    {apperrors.ErrExtensionRemovalFailed, http.StatusUnprocessableEntity, "extension_removal_failed", "an extension could not be removed"},
		"ErrDependencyFailed":          {apperrors.ErrDependencyFailed, http.StatusInternalServerError, "dependency_failed", "a dependency could not be installed"},
		"ErrExtensionParentMissing":    {apperrors.ErrExtensionParentMissing, http.StatusUnprocessableEntity, "extension_parent_missing", "the arrow this extends is not installed"},
		"ErrExtensionNotAccepted":      {apperrors.ErrExtensionNotAccepted, http.StatusUnprocessableEntity, "extension_not_accepted", "the arrow this extends does not accept it"},
		"ErrVersionNeeded":             {apperrors.ErrVersionNeeded, http.StatusUnprocessableEntity, "version_needed", "other arrows need this version"},
		"ErrArrowRunning":              {apperrors.ErrArrowRunning, http.StatusUnprocessableEntity, "arrow_running", "arrow is running"},
		"ErrMethodRunning":             {apperrors.ErrMethodRunning, http.StatusUnprocessableEntity, "method_running", "another method is already running beside the arrow"},
		"ErrDownloadNotFound":          {apperrors.ErrDownloadNotFound, http.StatusNotFound, "download_not_found", "download not found"},
		"ErrDownloadAlreadyInstalling": {apperrors.ErrDownloadAlreadyInstalling, http.StatusUnprocessableEntity, "download_already_installing", "download is already installing"},
		"ErrDownloadFinished":          {apperrors.ErrDownloadFinished, http.StatusUnprocessableEntity, "download_finished", "download has already ended"},
		"ErrDownloadNotFront":          {apperrors.ErrDownloadNotFront, http.StatusUnprocessableEntity, "download_not_front", "download is not at the front of the queue"},
		"ErrDownloadFailed":            {apperrors.ErrDownloadFailed, http.StatusInternalServerError, "download_failed", "a file could not be downloaded"},
		"ErrChecksumMismatch":          {apperrors.ErrChecksumMismatch, http.StatusInternalServerError, "checksum_mismatch", "a file is not the one the manifest names"},
		"ErrReleaseMoved":              {apperrors.ErrReleaseMoved, http.StatusInternalServerError, "release_moved", "the version changed while it was downloaded"},
		"ErrStepFailed":                {apperrors.ErrStepFailed, http.StatusInternalServerError, "step_failed", "a step of the arrow failed"},
		"ErrInterrupted":               {apperrors.ErrInterrupted, http.StatusInternalServerError, "interrupted", "quiver stopped while the steps ran"},
		"ErrOutputNotFound":            {apperrors.ErrOutputNotFound, http.StatusNotFound, "output_not_found", "method has no output"},
		"ErrSearchWordsRequired":       {apperrors.ErrSearchWordsRequired, http.StatusBadRequest, "search_words_required", "searching inside an arrow needs words"},
		"ErrNotFound":                  {apperrors.ErrNotFound, http.StatusNotFound, "not_found", "not found"},
		"ErrAlreadyExists":             {apperrors.ErrAlreadyExists, http.StatusConflict, "already_exists", "already exists"},
		"ErrStateViolation":            {apperrors.ErrStateViolation, http.StatusUnprocessableEntity, "state_violation", "state violation"},
		"ErrMethodNotFound":            {apperrors.ErrMethodNotFound, http.StatusNotFound, "method_not_found", "method not found"},
		"ErrFetchFailed":               {apperrors.ErrFetchFailed, http.StatusBadGateway, "fetch_failed", "fetch failed"},
		"ErrInvalidNamespace":          {apperrors.ErrInvalidNamespace, http.StatusBadRequest, "invalid_namespace", "invalid namespace"},
		"ErrDependentsExist":           {apperrors.ErrDependentsExist, http.StatusUnprocessableEntity, "dependents_exist", "other arrows depend on this arrow"},
		"ErrPlatformNotSupported":      {apperrors.ErrPlatformNotSupported, http.StatusUnprocessableEntity, "platform_not_supported", "no target for the current platform"},
		"ErrMissingVariable":           {apperrors.ErrMissingVariable, http.StatusUnprocessableEntity, "missing_variable", "required variable not provided"},
		"ErrReservedVariable":          {apperrors.ErrReservedVariable, http.StatusBadRequest, "reserved_variable", "variable is reserved by quiver and cannot be set"},
		"ErrInvalidConfig":             {apperrors.ErrInvalidConfig, http.StatusUnprocessableEntity, "invalid_config", "invalid config"},
		"ErrInvalidManifest":           {apperrors.ErrInvalidManifest, http.StatusUnprocessableEntity, "invalid_manifest", "invalid manifest"},
		"ErrChannelNotFound":           {apperrors.ErrChannelNotFound, http.StatusBadRequest, "channel_not_found", "channel not found"},
		"ErrInvalidPairingCode":        {apperrors.ErrInvalidPairingCode, http.StatusBadRequest, "invalid_pairing_code", "invalid or expired pairing code"},
		"ErrUnauthorized":              {apperrors.ErrUnauthorized, http.StatusUnauthorized, "unauthorized", "unauthorized"},
		"ErrNoSurface":                 {apperrors.ErrNoSurface, http.StatusServiceUnavailable, "no_surface", "arrow has no open surface"},
		"ErrExecutionSuperseded":       {apperrors.ErrExecutionSuperseded, http.StatusInternalServerError, "execution_superseded", "internal error"},
	}
}

func TestFailureOf_NamedErrors(t *testing.T) {
	for name, tc := range namedErrors() {
		t.Run(name, func(t *testing.T) {
			want := apierr.Failure{Status: tc.status, Code: tc.code, Message: tc.message}

			assert.Equal(t, want, apierr.FailureOf(tc.err))
		})
	}
}

func TestFailureOf_EveryAppErrorHasACodeOfItsOwn(t *testing.T) {
	covered := namedErrors()
	seen := map[string]string{}
	for _, name := range declaredErrors(t) {
		named, ok := covered[name]
		require.True(t, ok, "%s has no row in this test", name)

		code := apierr.FailureOf(named.err).Code
		assert.NotEqual(t, "internal", code, "%s has no row in the table", name)
		assert.Empty(t, seen[code], "%s shares the code %s", name, code)
		seen[code] = name
	}
}

func declaredErrors(
	t *testing.T,
) []string {
	t.Helper()
	sources, err := filepath.Glob(filepath.Join(appErrorsFolder, "*.go"))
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

func TestFailureOf_WrappedErrors(t *testing.T) {
	needed := []domain.Namespace{"github.com/acme/site@stable"}
	namespaces := map[string]any{"namespaces": []string{"github.com/acme/site@stable"}}
	testCases := []struct {
		name string
		err  error
		want apierr.Failure
	}{
		{
			"an error nobody named",
			errors.New("unexpected"),
			apierr.Failure{Status: http.StatusInternalServerError, Code: "internal", Message: "internal error"},
		},
		{
			"a cyclic dependency",
			fmt.Errorf("sync: %w", deptree.ErrCyclicDependency),
			apierr.Failure{Status: http.StatusConflict, Code: "cyclic_dependency", Message: "cyclic dependency"},
		},
		{
			"context stays out of the sentence",
			fmt.Errorf("catalog: %w", apperrors.ErrNotFound),
			apierr.Failure{Status: http.StatusNotFound, Code: "not_found", Message: "not found"},
		},
		{
			"a state violation says why",
			fmt.Errorf("uninstall: %w", apperrors.NewStateViolation("stop", "ready")),
			apierr.Failure{Status: http.StatusUnprocessableEntity, Code: "state_violation", Message: "cannot stop: arrow is ready"},
		},
		{
			"a reserved variable is named",
			fmt.Errorf("install: %w: %q", apperrors.ErrReservedVariable, "WORKDIR"),
			apierr.Failure{
				Status: http.StatusBadRequest, Code: "reserved_variable",
				Message: `install: variable is reserved by quiver and cannot be set: "WORKDIR"`,
			},
		},
		{
			"a channel is named",
			fmt.Errorf("switch channel: channel foo: %w", apperrors.ErrChannelNotFound),
			apierr.Failure{
				Status: http.StatusBadRequest, Code: "channel_not_found",
				Message: "switch channel: channel foo: channel not found",
			},
		},
		{
			"a setting is named",
			fmt.Errorf("patch config: %w: %s", apperrors.ErrInvalidConfig, "logger.level"),
			apierr.Failure{
				Status: http.StatusUnprocessableEntity, Code: "invalid_config",
				Message: "patch config: invalid config: logger.level",
			},
		},
		{
			"the arrows it is about are in the detail",
			fmt.Errorf("remove: %w", apperrors.NewAffectedArrows(apperrors.ErrDependentsExist, needed)),
			apierr.Failure{
				Status: http.StatusUnprocessableEntity, Code: "dependents_exist",
				Message: "other arrows depend on this arrow", Detail: namespaces,
			},
		},
		{
			"a failed service wins over what made it fail",
			fmt.Errorf("%w: %w", apperrors.NewAffectedArrows(apperrors.ErrServiceFailed, needed), apperrors.ErrNotFound),
			apierr.Failure{
				Status: http.StatusUnprocessableEntity, Code: "service_failed",
				Message: "a service of the arrow could not be started", Detail: namespaces,
			},
		},
	}
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, apierr.FailureOf(tc.err))
		})
	}
}
