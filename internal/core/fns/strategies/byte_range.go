package strategies

import (
	"net/http"
	"strconv"
	"strings"
)

const (
	rangeUnit      = "bytes "
	unknownInRange = "*"
	unknownStart   = -1
)

type byteRange struct {
	start int64
	total *int64
}

func byteRangeOf(
	header http.Header,
) byteRange {
	stated, ok := strings.CutPrefix(header.Get("Content-Range"), rangeUnit)
	if !ok {
		return byteRange{start: unknownStart}
	}
	span, size, ok := strings.Cut(stated, "/")
	if !ok {
		return byteRange{start: unknownStart}
	}
	return byteRange{start: startOf(span), total: totalOf(size)}
}

func startOf(
	span string,
) int64 {
	first, _, _ := strings.Cut(span, "-")
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return unknownStart
	}
	return start
}

func totalOf(
	size string,
) *int64 {
	if size == unknownInRange {
		return nil
	}
	total, err := strconv.ParseInt(size, 10, 64)
	if err != nil {
		return nil
	}
	return &total
}

func contentLengthOf(
	resp *http.Response,
) *int64 {
	if resp.ContentLength < 0 {
		return nil
	}
	return &resp.ContentLength
}
