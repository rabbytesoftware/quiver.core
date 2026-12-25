package throttle

import (
	"net/http"
	"strconv"
	"time"
)

func Asked(
	status int,
	headers http.Header,
	now time.Time,
) (wait time.Duration, isAsked bool) {
	wait, isNamed := named(headers, now)
	if status == http.StatusTooManyRequests {
		return wait, true
	}
	if status != http.StatusForbidden {
		return 0, false
	}
	return wait, isNamed || headers.Get("X-RateLimit-Remaining") == "0"
}

func named(
	headers http.Header,
	now time.Time,
) (time.Duration, bool) {
	raw := headers.Get("Retry-After")
	if seconds, err := strconv.Atoi(raw); err == nil {
		return max(time.Duration(seconds)*time.Second, 0), true
	}
	if at, err := http.ParseTime(raw); err == nil {
		return max(at.Sub(now), 0), true
	}
	if raw != "" || headers.Get("X-RateLimit-Remaining") != "0" {
		return 0, false
	}
	reset, err := strconv.ParseInt(headers.Get("X-RateLimit-Reset"), 10, 64)
	if err != nil {
		return 0, false
	}
	return max(time.Unix(reset, 0).Sub(now), 0), true
}
