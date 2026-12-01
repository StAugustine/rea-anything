package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"rea-anything/server/internal/backup"
	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
	"rea-anything/server/internal/estimate"
	"rea-anything/server/internal/filekind"
	"rea-anything/server/internal/httpapi"
	"rea-anything/server/internal/keys"
	"rea-anything/server/internal/profile"
	"rea-anything/server/internal/queue"
	"rea-anything/server/internal/remote"
	"rea-anything/server/internal/sandbox"
	"rea-anything/server/internal/store"
	"rea-anything/server/internal/upload"
	"rea-anything/server/internal/worker"
)

const (
	shutdownGrace      = 10 * time.Second
	readHeaderTimeout  = 10 * time.Second
	staleJobReason     = "worker restarted while the job was running"
	sweepInterval      = time.Minute
	leftoverInterval   = 10 * time.Minute
	defaultMaxUpload   = 100 << 20
	defaultMinFree     = 2 << 30
	defaultUploadTTL   = 6 * time.Hour
	defaultLinkTimeout = 10 * time.Minute
	defaultLinkSlots   = 2
	pricingTimeout     = 30 * time.Second
	pricingAttempts    = 3
	pricingPause       = 2 * time.Second
	keyVariable        = "ZENMUX_API_KEY"
	sealVariable       = "REA_KEY_SEAL_SECRET"
	backupKeyVariable  = "REA_BACKUP_KEY"
	userSpendCeiling   = 1_000_000
	maxTimeScale       = 4
)

type command func(ctx context.Context, args []string, stderr io.Writer) error

func commands() map[string]command {
	return map[string]command{"api": runAPI, "worker": runWorker, "executor": runExecutor,
		"takedown": moderate("takedown", "sample %s is taken down: its jobs are hidden, its queued jobs are stopped, and the file can no longer be submitted", takedown),
		"restore":  moderate("restore", "sample %s is no longer taken down: its completed jobs are public again and the file can be submitted again", restore),
		"purge":    moderate("purge", "sample %s is purged: every job and result of it is deleted for good, and the file stays blocked", purge),
		"jobs":     listJobs,
		"stats":    showStats,
		"origins":  fillOrigins,
		"backup":   archive("backup", "write an encrypted snapshot of the database to -out", backup.Create),
		"recover":  archive("recover", "rebuild the database at -db from the encrypted backup at -out; refuses to overwrite", recoverDatabase),
	}
}

func recoverDatabase(ctx context.Context, key []byte, dbPath, backupPath string) error {
	return backup.Restore(ctx, key, backupPath, dbPath)
}

func archive(name, usage string, act func(ctx context.Context, key []byte, dbPath, filePath string) error) command {
	return func(ctx context.Context, args []string, stderr io.Writer) error {
		flags := flag.NewFlagSet(name, flag.ContinueOnError)
		flags.SetOutput(stderr)
		dbPath := flags.String("db", "data/app.db", "SQLite database path")
		filePath := flags.String("out", "", "path of the encrypted backup file")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if *filePath == "" {
			return fmt.Errorf("usage: server %s -db PATH -out FILE (%s); the key is read from %s", name, usage, backupKeyVariable)
		}
		key, err := backup.ParseKey(os.Getenv(backupKeyVariable))
		if err != nil {
			return fmt.Errorf("%s: %w", backupKeyVariable, err)
		}
		if err := act(ctx, key, *dbPath, *filePath); err != nil {
			return err
		}
		_, err = fmt.Fprintf(stderr, "%s finished: %s\n", name, *filePath)
		return err
	}
}

func moderate(name, usage string, act func(context.Context, *store.Store, string) (string, error)) command {
	return func(ctx context.Context, args []string, stderr io.Writer) error {
		flags := flag.NewFlagSet(name, flag.ContinueOnError)
		flags.SetOutput(stderr)
		dbPath := flags.String("db", "data/app.db", "SQLite database path")
		jobID := flags.String("job", "", "id of the job")
		if err := flags.Parse(args); err != nil {
			return err
		}
		if *jobID == "" {
			return fmt.Errorf("usage: server %s -job ID [-db PATH]", name)
		}
		db, err := store.Open(ctx, *dbPath)
		if err != nil {
			return err
		}
		sha256, err := act(ctx, db, *jobID)
		if err != nil {
			return errors.Join(err, db.Close())
		}
		log.New(stderr, "", log.LstdFlags).Printf(usage, sha256)
		return db.Close()
	}
}

func takedown(ctx context.Context, db *store.Store, jobID string) (string, error) {
	return db.Takedown(ctx, jobID, time.Now())
}

func purge(ctx context.Context, db *store.Store, jobID string) (string, error) {
	purged, err := db.Purge(ctx, jobID, time.Now())
	if errors.Is(err, store.ErrNotTakenDown) {
		return "", fmt.Errorf("purge: take the sample down first with server takedown -job %s", jobID)
	}
	if errors.Is(err, store.ErrJobRunning) {
		return "", errors.New("purge: an analysis of this sample is still running; wait until it ends")
	}
	return fmt.Sprintf("%s (%d jobs)", purged.SHA256, purged.Jobs), err
}

func restore(ctx context.Context, db *store.Store, jobID string) (string, error) {
	return db.Restore(ctx, jobID)
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status":"ok"}`+"\n")
	})
	return mux
}

func serve(ctx context.Context, listener net.Listener, handler http.Handler) error {
	server := &http.Server{Handler: handler, ReadHeaderTimeout: readHeaderTimeout}
	failed := make(chan error, 1)
	go func() { failed <- server.Serve(listener) }()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func sealerFromEnv() (*keys.Sealer, error) {
	secret := os.Getenv(sealVariable)
	if secret == "" {
		return nil, nil
	}
	return keys.NewSealer(secret)
}

func runAPI(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("api", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addr := flags.String("addr", "127.0.0.1:8080", "listen address")
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	uploadDir := flags.String("uploads", "data/uploads", "private directory for uploaded files")
	maxUpload := flags.Int64("max-upload-bytes", defaultMaxUpload, "largest accepted upload")
	uploadTTL := flags.Duration("upload-ttl", defaultUploadTTL, "how long an uploaded file is kept")
	metricsAddr := flags.String("metrics-addr", "", "separate listen address for GET /metrics; empty turns metrics off. Never the public address: metrics are not served there")
	workerLanes := flags.Int("worker-lanes", 1, "how many platform-key analyses the worker runs at once; only used to estimate queue waits")
	userLanes := flags.Int("byok-lanes", 0, "how many extra worker lanes run only own-key jobs; only used to estimate queue waits")
	remoteLanes := flags.Int("remote-lanes", 0, "how many platform-key analyses the remote executor runs at once; only used to estimate queue waits")
	minFree := flags.Int64("min-free-bytes", defaultMinFree, "free space that must remain on the upload disk after the largest possible upload; 0 turns the check off")
	limits := queue.DefaultLimits()
	flags.IntVar(&limits.MaxQueued, "max-queued", limits.MaxQueued, "most jobs waiting at once")
	flags.IntVar(&limits.OwnerActive, "owner-active", limits.OwnerActive, "platform-key jobs one owner may have queued or running")
	flags.IntVar(&limits.OwnerDaily, "owner-daily", limits.OwnerDaily, "platform-key jobs one owner may start per day")
	flags.IntVar(&limits.IPHourly, "ip-hourly", limits.IPHourly, "uploads one address may make per hour")
	flags.IntVar(&limits.IPPlatformDaily, "ip-platform-daily", limits.IPPlatformDaily, "platform-key jobs one address may start per day, whatever owner token it sends")
	linkFetch := flags.Bool("link-fetch", false, "accept https download links and fetch the file from the server; needs outbound HTTPS (port 443) to public addresses")
	linkTimeout := flags.Duration("link-timeout", defaultLinkTimeout, "longest one download from a link may take")
	linkSlots := flags.Int("link-concurrency", defaultLinkSlots, "downloads from links running at once")
	accept := flags.String("accept", string(filekind.APK), "comma-separated file kinds accepted for analysis")
	trustedProxies := flags.String("trusted-proxies", "", "comma-separated addresses or CIDRs of proxies whose forwarding header is believed")
	trustedIPHeader := flags.String("trusted-ip-header", httpapi.DefaultForwardedHeader, "forwarding header read from trusted proxies")
	secureCookies := flags.Bool("secure-cookies", false, "mark the owner cookie Secure even when TLS ends at a proxy in front; turn on whenever the public address is HTTPS")
	if err := flags.Parse(args); err != nil {
		return err
	}
	proxies, err := httpapi.ParseTrustedProxies(*trustedProxies)
	if err != nil {
		return err
	}
	accepted, err := filekind.ParseSet(*accept)
	if err != nil {
		return err
	}
	if missing := profile.Covers(accepted); len(missing) > 0 {
		return fmt.Errorf("no analysis profile for accepted kinds %s; available: %s", strings.Join(missing, ", "), strings.Join(profile.Kinds(), ", "))
	}
	sampleKey, err := sampleKeyFromEnv()
	if err != nil {
		return err
	}
	sealer, err := sealerFromEnv()
	if err != nil {
		return err
	}
	if *maxUpload <= 0 || *uploadTTL <= 0 {
		return errors.New("max-upload-bytes and upload-ttl must be positive")
	}
	if *linkTimeout <= 0 || *linkSlots <= 0 {
		return errors.New("link-timeout and link-concurrency must be positive")
	}
	if *minFree < 0 {
		return errors.New("min-free-bytes must not be negative")
	}
	db, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen: %w", err), db.Close())
	}
	logger := log.New(stderr, "", log.LstdFlags)
	api := &httpapi.API{
		Store: db,
		Uploads: &upload.Service{
			Store: db, Dir: *uploadDir, MaxBytes: *maxUpload, Accept: accepted, TTL: *uploadTTL, Now: time.Now,
			MinFreeBytes: *minFree, FreeBytes: upload.FreeBytesOnDisk,
		},
		Log:         logger,
		Now:         time.Now,
		Events:      httpapi.DefaultEventSettings(),
		Limiter:     &queue.Limiter{Store: db, Limits: limits, Now: time.Now},
		Sealer:      sealer,
		WorkerLanes: estimate.Lanes{Platform: *workerLanes + *remoteLanes, User: *userLanes},

		TrustedIPHeader:   *trustedIPHeader,
		TrustedProxies:    proxies,
		SecureCookies:     *secureCookies,
		ExecutorSampleKey: sampleKey,
	}
	if *linkFetch {
		api.Links = remote.New(*maxUpload, *linkTimeout, *linkSlots)
	}
	mux := newMux()
	api.Routes(mux)
	logger.Printf("api listening on %s", listener.Addr())
	if *metricsAddr == "" {
		return errors.Join(serve(ctx, listener, mux), db.Close())
	}
	if *metricsAddr == *addr {
		return errors.Join(errors.New("metrics-addr must differ from addr"), listener.Close(), db.Close())
	}
	metricsListener, err := net.Listen("tcp", *metricsAddr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen for metrics: %w", err), listener.Close(), db.Close())
	}
	logger.Printf("metrics listening on %s", metricsListener.Addr())
	both, stop := context.WithCancel(ctx)
	defer stop()
	metricsDone := make(chan error, 1)
	go func() {
		metricsDone <- serve(both, metricsListener, api.Metrics())
		stop()
	}()
	publicErr := serve(both, listener, mux)
	stop()
	return errors.Join(publicErr, <-metricsDone, db.Close())
}

type workerOptions struct {
	dbPath, uploadDir, socket, image, network, runtime string
	dockerHost, runnerProxy, hostUploads               string
	executorListen, runnerDigest, executorPublicBase   string
	ledger, userLedger, model, modelsURL               string
	runLimit, dailyLimit, totalLimit, cpus, timeScale  float64
	maxSteps, concurrency, userLanes, remoteLanes      int
	maxTokens, memoryBytes, pids                       int64
	timeout, poll                                      time.Duration
}

func parseWorkerFlags(args []string, stderr io.Writer) (workerOptions, error) {
	var o workerOptions
	flags := flag.NewFlagSet("worker", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.dbPath, "db", "data/app.db", "SQLite database path")
	flags.StringVar(&o.uploadDir, "uploads", "data/uploads", "private directory for uploaded files")
	flags.StringVar(&o.socket, "docker-socket", "/var/run/docker.sock", "Docker Engine unix socket")
	flags.StringVar(&o.dockerHost, "docker-host", "", "Docker Engine address (unix:// or tcp://); overrides -docker-socket")
	flags.StringVar(&o.runnerProxy, "runner-proxy", "", "HTTP proxy the runner must use to reach the model API")
	flags.StringVar(&o.hostUploads, "host-uploads", "", "upload directory as the Docker host sees it, when the worker runs in a container")
	flags.StringVar(&o.image, "image", "rea-runner", "runner image")
	flags.StringVar(&o.network, "network", "none", "container network for the runner")
	flags.StringVar(&o.runtime, "runtime", "", "container runtime, for example runsc")
	flags.StringVar(&o.ledger, "ledger", "data/spend.jsonl", "spend ledger path")
	flags.StringVar(&o.userLedger, "user-ledger", "data/user-spend.jsonl", "spend ledger for jobs run with user keys")
	flags.StringVar(&o.model, "model", "deepseek/deepseek-v4.1-flash", "model id in the pricing catalog")
	flags.StringVar(&o.modelsURL, "models-url", "https://zenmux.ai/api/v1/models", "pricing catalog URL")
	flags.Float64Var(&o.runLimit, "run-limit", 0.50, "USD limit for one analysis")
	flags.Float64Var(&o.dailyLimit, "daily-limit", 5.00, "USD limit per UTC day across platform-key analyses; 0 disables it")
	flags.Float64Var(&o.totalLimit, "total-limit", 0, "USD limit across the whole ledger; 0 disables it")
	flags.IntVar(&o.maxSteps, "max-steps", 40, "model step limit for one analysis")
	flags.Int64Var(&o.maxTokens, "max-tokens", 3_000_000, "token limit for one analysis")
	flags.DurationVar(&o.timeout, "timeout", 10*time.Minute, "wall clock limit for one analysis")
	flags.DurationVar(&o.poll, "poll", 2*time.Second, "how often to look for queued jobs")
	flags.Int64Var(&o.memoryBytes, "memory-bytes", 4<<30, "runner memory limit")
	flags.Float64Var(&o.cpus, "cpus", 2, "runner CPU limit")
	flags.Float64Var(&o.timeScale, "time-scale", 1, "multiply every wall clock limit by this, for slower runtimes such as runsc (1 to 4)")
	flags.Int64Var(&o.pids, "pids", 512, "runner process limit")
	flags.IntVar(&o.concurrency, "concurrency", 1, "platform-key analyses run at the same time, each in its own one-shot container with its own memory and CPU limits")
	flags.IntVar(&o.userLanes, "byok-concurrency", 0, "extra lanes that only run jobs with the owner's own key; 0 leaves those jobs to idle platform lanes")
	flags.IntVar(&o.remoteLanes, "remote-lanes", 0, "lanes that run platform-key analyses on remote executors, open only while an executor is connected")
	flags.StringVar(&o.executorListen, "executor-listen", "", "address the executor gateway listens on; empty keeps it closed")
	flags.StringVar(&o.runnerDigest, "runner-digest", "", "rea.runner-digest label an executor's runner image must carry")
	flags.StringVar(&o.executorPublicBase, "executor-public-base", "", "public site URL executors may fetch samples from through the api, besides the gateway")
	if err := flags.Parse(args); err != nil {
		return o, err
	}
	if o.remoteLanes > 0 && o.executorListen == "" {
		return o, errRemoteWithoutGateway
	}
	if o.timeScale < 1 || o.timeScale > maxTimeScale {
		return o, fmt.Errorf("time-scale must be between 1 and %d", maxTimeScale)
	}
	return o, nil
}

func liveRates(modelsURL, model string) func(context.Context) (cost.Rates, error) {
	client := &http.Client{Timeout: pricingTimeout}
	return func(ctx context.Context) (cost.Rates, error) {
		return cost.FetchRatesPatiently(ctx, client, modelsURL, model, pricingAttempts, pricingPause)
	}
}

func runWorker(ctx context.Context, args []string, stderr io.Writer) error {
	o, err := parseWorkerFlags(args, stderr)
	if err != nil {
		return err
	}
	sealer, err := sealerFromEnv()
	if err != nil {
		return err
	}
	engine := sandbox.NewDocker(o.socket)
	if o.dockerHost != "" {
		if engine, err = sandbox.NewDockerHost(o.dockerHost); err != nil {
			return err
		}
	}
	startup := context.WithoutCancel(ctx)
	db, err := store.Open(startup, o.dbPath)
	if err != nil {
		return err
	}
	recovered, err := db.FailRunningJobs(startup, staleJobReason, time.Now())
	if err != nil {
		return errors.Join(err, db.Close())
	}
	logger := log.New(stderr, "", log.LstdFlags)
	logger.Printf("worker started, %d stale jobs marked failed", recovered)
	sweeper := &upload.Service{Store: db, Dir: o.uploadDir, Now: time.Now}
	swept := make(chan struct{})
	go func() {
		sweepExpired(ctx, sweeper, logger, sweepInterval)
		close(swept)
	}()
	reaped := make(chan struct{})
	go func() {
		removeLeftovers(ctx, engine, db, logger, leftoverInterval)
		close(reaped)
	}()
	apiKey := os.Getenv(keyVariable)
	runner := &worker.Worker{
		Store: db, Sandbox: engine, Rates: liveRates(o.modelsURL, o.model),
		Ledger:     cost.OpenLedger(o.ledger),
		CostLimits: cost.Limits{RunUSD: o.runLimit, DailyUSD: o.dailyLimit, TotalUSD: o.totalLimit},
		RunLimits:  dshrun.Limits{MaxSteps: o.maxSteps, MaxTokens: o.maxTokens, Timeout: o.timeout},
		Image:      o.image, Network: o.network, Runtime: o.runtime,
		MemoryBytes: o.memoryBytes, CPUs: o.cpus, PIDs: o.pids, TimeScale: o.timeScale,
		APIKey: apiKey, Sealer: sealer, UserLedger: cost.OpenLedger(o.userLedger),
		UserLimits:  cost.Limits{RunUSD: o.runLimit, TotalUSD: userSpendCeiling},
		RunnerProxy: o.runnerProxy, HostUploads: o.hostUploads,
		Poll: o.poll, Log: logger, Now: time.Now, Concurrency: o.concurrency,
		UserLanes: o.userLanes,
	}
	gatewayDone := finished()
	if o.executorListen != "" {
		gateway, done, err := startGateway(ctx, gatewayOptions{
			listen: o.executorListen, runnerDigest: o.runnerDigest, publicBase: o.executorPublicBase,
			memoryBytes: o.memoryBytes, cpus: o.cpus, pids: o.pids,
		}, logger)
		if err != nil {
			return errors.Join(err, db.Close())
		}
		runner.Remote, runner.RemoteLanes, gatewayDone = gateway.Sandbox(o.image), o.remoteLanes, done
	}
	runErr := runner.Run(ctx)
	if runErr != nil {
		return errors.Join(runErr, db.Close())
	}
	<-swept
	<-reaped
	return errors.Join(<-gatewayDone, db.Close())
}

func removeLeftovers(ctx context.Context, engine worker.Leftovers, db *store.Store, logger *log.Logger, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		if removed, err := worker.RemoveLeftovers(context.WithoutCancel(ctx), engine, db); err != nil {
			logger.Printf("remove leftover sandboxes: %v", err)
		} else if removed > 0 {
			logger.Printf("removed %d leftover sandboxes", removed)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func sweepExpired(ctx context.Context, uploads *upload.Service, logger *log.Logger, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		removed, err := uploads.Sweep(context.WithoutCancel(ctx))
		if err != nil {
			logger.Printf("sweep expired uploads: %v", err)
		} else if removed > 0 {
			logger.Printf("removed %d expired uploads", removed)
		}
		if abandoned, err := uploads.SweepSessions(context.WithoutCancel(ctx)); err != nil {
			logger.Printf("sweep unfinished uploads: %v", err)
		} else if abandoned > 0 {
			logger.Printf("removed %d unfinished uploads", abandoned)
		}
		if strays, err := uploads.SweepStrays(context.WithoutCancel(ctx)); err != nil {
			logger.Printf("sweep stray upload files: %v", err)
		} else if strays > 0 {
			logger.Printf("removed %d stray upload files", strays)
		}
		if _, err := uploads.Store.DeleteOrphanKeys(context.WithoutCancel(ctx)); err != nil {
			logger.Printf("delete orphan keys: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func dispatch(ctx context.Context, args []string, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: server <api|worker|takedown|restore|purge|jobs|stats|backup|recover> [flags]")
	}
	run, ok := commands()[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q, want api, worker, takedown, restore, purge, jobs, stats, backup or recover", args[0])
	}
	return run(ctx, args[1:], stderr)
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := dispatch(ctx, os.Args[1:], os.Stderr)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "server:", err)
		os.Exit(1)
	}
}
