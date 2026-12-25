package apierr_test

import (
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs/apierr"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/domain"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
	"github.com/rabbytesoftware/quiver.core/internal/engine/vault"
)

func TestFailureOf_Statuses(
	t *testing.T,
) {
	testCases := []struct {
		err    error
		status int
		code   string
	}{
		{apperrors.ErrServiceFailed, http.StatusUnprocessableEntity, "service_failed"},
		{apperrors.ErrExtensionRemovalFailed, http.StatusUnprocessableEntity, "extension_removal_failed"},
		{apperrors.ErrDependencyFailed, http.StatusInternalServerError, "dependency_failed"},
		{apperrors.ErrExtensionParentMissing, http.StatusUnprocessableEntity, "extension_parent_missing"},
		{apperrors.ErrExtensionNotAccepted, http.StatusUnprocessableEntity, "extension_not_accepted"},
		{apperrors.ErrVersionNeeded, http.StatusUnprocessableEntity, "version_needed"},
		{apperrors.ErrArrowRunning, http.StatusUnprocessableEntity, "arrow_running"},
		{apperrors.ErrMethodRunning, http.StatusUnprocessableEntity, "method_running"},
		{apperrors.ErrDownloadNotFound, http.StatusNotFound, "download_not_found"},
		{apperrors.ErrDownloadAlreadyInstalling, http.StatusUnprocessableEntity, "download_already_installing"},
		{apperrors.ErrDownloadFinished, http.StatusUnprocessableEntity, "download_finished"},
		{apperrors.ErrDownloadNotFront, http.StatusUnprocessableEntity, "download_not_front"},
		{apperrors.ErrDownloadFailed, http.StatusInternalServerError, "download_failed"},
		{apperrors.ErrChecksumMismatch, http.StatusInternalServerError, "checksum_mismatch"},
		{apperrors.ErrReleaseMoved, http.StatusInternalServerError, "release_moved"},
		{apperrors.ErrStepFailed, http.StatusInternalServerError, "step_failed"},
		{apperrors.ErrProgramLeft, http.StatusUnprocessableEntity, "program_left"},
		{apperrors.ErrStateUnreadable, http.StatusInternalServerError, "state_unreadable"},
		{apperrors.ErrInterrupted, http.StatusInternalServerError, "interrupted"},
		{apperrors.ErrOutputNotFound, http.StatusNotFound, "output_not_found"},
		{apperrors.ErrSearchWordsRequired, http.StatusBadRequest, "search_words_required"},
		{apperrors.ErrNotFound, http.StatusNotFound, "not_found"},
		{apperrors.ErrAlreadyExists, http.StatusConflict, "already_exists"},
		{apperrors.ErrStateViolation, http.StatusUnprocessableEntity, "state_violation"},
		{apperrors.ErrMethodNotFound, http.StatusNotFound, "method_not_found"},
		{apperrors.ErrFetchFailed, http.StatusBadGateway, "fetch_failed"},
		{apperrors.ErrInvalidNamespace, http.StatusBadRequest, "invalid_namespace"},
		{apperrors.ErrDependentsExist, http.StatusUnprocessableEntity, "dependents_exist"},
		{apperrors.ErrPlatformNotSupported, http.StatusUnprocessableEntity, "platform_not_supported"},
		{apperrors.ErrMissingVariable, http.StatusUnprocessableEntity, "missing_variable"},
		{apperrors.ErrReservedVariable, http.StatusBadRequest, "reserved_variable"},
		{apperrors.ErrPortTaken, http.StatusUnprocessableEntity, "port_taken"},
		{apperrors.ErrInvalidConfig, http.StatusUnprocessableEntity, "invalid_config"},
		{apperrors.ErrInvalidManifest, http.StatusUnprocessableEntity, "invalid_manifest"},
		{apperrors.ErrChannelNotFound, http.StatusBadRequest, "channel_not_found"},
		{apperrors.ErrInvalidPairingCode, http.StatusBadRequest, "invalid_pairing_code"},
		{apperrors.ErrUnauthorized, http.StatusUnauthorized, "unauthorized"},
		{apperrors.ErrNoSurface, http.StatusServiceUnavailable, "no_surface"},
		{apperrors.ErrNoApp, http.StatusUnprocessableEntity, "no_app"},
		{apperrors.ErrExecutionSuperseded, http.StatusInternalServerError, "execution_superseded"},
		{deptree.ErrCyclicDependency, http.StatusConflict, "cyclic_dependency"},
		{vault.ErrFoldersUnreadable, http.StatusInternalServerError, "folders_unreadable"},
		{vault.ErrWorkDirTaken, http.StatusConflict, "work_dir_taken"},
		{apperrors.ErrWorkDirUnavailable, http.StatusInternalServerError, "work_dir_unavailable"},
		{errors.New("unexpected"), http.StatusInternalServerError, "internal"},
	}
	for _, tc := range testCases {
		t.Run(tc.code, func(t *testing.T) {
			_, sentence, _ := apperrors.Describe(tc.err)
			want := apierr.Failure{Status: tc.status, Code: tc.code, Message: sentence}

			assert.Equal(t, want, apierr.FailureOf(tc.err))
		})
	}
}

func TestFailureOf_PassesOnTheDetail(
	t *testing.T,
) {
	err := fmt.Errorf("remove: %w", apperrors.NewAffectedArrows(
		apperrors.ErrDependentsExist, []domain.Namespace{"github.com/acme/site@stable"},
	))

	assert.Equal(t, apierr.Failure{
		Status: http.StatusUnprocessableEntity, Code: "dependents_exist",
		Message: "other arrows depend on this arrow",
		Detail:  map[string]any{"namespaces": []string{"github.com/acme/site@stable"}},
	}, apierr.FailureOf(err))
}
