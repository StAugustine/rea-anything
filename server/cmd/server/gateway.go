package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"time"

	"rea-anything/server/internal/executor"
	"rea-anything/server/internal/profile"
)

const tokenVariable = "REA_EXECUTOR_TOKEN"

type gatewayOptions struct {
	listen, runnerDigest, publicBase string
	memoryBytes, pids                int64
	cpus                             float64
}

func startGateway(ctx context.Context, o gatewayOptions, logger *log.Logger) (*executor.Gateway, <-chan error, error) {
	digest, err := profile.Digest()
	if err != nil {
		return nil, nil, err
	}
	peak, err := profile.PeakMemory()
	if err != nil {
		return nil, nil, err
	}
	gateway, err := executor.NewGateway(executor.Config{
		Token: strings.TrimSpace(os.Getenv(tokenVariable)), PublicBase: o.publicBase, RunnerDigest: o.runnerDigest, ProfileDigest: digest,
		Minimum: executor.Resources{MemoryBytes: max(peak, o.memoryBytes), CPUs: o.cpus, PIDs: o.pids},
		Now:     time.Now, Log: logger,
	})
	if err != nil {
		return nil, nil, err
	}
	listener, err := net.Listen("tcp", o.listen)
	if err != nil {
		return nil, nil, fmt.Errorf("listen for executors: %w", err)
	}
	logger.Printf("executor gateway listening on %s (runner %s)", listener.Addr(), o.runnerDigest)
	done := make(chan error, 1)
	go func() { done <- serve(ctx, listener, gateway) }()
	return gateway, done, nil
}

func finished() <-chan error {
	done := make(chan error, 1)
	done <- nil
	return done
}

var errRemoteWithoutGateway = errors.New("remote-lanes needs -executor-listen")

const sampleKeyVariable = "REA_EXECUTOR_SAMPLE_KEY"

func sampleKeyFromEnv() (string, error) {
	key := strings.TrimSpace(os.Getenv(sampleKeyVariable))
	if key != "" && !executor.ValidSampleKey(key) {
		return "", fmt.Errorf("%s must be 64 lowercase hex characters", sampleKeyVariable)
	}
	return key, nil
}
