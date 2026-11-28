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
	"syscall"
	"time"

	"rea-anything/server/internal/httpapi"
	"rea-anything/server/internal/store"
	"rea-anything/server/internal/upload"
)

const (
	shutdownGrace     = 10 * time.Second
	readHeaderTimeout = 10 * time.Second
	staleJobReason    = "worker restarted while the job was running"
	sweepInterval     = time.Minute
	defaultMaxUpload  = 100 << 20
	defaultUploadTTL  = 24 * time.Hour
)

type command func(ctx context.Context, args []string, stderr io.Writer) error

func commands() map[string]command {
	return map[string]command{"api": runAPI, "worker": runWorker}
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

func runAPI(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("api", flag.ContinueOnError)
	flags.SetOutput(stderr)
	addr := flags.String("addr", "127.0.0.1:8080", "listen address")
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	uploadDir := flags.String("uploads", "data/uploads", "private directory for uploaded files")
	maxUpload := flags.Int64("max-upload-bytes", defaultMaxUpload, "largest accepted upload")
	uploadTTL := flags.Duration("upload-ttl", defaultUploadTTL, "how long an uploaded file is kept")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *maxUpload <= 0 || *uploadTTL <= 0 {
		return errors.New("max-upload-bytes and upload-ttl must be positive")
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
		Store:   db,
		Uploads: &upload.Service{Store: db, Dir: *uploadDir, MaxBytes: *maxUpload, TTL: *uploadTTL, Now: time.Now},
		Log:     logger,
		Now:     time.Now,
	}
	mux := newMux()
	api.Routes(mux)
	logger.Printf("api listening on %s", listener.Addr())
	return errors.Join(serve(ctx, listener, mux), db.Close())
}

func runWorker(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("worker", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	uploadDir := flags.String("uploads", "data/uploads", "private directory for uploaded files")
	if err := flags.Parse(args); err != nil {
		return err
	}
	startup := context.WithoutCancel(ctx)
	db, err := store.Open(startup, *dbPath)
	if err != nil {
		return err
	}
	recovered, err := db.FailRunningJobs(startup, staleJobReason, time.Now())
	if err != nil {
		return errors.Join(err, db.Close())
	}
	logger := log.New(stderr, "", log.LstdFlags)
	logger.Printf("worker started, %d stale jobs marked failed", recovered)
	sweeper := &upload.Service{Store: db, Dir: *uploadDir, Now: time.Now}
	sweepExpired(ctx, sweeper, logger, sweepInterval)
	return db.Close()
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
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func dispatch(ctx context.Context, args []string, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: server <api|worker> [flags]")
	}
	run, ok := commands()[args[0]]
	if !ok {
		return fmt.Errorf("unknown command %q, want api or worker", args[0])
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
