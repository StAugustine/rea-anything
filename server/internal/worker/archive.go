package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
)

const (
	inspectTimeout   = 3 * time.Minute
	maxInspectOutput = 1 << 20
	isolatedNetwork  = "none"
	macAppFormat     = "app"

	noProgramInArchive = "the archive contains no program that can be analyzed"
	archiveTooLarge    = "the archive unpacks to more than the allowed size"
	archiveUnsafe      = "the archive could not be unpacked safely"
	archiveUnreadable  = "the archive uses a format or compression that cannot be read yet"
	sourceInArchive    = "the archive holds source code, not a compiled program; this service analyzes compiled programs"
)

type inspection struct {
	Error   string `json:"error"`
	Code    string `json:"code"`
	Package struct {
		Format    string `json:"format"`
		Encrypted bool   `json:"encrypted"`
	} `json:"package"`
	Choice struct {
		Primary struct {
			Kind string `json:"kind"`
			Size int64  `json:"size"`
		} `json:"primary"`
	} `json:"choice"`
}

func lastJSONLine(stdout io.Reader) inspection {
	var found inspection
	scanner := bufio.NewScanner(io.LimitReader(stdout, maxInspectOutput))
	scanner.Buffer(make([]byte, 0, 64<<10), maxInspectOutput)
	for scanner.Scan() {
		var parsed inspection
		if json.Unmarshal(scanner.Bytes(), &parsed) == nil {
			found = parsed
		}
	}
	return found
}

func archiveFailure(code string) string {
	switch code {
	case "no_program":
		return noProgramInArchive
	case "source_code":
		return sourceInArchive
	case "too_large":
		return archiveTooLarge
	case "unsupported":
		return archiveUnreadable
	}
	return archiveUnsafe
}

var errInspectOutOfMemory = errors.New("archive inspection ran out of memory")

func (w *Worker) inspectArchive(ctx context.Context, job store.Job, samplePath string) (inspection, error) {
	runCtx, cancel := context.WithTimeout(ctx, inspectTimeout)
	defer cancel()
	spec := sandbox.Spec{
		Name: "rea-inspect-" + job.ID, Image: w.Image, Command: profile.InspectArchive(),
		SamplePath: samplePath, SampleTarget: profile.ArchiveSample, WorkingDir: "/", Scratch: profile.ScratchRoot,
		Network: isolatedNetwork, Runtime: w.Runtime,
		MemoryBytes: w.MemoryBytes, CPUs: w.CPUs, PIDs: w.PIDs,
		Labels: map[string]string{appLabel: appName, jobLabel: job.ID, "stage": "inspect"},
	}
	var found inspection
	exit, err := w.Sandbox.Run(runCtx, spec, func(stdout io.Reader) { found = lastJSONLine(stdout) })
	if exit.OutOfMemory {
		return inspection{}, errors.Join(errInspectOutOfMemory, err)
	}
	if err != nil {
		return inspection{}, err
	}
	if exit.Code != 0 && found.Code == "" {
		return inspection{}, fmt.Errorf("archive inspection exited %d: %.*q", exit.Code, diagnosticsShown, exit.Diagnostics)
	}
	if exit.Code == 0 && found.Choice.Primary.Kind == "" {
		return inspection{}, errors.New("archive inspection printed no choice")
	}
	return found, nil
}

func (w *Worker) plan(ctx context.Context, job store.Job, samplePath string, upload store.Upload) (profile.Intent, profile.Profile, int64, string) {
	if !profile.IsArchive(upload.Kind) {
		intent := profile.Intent{Kind: upload.Kind}
		chosen, err := intent.Profile()
		if err != nil {
			w.Log.Printf("job %s: %v", job.ID, err)
			return profile.Intent{}, profile.Profile{}, 0, "this file type cannot be analyzed yet"
		}
		return intent, chosen, upload.Size, ""
	}
	found, err := w.inspectArchive(ctx, job, samplePath)
	if err != nil {
		w.Log.Printf("job %s: archive inspection failed: %v", job.ID, err)
		if errors.Is(err, errInspectOutOfMemory) {
			return profile.Intent{}, profile.Profile{}, 0, outOfMemory
		}
		return profile.Intent{}, profile.Profile{}, 0, archiveUnsafe
	}
	if found.Code != "" {
		w.Log.Printf("job %s: archive rejected (%s): %s", job.ID, found.Code, found.Error)
		return profile.Intent{}, profile.Profile{}, 0, archiveFailure(found.Code)
	}
	kind, size := found.Choice.Primary.Kind, found.Choice.Primary.Size
	intent := profile.Intent{Kind: kind, InsideArchive: true, Encrypted: found.Package.Encrypted}
	switch {
	case upload.Kind == string(filekind.IPA):
		intent.Origin = profile.FromIOS
	case found.Package.Format == macAppFormat && kind == string(filekind.MachO):
		intent.Origin = profile.FromMac
	}
	chosen, err := intent.Profile()
	if err != nil {
		w.Log.Printf("job %s: main program in the archive is %q, which has no profile", job.ID, kind)
		if filekind.Known(kind) {
			return profile.Intent{}, profile.Profile{}, 0, "the main program in the archive is a " + kind + " file, which cannot be analyzed yet"
		}
		return profile.Intent{}, profile.Profile{}, 0, noProgramInArchive
	}
	if size <= 0 || size > upload.Size*maxExpansion {
		size = upload.Size
	}
	w.Log.Printf("job %s: archive holds a %s program of %d bytes (encrypted: %t)", job.ID, kind, size, found.Package.Encrypted)
	return intent, chosen, size, ""
}
