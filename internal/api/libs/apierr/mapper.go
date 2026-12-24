package apierr

import (
	"errors"
	"net/http"
	"slices"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
	"github.com/rabbytesoftware/quiver.core/internal/engine/deptree"
)

func FailureOf(
	err error,
) (failure Failure) {
	row := rowOf(err)
	return Failure{
		Status:  row.status,
		Code:    row.code,
		Message: sentenceOf(row, err),
		Detail:  detailOf(err),
	}
}

func rowOf(
	err error,
) failureRow {
	table := failureTable()
	named := slices.IndexFunc(table, func(row failureRow) bool { return errors.Is(err, row.cause) })
	if named < 0 {
		return failureRow{status: http.StatusInternalServerError, code: "internal", sentence: always("internal error")}
	}
	return table[named]
}

func sentenceOf(
	row failureRow,
	err error,
) string {
	if row.sentence == nil {
		return row.cause.Error()
	}
	return row.sentence(err)
}

func failureTable() []failureRow {
	return []failureRow{
		{apperrors.ErrServiceFailed, http.StatusUnprocessableEntity, "service_failed", nil},
		{apperrors.ErrExtensionRemovalFailed, http.StatusUnprocessableEntity, "extension_removal_failed", nil},
		{apperrors.ErrDependencyFailed, http.StatusInternalServerError, "dependency_failed", nil},
		{apperrors.ErrExtensionParentMissing, http.StatusUnprocessableEntity, "extension_parent_missing", nil},
		{apperrors.ErrExtensionNotAccepted, http.StatusUnprocessableEntity, "extension_not_accepted", nil},
		{apperrors.ErrVersionNeeded, http.StatusUnprocessableEntity, "version_needed", nil},
		{apperrors.ErrArrowRunning, http.StatusUnprocessableEntity, "arrow_running", nil},
		{apperrors.ErrMethodRunning, http.StatusUnprocessableEntity, "method_running", nil},
		{apperrors.ErrDownloadNotFound, http.StatusNotFound, "download_not_found", nil},
		{apperrors.ErrDownloadAlreadyInstalling, http.StatusUnprocessableEntity, "download_already_installing", nil},
		{apperrors.ErrDownloadFinished, http.StatusUnprocessableEntity, "download_finished", nil},
		{apperrors.ErrDownloadNotFront, http.StatusUnprocessableEntity, "download_not_front", nil},
		{apperrors.ErrDownloadFailed, http.StatusInternalServerError, "download_failed", nil},
		{apperrors.ErrChecksumMismatch, http.StatusInternalServerError, "checksum_mismatch", nil},
		{apperrors.ErrReleaseMoved, http.StatusInternalServerError, "release_moved", nil},
		{apperrors.ErrStepFailed, http.StatusInternalServerError, "step_failed", nil},
		{apperrors.ErrInterrupted, http.StatusInternalServerError, "interrupted", nil},
		{apperrors.ErrOutputNotFound, http.StatusNotFound, "output_not_found", nil},
		{apperrors.ErrSearchWordsRequired, http.StatusBadRequest, "search_words_required", nil},
		{apperrors.ErrNotFound, http.StatusNotFound, "not_found", nil},
		{apperrors.ErrAlreadyExists, http.StatusConflict, "already_exists", nil},
		{apperrors.ErrStateViolation, http.StatusUnprocessableEntity, "state_violation", stateViolationText},
		{apperrors.ErrMethodNotFound, http.StatusNotFound, "method_not_found", nil},
		{apperrors.ErrFetchFailed, http.StatusBadGateway, "fetch_failed", nil},
		{apperrors.ErrInvalidNamespace, http.StatusBadRequest, "invalid_namespace", nil},
		{apperrors.ErrDependentsExist, http.StatusUnprocessableEntity, "dependents_exist", nil},
		{apperrors.ErrPlatformNotSupported, http.StatusUnprocessableEntity, "platform_not_supported", always("no target for the current platform")},
		{apperrors.ErrMissingVariable, http.StatusUnprocessableEntity, "missing_variable", nil},
		{apperrors.ErrReservedVariable, http.StatusBadRequest, "reserved_variable", error.Error},
		{apperrors.ErrInvalidConfig, http.StatusUnprocessableEntity, "invalid_config", error.Error},
		{apperrors.ErrInvalidManifest, http.StatusUnprocessableEntity, "invalid_manifest", nil},
		{apperrors.ErrChannelNotFound, http.StatusBadRequest, "channel_not_found", error.Error},
		{deptree.ErrCyclicDependency, http.StatusConflict, "cyclic_dependency", always("cyclic dependency")},
		{apperrors.ErrInvalidPairingCode, http.StatusBadRequest, "invalid_pairing_code", nil},
		{apperrors.ErrUnauthorized, http.StatusUnauthorized, "unauthorized", nil},
		{apperrors.ErrNoSurface, http.StatusServiceUnavailable, "no_surface", nil},
		{apperrors.ErrExecutionSuperseded, http.StatusInternalServerError, "execution_superseded", always("internal error")},
	}
}

func always(
	text string,
) func(error) string {
	return func(error) string {
		return text
	}
}

func stateViolationText(
	err error,
) string {
	if violation, ok := errors.AsType[*apperrors.StateViolationError](err); ok {
		return violation.Error()
	}
	return apperrors.ErrStateViolation.Error()
}

func detailOf(
	err error,
) map[string]any {
	if detailed, ok := errors.AsType[detailedError](err); ok {
		return detailed.Detail()
	}
	return nil
}
