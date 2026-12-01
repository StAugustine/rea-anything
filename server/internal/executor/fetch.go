package executor

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const publicTriesWithoutProgress = 5

var (
	errSampleMismatch = errors.New("the sample does not match its size and digest")
	errStalled        = errors.New("the sample download stalled or slowed below the floor")
	errBadRange       = errors.New("the server answered a different byte range")
)

type sampleSource struct {
	client *http.Client
	link   string
	bearer string
	header map[string]string
}

func (a *Agent) publicSource(link string) sampleSource {
	return sampleSource{client: a.PublicClient, link: link, bearer: SampleKey(a.Token)}
}

func (a *Agent) gatewaySource(req RunRequest) sampleSource {
	return sampleSource{
		client: a.Client, link: a.Server + routeRuns + req.Run + "/" + partSample, bearer: a.Token,
		header: map[string]string{sampleToken: req.SampleToken},
	}
}

func (a *Agent) fetchSample(ctx context.Context, req RunRequest, path string) (string, error) {
	if link, ok := a.publicLink(req); ok {
		err := a.fetchPatiently(ctx, a.publicSource(link), req, path)
		if err == nil {
			return "public", nil
		}
		if ctx.Err() != nil {
			return "public", err
		}
		a.Log.Printf("run %s: public sample link failed, using the gateway: %v", req.Run, err)
	}
	if err := a.fetchOnce(ctx, a.gatewaySource(req), req, path); err != nil {
		return "gateway", err
	}
	return "gateway", verifySample(path, req)
}

func (a *Agent) fetchPatiently(ctx context.Context, source sampleSource, req RunRequest, path string) error {
	delay := a.Timings.Backoff
	stuck := 0
	for {
		before := sizeOf(path)
		err := a.fetchOnce(ctx, source, req, path)
		if err == nil {
			err = verifySample(path, req)
		}
		if err == nil || ctx.Err() != nil || !retryable(err) {
			return err
		}
		if sizeOf(path) > before {
			stuck, delay = 0, a.Timings.Backoff
		}
		stuck++
		if stuck >= publicTriesWithoutProgress {
			return fmt.Errorf("%d tries without progress: %w", stuck, err)
		}
		a.Log.Printf("run %s: sample download interrupted at %d of %d bytes, retrying in %s: %v", req.Run, sizeOf(path), req.SampleBytes, delay, err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(2*delay, a.Timings.GiveUp)
	}
}

func retryable(err error) bool {
	var status httpStatusError
	if errors.As(err, &status) {
		return status.code >= http.StatusInternalServerError || status.code == http.StatusTooManyRequests ||
			status.code == http.StatusRequestTimeout || status.code == http.StatusRequestedRangeNotSatisfiable
	}
	return !errors.Is(err, errSampleMismatch)
}

func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}

type countingReader struct {
	body  io.Reader
	moved *atomic.Int64
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.body.Read(p)
	c.moved.Add(int64(n))
	return n, err
}

func (t AgentTimings) windowNeeds() int64 {
	return max(1, int64(float64(t.Floor)*t.Stall.Seconds()))
}

func (a *Agent) watchRate(attempt context.Context, cancel context.CancelCauseFunc, moved *atomic.Int64) {
	ticker := time.NewTicker(a.Timings.Stall)
	defer ticker.Stop()
	need := a.Timings.windowNeeds()
	for {
		select {
		case <-attempt.Done():
			return
		case <-ticker.C:
			if moved.Swap(0) < need {
				cancel(errStalled)
				return
			}
		}
	}
}

func (a *Agent) fetchOnce(ctx context.Context, source sampleSource, req RunRequest, path string) error {
	have := sizeOf(path)
	if have > req.SampleBytes {
		have = 0
	}
	if have == req.SampleBytes {
		return nil
	}
	attempt, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var moved atomic.Int64
	go a.watchRate(attempt, cancel, &moved)
	httpReq, err := http.NewRequestWithContext(attempt, http.MethodGet, source.link, nil)
	if err != nil {
		return err
	}
	httpReq.Header.Set("Authorization", "Bearer "+source.bearer)
	for key, value := range source.header {
		httpReq.Header.Set(key, value)
	}
	if have > 0 {
		httpReq.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	resp, err := source.client.Do(httpReq)
	if err != nil {
		return stallCause(attempt, err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			a.Log.Printf("close sample: %v", closeErr)
		}
	}()
	offset, err := resumedAt(resp, have, req.SampleBytes)
	if err != nil {
		if errors.Is(err, errBadRange) || resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
			return errors.Join(err, os.Remove(path))
		}
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, sampleFileMode)
	if err != nil {
		return err
	}
	_, seekErr := file.Seek(offset, io.SeekStart)
	written, copyErr := io.Copy(file, io.LimitReader(countingReader{body: resp.Body, moved: &moved}, req.SampleBytes-offset+1))
	if err := errors.Join(file.Truncate(offset+written), file.Chmod(sampleFileMode), file.Close(), seekErr); err != nil {
		return err
	}
	if copyErr != nil {
		return stallCause(attempt, copyErr)
	}
	if offset+written > req.SampleBytes {
		return errors.Join(errSampleMismatch, os.Remove(path))
	}
	if offset+written < req.SampleBytes {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func stallCause(attempt context.Context, err error) error {
	if errors.Is(context.Cause(attempt), errStalled) {
		return errStalled
	}
	return err
}

func resumedAt(resp *http.Response, have, total int64) (int64, error) {
	switch resp.StatusCode {
	case http.StatusOK:
		return 0, nil
	case http.StatusPartialContent:
		start, size, ok := contentRange(resp.Header.Get("Content-Range"))
		if !ok || start != have || size != total {
			return 0, errBadRange
		}
		return start, nil
	}
	return 0, httpStatusError{code: resp.StatusCode}
}

func contentRange(header string) (int64, int64, bool) {
	spec, ok := strings.CutPrefix(header, "bytes ")
	if !ok {
		return 0, 0, false
	}
	span, total, ok := strings.Cut(spec, "/")
	if !ok {
		return 0, 0, false
	}
	first, _, ok := strings.Cut(span, "-")
	if !ok {
		return 0, 0, false
	}
	start, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	size, err := strconv.ParseInt(total, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	return start, size, true
}

func verifySample(path string, req RunRequest) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	hash := sha256.New()
	written, copyErr := io.Copy(hash, file)
	if err := errors.Join(copyErr, file.Close()); err != nil {
		return err
	}
	if written != req.SampleBytes || hex.EncodeToString(hash.Sum(nil)) != req.SampleSHA256 {
		return errors.Join(errSampleMismatch, os.Remove(path))
	}
	return nil
}
