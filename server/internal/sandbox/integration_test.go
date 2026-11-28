package sandbox

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

func TestRealEngineAcceptsHardenedSpec(t *testing.T) {
	socket := os.Getenv("REA_DOCKER_SOCKET")
	image := os.Getenv("REA_RUNNER_IMAGE")
	sample := os.Getenv("REA_SAMPLE_PATH")
	if socket == "" || image == "" || sample == "" {
		t.Skip("set REA_DOCKER_SOCKET, REA_RUNNER_IMAGE and REA_SAMPLE_PATH to run against a real engine")
	}
	spec := Spec{
		Name: "rea-sandbox-integration", Image: image,
		Command:    []string{"rea", "inspect-apk-signature", "/in/sample.apk", "--json"},
		SamplePath: sample, SampleTarget: "/in/sample.apk",
		Network: "none", MemoryBytes: 2 << 30, CPUs: 1, PIDs: 256,
		Labels: map[string]string{"app": "rea-anything-test"},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var output strings.Builder
	exit, err := NewDocker(socket).Run(ctx, spec, func(stdout io.Reader) {
		if _, err := io.Copy(&output, stdout); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if exit.Code != 0 || !strings.Contains(output.String(), `"inspect_apk_signature"`) {
		t.Fatalf("exit %+v output %.300s", exit, output.String())
	}
}
