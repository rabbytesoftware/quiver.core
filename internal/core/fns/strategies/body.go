package strategies

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const plainEncoding = "identity"

var ErrUnknownEncoding = errors.New("the server sent the file in a form nobody asked for")

func encodingOf(
	header http.Header,
) string {
	encoding := strings.ToLower(strings.TrimSpace(header.Get("Content-Encoding")))
	if encoding == plainEncoding {
		return ""
	}
	return encoding
}

func decoded(
	resp *http.Response,
) (io.Reader, error) {
	switch encoding := encodingOf(resp.Header); encoding {
	case "":
		return resp.Body, nil
	case "gzip", "x-gzip":
		return gzip.NewReader(resp.Body)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnknownEncoding, encoding)
	}
}
