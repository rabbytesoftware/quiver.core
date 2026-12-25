package strategies

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"

	"github.com/rabbytesoftware/quiver.core/internal/core/fns/config"
	"github.com/rabbytesoftware/quiver.core/internal/core/fns/errors"
)

type resume struct {
	client     *http.Client
	bufferSize int
	speed      *speedFloor
}

func Resume(
	ctx context.Context,
	cfg config.Config,
	url string,
	dst string,
	report func(received int64, total *int64),
) error {
	watched, watch := watchIdle(ctx, cfg.IdleTimeout, cfg.After)
	defer watch.stop()

	transfer := &resume{
		client:     cfg.HTTPClient,
		bufferSize: cfg.BufferSize,
		speed:      newSpeedFloor(cfg.LowestSpeed, cfg.SlowLimit, cfg.Now),
	}
	err := transfer.fetch(watched, url, partialAt(filepath.Clean(dst)), watch, report)
	if err != nil && watched.Err() != nil {
		err = context.Cause(watched)
	}
	return errors.Op("Resume", url, err)
}

func (r *resume) fetch(
	ctx context.Context,
	url string,
	held partial,
	watch *idleWatch,
	report func(received int64, total *int64),
) error {
	resp, offset, err := r.open(ctx, url, held)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	watch.alive()

	body, err := decoded(resp)
	if err != nil {
		return err
	}
	file, err := held.open(offset, resumableMarkOf(resp.Header))
	if err != nil {
		return err
	}
	total := wholeSize(resp)
	report(offset, total)
	written := &reportedFile{
		file: file, received: offset, total: total, watch: watch, speed: r.speed, report: report,
	}
	_, err = io.CopyBuffer(written, body, make([]byte, r.bufferSize))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if total != nil && written.received != *total {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (r *resume) open(
	ctx context.Context,
	url string,
	held partial,
) (*http.Response, int64, error) {
	resp, err := r.ask(ctx, url, held)
	if err != nil {
		return nil, 0, err
	}
	if resp.StatusCode == http.StatusOK {
		return resp, 0, nil
	}
	if continues(resp, held) {
		return resp, held.size, nil
	}
	_ = resp.Body.Close()
	if holdsEverything(resp, held) {
		resp.Body = http.NoBody
		return resp, held.size, nil
	}
	if held.size > 0 && refusesRange(resp) {
		return r.open(ctx, url, partial{path: held.path})
	}
	return nil, 0, fmt.Errorf("HTTP %d", resp.StatusCode)
}

func (r *resume) ask(
	ctx context.Context,
	url string,
	held partial,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept-Encoding", plainEncoding)
	if held.size > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(held.size, 10)+"-")
		req.Header.Set("If-Range", held.mark)
	}
	return r.client.Do(req)
}

func continues(
	resp *http.Response,
	held partial,
) bool {
	return held.size > 0 &&
		resp.StatusCode == http.StatusPartialContent &&
		encodingOf(resp.Header) == "" &&
		byteRangeOf(resp.Header).start == held.size &&
		markOf(resp.Header) == held.mark
}

func holdsEverything(
	resp *http.Response,
	held partial,
) bool {
	refused := resp.StatusCode == http.StatusRequestedRangeNotSatisfiable
	if held.size == 0 || !refused || encodingOf(resp.Header) != "" {
		return false
	}
	mark := markOf(resp.Header)
	total := byteRangeOf(resp.Header).total
	return total != nil && *total == held.size && (mark == "" || mark == held.mark)
}

func refusesRange(
	resp *http.Response,
) bool {
	return resp.StatusCode == http.StatusPartialContent ||
		resp.StatusCode == http.StatusRequestedRangeNotSatisfiable
}

func wholeSize(
	resp *http.Response,
) *int64 {
	if encodingOf(resp.Header) != "" {
		return nil
	}
	if resp.StatusCode == http.StatusOK {
		return contentLengthOf(resp)
	}
	return byteRangeOf(resp.Header).total
}
