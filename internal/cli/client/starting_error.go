package client

import (
	"encoding/json"
	"errors"
	"net/http"
)

type StartingError struct {
	Reason string
}

func (e *StartingError) Error() string {
	return "Core is starting: " + e.Reason
}

func IsStarting(
	err error,
) bool {
	_, isStarting := errors.AsType[*StartingError](err)
	return isStarting
}

func startingOr(
	err error,
) error {
	refused, isRefused := errors.AsType[*APIError](err)
	if !isRefused || refused.Status != http.StatusServiceUnavailable {
		return err
	}
	var said struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(refused.Message), &said) != nil || said.Status != "starting" {
		return err
	}
	return &StartingError{Reason: said.Reason}
}
