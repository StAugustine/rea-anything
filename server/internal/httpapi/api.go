package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"time"

	"rea-anything/server/internal/store"
	"rea-anything/server/internal/upload"
)

const (
	fileField         = "file"
	multipartOverhead = 1 << 20
)

type API struct {
	Store   *store.Store
	Uploads *upload.Service
	Log     *log.Logger
	Now     func() time.Time
	Events  EventSettings
}

type uploadView struct {
	SHA256    string    `json:"sha256"`
	Filename  string    `json:"filename"`
	Kind      string    `json:"kind"`
	Size      int64     `json:"size"`
	ExpiresAt time.Time `json:"expires_at"`
}

type createdView struct {
	JobID      string     `json:"job_id"`
	Upload     uploadView `json:"upload"`
	OwnerToken string     `json:"owner_token,omitempty"`
}

type jobView struct {
	ID            string          `json:"id"`
	Status        string          `json:"status"`
	Visibility    string          `json:"visibility"`
	QueuePosition int             `json:"queue_position"`
	Error         string          `json:"error,omitempty"`
	Report        string          `json:"report,omitempty"`
	Steps         int             `json:"steps"`
	SpentUSD      float64         `json:"spent_usd"`
	CreatedAt     time.Time       `json:"created_at"`
	StartedAt     *time.Time      `json:"started_at,omitempty"`
	FinishedAt    *time.Time      `json:"finished_at,omitempty"`
	Findings      []store.Finding `json:"findings"`
}

type errorView struct {
	Error string `json:"error"`
}

func (a *API) Routes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/uploads", a.createUpload)
	mux.HandleFunc("GET /api/jobs/{id}", a.getJob)
	mux.HandleFunc("GET /api/jobs/{id}/events", a.streamJob)
}

func (a *API) respond(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		a.Log.Printf("write response: %v", err)
	}
}

func (a *API) fail(w http.ResponseWriter, status int, message string) {
	a.respond(w, status, errorView{Error: message})
}

func filePart(r *http.Request) (*multipart.Part, error) {
	reader, err := r.MultipartReader()
	if err != nil {
		return nil, err
	}
	for {
		part, err := reader.NextPart()
		if err != nil {
			return nil, err
		}
		if part.FormName() == fileField {
			return part, nil
		}
	}
}

func (a *API) uploadFailure(w http.ResponseWriter, err error) {
	var tooLarge *http.MaxBytesError
	switch {
	case errors.Is(err, upload.ErrTooLarge), errors.As(err, &tooLarge):
		a.fail(w, http.StatusRequestEntityTooLarge, "file exceeds the size limit")
	case errors.Is(err, upload.ErrUnsupportedType):
		a.fail(w, http.StatusUnsupportedMediaType, "only Android APK files are supported")
	case errors.Is(err, upload.ErrEmpty):
		a.fail(w, http.StatusBadRequest, "file is empty")
	default:
		a.Log.Printf("upload failed: %v", err)
		a.fail(w, http.StatusInternalServerError, "upload could not be stored")
	}
}

func (a *API) createUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, a.Uploads.MaxBytes+multipartOverhead)
	part, err := filePart(r)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			a.uploadFailure(w, err)
			return
		}
		a.fail(w, http.StatusBadRequest, `expected multipart form data with a "file" field`)
		return
	}
	owner, known := knownOwner(r)
	issued := ""
	if !known {
		if owner, issued, err = issueOwner(w, r); err != nil {
			a.Log.Printf("issue owner: %v", err)
			a.fail(w, http.StatusInternalServerError, "could not start a session")
			return
		}
	}
	saved, err := a.Uploads.Receive(r.Context(), owner, part.FileName(), part)
	if err != nil {
		a.uploadFailure(w, err)
		return
	}
	if _, err := io.Copy(io.Discard, r.Body); err != nil {
		a.Log.Printf("drain upload body: %v", err)
	}
	jobID, err := upload.NewID()
	if err == nil {
		err = a.Store.CreateJob(r.Context(), store.Job{ID: jobID, UploadID: saved.ID, Owner: owner, CreatedAt: a.Now()})
	}
	if err != nil {
		a.Log.Printf("enqueue job: %v", err)
		a.fail(w, http.StatusInternalServerError, "analysis could not be queued")
		return
	}
	a.respond(w, http.StatusCreated, createdView{
		JobID:      jobID,
		OwnerToken: issued,
		Upload:     uploadView{SHA256: saved.SHA256, Filename: saved.Filename, Kind: saved.Kind, Size: saved.Size, ExpiresAt: saved.ExpiresAt.UTC()},
	})
}

func (a *API) visibleJob(r *http.Request) (store.Job, bool, error) {
	job, err := a.Store.GetJob(r.Context(), r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		return store.Job{}, false, nil
	}
	if err != nil {
		return store.Job{}, false, err
	}
	owner, known := knownOwner(r)
	if (known && owner == job.Owner) || job.Visibility == store.VisibilityPublic {
		return job, true, nil
	}
	return store.Job{}, false, nil
}

func (a *API) getJob(w http.ResponseWriter, r *http.Request) {
	job, visible, err := a.visibleJob(r)
	if err != nil {
		a.Log.Printf("get job: %v", err)
		a.fail(w, http.StatusInternalServerError, "job could not be loaded")
		return
	}
	if !visible {
		a.fail(w, http.StatusNotFound, "job not found")
		return
	}
	position, err := a.Store.QueuePosition(r.Context(), job.ID)
	if err != nil {
		a.Log.Printf("queue position: %v", err)
		a.fail(w, http.StatusInternalServerError, "job could not be loaded")
		return
	}
	findings, err := a.Store.Findings(r.Context(), job.ID, 0)
	if err != nil {
		a.Log.Printf("list findings: %v", err)
		a.fail(w, http.StatusInternalServerError, "job could not be loaded")
		return
	}
	if findings == nil {
		findings = []store.Finding{}
	}
	a.respond(w, http.StatusOK, jobView{
		ID: job.ID, Status: job.Status, Visibility: job.Visibility, QueuePosition: position,
		Error: job.Error, Report: job.Report, Steps: job.Steps, SpentUSD: job.SpentUSD,
		CreatedAt: job.CreatedAt, StartedAt: job.StartedAt, FinishedAt: job.FinishedAt, Findings: findings,
	})
}
