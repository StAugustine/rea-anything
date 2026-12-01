package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/executor"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/sandbox"
)

const (
	runnerDigestLabel = "rea.runner-digest"
	executorHTTPLimit = 2 * time.Minute
	sampleFetchLimit  = 30 * time.Minute
)

type executorOptions struct {
	name, connect, dockerHost, image, runtime, network          string
	runnerProxy, samples, hostSamples, ledger, model, modelsURL string
	publicBase, publicProxy                                     string
	lanes, maxSteps                                             int
	memoryBytes, pids, maxTokens, cacheBytes                    int64
	cpus, runLimit, dailyLimit                                  float64
}

func parseExecutorFlags(args []string, stderr io.Writer) (executorOptions, error) {
	var o executorOptions
	flags := flag.NewFlagSet("executor", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.name, "name", "", "name this executor reports to the host")
	flags.StringVar(&o.connect, "connect", "", "executor gateway URL on the host, for example http://100.97.183.100:8470")
	flags.StringVar(&o.dockerHost, "docker-host", "unix:///var/run/docker.sock", "Docker Engine address (unix:// or tcp://)")
	flags.StringVar(&o.image, "image", "rea-runner", "local runner image")
	flags.StringVar(&o.runtime, "runtime", "", "container runtime, for example runsc")
	flags.StringVar(&o.network, "network", "", "container network the runner reaches the model through")
	flags.StringVar(&o.runnerProxy, "runner-proxy", "", "HTTP proxy the runner must use to reach the model API")
	flags.StringVar(&o.samples, "samples", "/samples", "private directory for fetched samples, as this process sees it")
	flags.StringVar(&o.hostSamples, "host-samples", "", "the same directory as the Docker host sees it")
	flags.StringVar(&o.ledger, "ledger", "/data/executor-spend.jsonl", "this executor's own spend ledger")
	flags.StringVar(&o.model, "model", "deepseek/deepseek-v4.1-flash", "model id in the pricing catalog")
	flags.StringVar(&o.modelsURL, "models-url", "https://zenmux.ai/api/v1/models", "pricing catalog URL")
	flags.StringVar(&o.publicBase, "public-base", "", "public site URL the host signs sample links for; empty fetches samples through the gateway only")
	flags.StringVar(&o.publicProxy, "public-proxy", "", "HTTP proxy for fetching samples from the public site")
	flags.IntVar(&o.lanes, "lanes", 1, "analyses run at the same time")
	flags.IntVar(&o.maxSteps, "max-steps", 60, "model step ceiling this executor enforces on its own")
	flags.Int64Var(&o.maxTokens, "max-tokens", 5_000_000, "token ceiling this executor enforces on its own")
	flags.Int64Var(&o.memoryBytes, "memory-bytes", 8<<30, "largest runner memory limit this executor accepts")
	flags.Float64Var(&o.cpus, "cpus", 2, "largest runner CPU limit this executor accepts")
	flags.Int64Var(&o.pids, "pids", 512, "largest runner process limit this executor accepts")
	flags.Float64Var(&o.runLimit, "run-limit", 0.50, "USD this executor lets one analysis spend")
	flags.Float64Var(&o.dailyLimit, "daily-limit", 3.00, "USD this executor lets its key spend per UTC day")
	flags.Int64Var(&o.cacheBytes, "cache-bytes", 8<<30, "bytes of samples kept for retries until each upload expires; 0 keeps none")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if o.name == "" || o.connect == "" || o.network == "" || o.hostSamples == "" {
		return o, errors.New("executor needs -name, -connect, -network and -host-samples")
	}
	return o, nil
}

func clearSamples(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var failed []error
	for _, entry := range entries {
		if entry.Name() == executor.CacheDirName {
			continue
		}
		failed = append(failed, os.RemoveAll(filepath.Join(dir, entry.Name())))
	}
	return errors.Join(failed...)
}

func removeOwnLeftovers(ctx context.Context, engine *sandbox.Docker, name string, logger *log.Logger) error {
	found, err := engine.Labeled(ctx, executor.ExecutorLabel, name)
	if err != nil {
		return err
	}
	for _, leftover := range found {
		if err := engine.Remove(leftover.ID); err != nil {
			return err
		}
	}
	if len(found) > 0 {
		logger.Printf("removed %d leftover runner containers", len(found))
	}
	return nil
}

const (
	ratesFresh     = 10 * time.Minute
	dockerAttempts = 30
	dockerPause    = 2 * time.Second
)

func patiently(ctx context.Context, read func() (string, error)) (string, error) {
	var err error
	for range dockerAttempts {
		var value string
		if value, err = read(); err == nil {
			return value, nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(dockerPause):
		}
	}
	return "", err
}

func cachedRates(fetch func(context.Context) (cost.Rates, error), fresh time.Duration, now func() time.Time) func(context.Context) (cost.Rates, error) {
	var mu sync.Mutex
	var kept cost.Rates
	var at time.Time
	return func(ctx context.Context) (cost.Rates, error) {
		mu.Lock()
		defer mu.Unlock()
		if !at.IsZero() && now().Sub(at) < fresh {
			return kept, nil
		}
		current, err := fetch(ctx)
		if err != nil {
			return cost.Rates{}, err
		}
		kept, at = current, now()
		return kept, nil
	}
}

func proxiedClient(proxy string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	if proxy != "" {
		parsed, err := url.Parse(proxy)
		if err != nil || parsed.Scheme != "http" || parsed.Host == "" {
			return nil, fmt.Errorf("public-proxy must be an http:// proxy URL, got %q", proxy)
		}
		transport.Proxy = http.ProxyURL(parsed)
	}
	return &http.Client{Transport: transport, Timeout: sampleFetchLimit}, nil
}

func runExecutor(ctx context.Context, args []string, stderr io.Writer) error {
	o, err := parseExecutorFlags(args, stderr)
	if err != nil {
		return err
	}
	logger := log.New(stderr, "", log.LstdFlags)
	token := strings.TrimSpace(os.Getenv(tokenVariable))
	if token == "" {
		return fmt.Errorf("executor needs %s", tokenVariable)
	}
	key := os.Getenv(keyVariable)
	if key == "" {
		return fmt.Errorf("executor needs %s", keyVariable)
	}
	engine, err := sandbox.NewDockerHost(o.dockerHost)
	if err != nil {
		return err
	}
	startup := context.WithoutCancel(ctx)
	runnerDigest, err := patiently(startup, func() (string, error) { return engine.ImageLabel(startup, o.image, runnerDigestLabel) })
	if err != nil {
		return err
	}
	if runnerDigest == "" {
		return fmt.Errorf("runner image %s carries no %s label; build it with tools/runner-digest.sh", o.image, runnerDigestLabel)
	}
	profileDigest, err := profile.Digest()
	if err != nil {
		return err
	}
	if err := errors.Join(removeOwnLeftovers(startup, engine, o.name, logger), clearSamples(o.samples)); err != nil {
		return err
	}
	publicClient, err := proxiedClient(o.publicProxy)
	if err != nil {
		return err
	}
	rates := cachedRates(liveRates(o.modelsURL, o.model), ratesFresh, time.Now)
	ledger := cost.OpenLedger(o.ledger)
	agent := &executor.Agent{
		Name: o.name, Server: strings.TrimRight(o.connect, "/"), Token: token,
		Client: &http.Client{Timeout: executorHTTPLimit}, Engine: engine,
		PublicBase: strings.TrimRight(o.publicBase, "/"), PublicClient: publicClient,
		Image: o.image, Runtime: o.runtime, Network: o.network, RunnerProxy: o.runnerProxy, Key: key,
		RunnerDigest: runnerDigest, ProfileDigest: profileDigest, Arch: runtime.GOARCH, Lanes: o.lanes,
		Ceiling:   executor.Resources{MemoryBytes: o.memoryBytes, CPUs: o.cpus, PIDs: o.pids},
		SampleDir: o.samples, HostSampleDir: o.hostSamples, CacheBytes: o.cacheBytes,
		Recorder: func(ctx context.Context, job string) (dshrun.Recorder, error) {
			current, err := rates(ctx)
			if err != nil {
				return nil, err
			}
			return cost.NewMeter(job, current, cost.Limits{RunUSD: o.runLimit, DailyUSD: o.dailyLimit}, ledger, time.Now)
		},
		Limits:  dshrun.Limits{MaxSteps: o.maxSteps, MaxTokens: o.maxTokens, Timeout: time.Hour},
		Timings: executor.DefaultAgentTimings(),
		Log:     logger,
	}
	if _, err := rates(startup); err != nil {
		logger.Printf("pricing not reachable yet, will retry per run: %v", err)
	}
	logger.Printf("executor %s starting: runner %s, %d lanes", o.name, runnerDigest, o.lanes)
	return agent.Run(ctx)
}
