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
		"service_failed":              http.StatusUnprocessableEntity,
		"extension_removal_failed":    http.StatusUnprocessableEntity,
		"extension_parent_missing":    http.StatusUnprocessableEntity,
		"extension_not_accepted":      http.StatusUnprocessableEntity,
		"version_needed":              http.StatusUnprocessableEntity,
		"arrow_running":               http.StatusUnprocessableEntity,
		"method_running":              http.StatusUnprocessableEntity,
		"download_not_found":          http.StatusNotFound,
		"download_already_installing": http.StatusUnprocessableEntity,
		"download_finished":           http.StatusUnprocessableEntity,
		"download_not_front":          http.StatusUnprocessableEntity,
		"output_not_found":            http.StatusNotFound,
		"search_words_required":       http.StatusBadRequest,
		"not_found":                   http.StatusNotFound,
		"already_exists":              http.StatusConflict,
		"state_violation":             http.StatusUnprocessableEntity,
		"method_not_found":            http.StatusNotFound,
		"fetch_failed":                http.StatusBadGateway,
		"invalid_namespace":           http.StatusBadRequest,
		"dependents_exist":            http.StatusUnprocessableEntity,
		"platform_not_supported":      http.StatusUnprocessableEntity,
		"missing_variable":            http.StatusUnprocessableEntity,
		"reserved_variable":           http.StatusBadRequest,
		"invalid_config":              http.StatusUnprocessableEntity,
		"invalid_manifest":            http.StatusUnprocessableEntity,
		"channel_not_found":           http.StatusBadRequest,
		"cyclic_dependency":           http.StatusConflict,
		"invalid_pairing_code":        http.StatusBadRequest,
		"unauthorized":                http.StatusUnauthorized,
		"no_surface":                  http.StatusServiceUnavailable,
	}
}
