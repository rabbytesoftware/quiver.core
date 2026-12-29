package starting

import (
	"encoding/json"
	"errors"
	"net/http"
)

const said = "starting"

type startingError struct {
	reason string
}

func (e *startingError) Error() string {
	return "Core is starting: " + e.reason
}

func Is(
	err error,
) bool {
	_, isStarting := errors.AsType[*startingError](err)
	return isStarting
}

func Read(
	status int,
	body string,
) error {
	if status != http.StatusServiceUnavailable {
		return nil
	}
	var answer struct {
		Status string `json:"status"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal([]byte(body), &answer) != nil || answer.Status != said {
		return nil
	}
	return &startingError{reason: answer.Reason}
}
