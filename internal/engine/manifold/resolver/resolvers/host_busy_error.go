package resolvers

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/go-git/go-git/v5/plumbing"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"

	"github.com/rabbytesoftware/quiver.core/internal/core/throttle"
)

type HostBusyError struct {
	RetryAfter time.Duration
}

func (e *HostBusyError) Error() string {
	return fmt.Sprintf("the host asks to wait %s", e.RetryAfter)
}

func (e *HostBusyError) AskedWait() time.Duration {
	return e.RetryAfter
}

func (e *HostBusyError) Unwrap() error {
	return ErrFetchFailed
}

func refusal(
	response *http.Response,
	url string,
) error {
	if wait, isAsked := throttle.Asked(response.StatusCode, response.Header, time.Now()); isAsked {
		return fmt.Errorf("%w: HTTP %d: %s", &HostBusyError{RetryAfter: wait}, response.StatusCode, url)
	}
	return fmt.Errorf("%w: HTTP %d: %s", ErrFetchFailed, response.StatusCode, url)
}

func gitRefusal(
	err error,
) error {
	var unexpected *plumbing.UnexpectedError
	if !errors.As(err, &unexpected) {
		return err
	}
	var answered *githttp.Err
	if !errors.As(unexpected.Err, &answered) {
		return err
	}
	return fmt.Errorf("%w: %w", refusal(answered.Response, answered.Response.Request.URL.String()), err)
}
