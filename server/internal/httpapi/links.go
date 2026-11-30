package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"rea-anything/server/internal/queue"
	"rea-anything/server/internal/remote"
)

const (
	linkRequestBytes = 4096
	linkRetrySeconds = "30"
)

type linkRequest struct {
	URL string `json:"url"`
}

type watched struct {
	source io.Reader
	failed error
}

func (w *watched) Read(buffer []byte) (int, error) {
	n, err := w.source.Read(buffer)
	if err != nil && !errors.Is(err, io.EOF) {
		w.failed = err
	}
	return n, err
}

func (a *API) linkFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, remote.ErrBadLink):
		a.fail(w, http.StatusBadRequest, "expected a GitHub release download link: https://github.com/{owner}/{repo}/releases/download/{tag}/{file}")
	case errors.Is(err, remote.ErrBusy):
		w.Header().Set("Retry-After", linkRetrySeconds)
		a.fail(w, http.StatusServiceUnavailable, "other downloads are in progress, try again shortly")
	case errors.Is(err, remote.ErrTooLarge):
		a.fail(w, http.StatusRequestEntityTooLarge, "file exceeds the size limit")
	case errors.Is(err, context.DeadlineExceeded):
		a.Log.Printf("link fetch timed out")
		a.fail(w, http.StatusGatewayTimeout, "the download took too long")
	case errors.Is(err, remote.ErrForbiddenHost), errors.Is(err, remote.ErrPrivateAddress):
		a.Log.Printf("link fetch refused: %v", err)
		a.fail(w, http.StatusBadGateway, "the link led somewhere other than GitHub's file servers")
	default:
		a.Log.Printf("link fetch failed: %v", err)
		a.fail(w, http.StatusBadGateway, "the file could not be downloaded from GitHub; check that the release and file exist and are public")
	}
}

func (a *API) fetchUpload(w http.ResponseWriter, r *http.Request) {
	if a.Links == nil {
		a.fail(w, http.StatusNotFound, "fetching from links is not enabled on this server")
		return
	}
	if !a.agreedToPublish(w, r) {
		return
	}
	var wanted linkRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, linkRequestBytes))
	if err := decoder.Decode(&wanted); err != nil {
		a.fail(w, http.StatusBadRequest, `expected a JSON body with a "url" field`)
		return
	}
	link, err := remote.ParseLink(wanted.URL)
	if err != nil {
		a.linkFailure(w, err)
		return
	}
	userKey, ok := a.userKey(w, r)
	if !ok {
		return
	}
	owner, known := knownOwner(r)
	request := queue.Request{Owner: owner, ClientIP: a.clientIP(r), PlatformKey: userKey == "", IPCounted: true}
	if !a.admit(w, r, request) {
		return
	}
	if err := a.Limiter.RecordAttempt(r.Context(), request.ClientIP); err != nil {
		a.Log.Printf("record rate event: %v", err)
		a.fail(w, http.StatusInternalServerError, "upload could not be accepted")
		return
	}
	download, err := a.Links.Open(r.Context(), link)
	if err != nil {
		a.linkFailure(w, err)
		return
	}
	issued := ""
	if !known {
		if owner, issued, err = a.issueOwner(w, r); err != nil {
			a.Log.Printf("issue owner: %v", errors.Join(err, download.Close()))
			a.fail(w, http.StatusInternalServerError, "could not start a session")
			return
		}
		request.Owner = owner
	}
	body := &watched{source: download}
	saved, err := a.Uploads.Receive(r.Context(), owner, download.Filename, body)
	if closeErr := download.Close(); closeErr != nil {
		a.Log.Printf("close link download: %v", closeErr)
	}
	if err != nil {
		if body.failed != nil {
			a.linkFailure(w, body.failed)
			return
		}
		a.uploadFailure(w, err)
		return
	}
	a.enqueue(w, r, saved, owner, userKey, issued, &request)
}
