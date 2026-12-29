package apierr

import (
	"net/http"

	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

func FailureOf(
	err error,
) (failure Failure) {
	code, sentence, detail := apperrors.Describe(err)
	return Failure{Status: statusOf(code), Code: code, Message: sentence, Detail: detail}
}

func statusOf(
	code string,
) int {
	status, ok := statuses()[code]
	if !ok {
		return http.StatusInternalServerError
	}
	return status
}

func statuses() map[string]int {
	return map[string]int{
		apperrors.CodeNotFound:             http.StatusNotFound,
		apperrors.CodeAlreadyExists:        http.StatusConflict,
		apperrors.CodeStateViolation:       http.StatusUnprocessableEntity,
		apperrors.CodeMethodNotFound:       http.StatusNotFound,
		apperrors.CodeFetchFailed:          http.StatusBadGateway,
		apperrors.CodeInvalidNamespace:     http.StatusBadRequest,
		apperrors.CodeDependentsExist:      http.StatusUnprocessableEntity,
		apperrors.CodePlatformNotSupported: http.StatusUnprocessableEntity,
		apperrors.CodeMissingVariable:      http.StatusUnprocessableEntity,
		apperrors.CodeReservedVariable:     http.StatusBadRequest,
		apperrors.CodeInvalidConfig:        http.StatusUnprocessableEntity,
		apperrors.CodeInvalidManifest:      http.StatusUnprocessableEntity,
		apperrors.CodeChannelNotFound:      http.StatusBadRequest,
		apperrors.CodeCyclicDependency:     http.StatusConflict,
		apperrors.CodeInvalidPairingCode:   http.StatusBadRequest,
		apperrors.CodeUnauthorized:         http.StatusUnauthorized,
		apperrors.CodeFolderInUse:          http.StatusUnprocessableEntity,
		apperrors.CodeNoSurface:            http.StatusServiceUnavailable,
		apperrors.CodeOutputNotFound:       http.StatusNotFound,

		apperrors.CodeExtensionNotAccepted:   http.StatusUnprocessableEntity,
		apperrors.CodeExtensionRemovalFailed: http.StatusUnprocessableEntity,
		apperrors.CodeExtensionParentMissing: http.StatusUnprocessableEntity,
	}
}
