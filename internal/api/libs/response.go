package libs

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/rabbytesoftware/quiver.core/internal/api/libs/apierr"
	apperrors "github.com/rabbytesoftware/quiver.core/internal/app/errors"
)

const statusClientClosedRequest = 499

type apiResponse struct {
	Success   bool           `json:"success"`
	Error     *string        `json:"error"`
	Code      string         `json:"code,omitempty"`
	Detail    map[string]any `json:"detail,omitempty"`
	Namespace string         `json:"namespace,omitempty"`
	Data      any            `json:"data,omitempty"`
}

func WriteMutationOK(
	c *gin.Context,
	status int,
	namespace string,
) {
	c.JSON(status, apiResponse{Success: true, Namespace: namespace})
}

// WriteMutationResult is WriteMutationOK for a write that reports what it did.
func WriteMutationResult(
	c *gin.Context,
	status int,
	namespace string,
	data any,
) {
	c.JSON(status, apiResponse{Success: true, Namespace: namespace, Data: data})
}

func WriteQueryOK(c *gin.Context, data any) {
	c.JSON(http.StatusOK, apiResponse{Success: true, Data: data})
}

func WriteQueryWithStatus(c *gin.Context, status int, data any) {
	c.JSON(status, apiResponse{Success: status < 400, Data: data})
}

func WriteErr(
	c *gin.Context,
	status int,
	message string,
	namespace string,
) {
	c.JSON(status, apiResponse{
		Error:     &message,
		Namespace: namespace,
	})
}

func WriteFailure(
	c *gin.Context,
	err error,
	namespace string,
) {
	if isGivenUp(c, err) {
		c.Status(statusClientClosedRequest)
		return
	}
	failure := apierr.FailureOf(err)
	if isFault(failure, err) {
		slog.ErrorContext(
			c.Request.Context(), "api: request failed",
			"status", failure.Status,
			"code", failure.Code,
			"namespace", namespace,
			"err", err,
		)
	}
	answer(c, failure, namespace)
}

func WriteUnauthorized(
	c *gin.Context,
	message string,
) {
	failure := apierr.FailureOf(apperrors.ErrUnauthorized)
	failure.Message = message
	answer(c, failure, "")
}

func isGivenUp(
	c *gin.Context,
	err error,
) bool {
	return errors.Is(err, context.Canceled) && c.Request.Context().Err() != nil
}

func isFault(
	failure apierr.Failure,
	err error,
) bool {
	return failure.Status >= http.StatusInternalServerError && !errors.Is(err, apperrors.ErrNoSurface)
}

func answer(
	c *gin.Context,
	failure apierr.Failure,
	namespace string,
) {
	c.JSON(failure.Status, apiResponse{
		Error:     &failure.Message,
		Code:      failure.Code,
		Detail:    failure.Detail,
		Namespace: namespace,
	})
}
