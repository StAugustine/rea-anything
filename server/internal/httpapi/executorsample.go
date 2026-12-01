package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"os"
	"strings"

	"rea-anything/server/internal/executor"
)

func (a *API) executorPresented(r *http.Request) bool {
	presented, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || a.ExecutorSampleKey == "" {
		return false
	}
	got, want := sha256.Sum256([]byte(presented)), sha256.Sum256([]byte(a.ExecutorSampleKey))
	return subtle.ConstantTimeCompare(got[:], want[:]) == 1
}

func (a *API) executorSample(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	id := r.PathValue("upload")
	if !a.executorPresented(r) || !executor.SampleLinkValid(a.ExecutorSampleKey, id, r.PathValue("expires"), r.PathValue("signature"), a.Now()) {
		http.NotFound(w, r)
		return
	}
	found, err := a.Store.GetUpload(r.Context(), id)
	if err != nil || found.DeletedAt != nil {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(found.Path)
	if err != nil {
		a.Log.Printf("executor sample %s: %v", id, err)
		http.NotFound(w, r)
		return
	}
	defer func() {
		if err := file.Close(); err != nil {
			a.Log.Printf("executor sample %s: close: %v", id, err)
		}
	}()
	info, err := file.Stat()
	if err != nil {
		a.Log.Printf("executor sample %s: %v", id, err)
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, "", info.ModTime(), file)
}
