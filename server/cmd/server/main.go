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

	"rea-anything/server/internal/store"
)

const (
	shutdownGrace     = 10 * time.Second
	readHeaderTimeout = 10 * time.Second
	staleJobReason    = "worker restarted while the job was running"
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
	if err := flags.Parse(args); err != nil {
		return err
	}
	db, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		return errors.Join(fmt.Errorf("listen: %w", err), db.Close())
	}
	log.New(stderr, "", log.LstdFlags).Printf("api listening on %s", listener.Addr())
	return errors.Join(serve(ctx, listener, newMux()), db.Close())
}

func runWorker(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("worker", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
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
	log.New(stderr, "", log.LstdFlags).Printf("worker started, %d stale jobs marked failed", recovered)
	<-ctx.Done()
	return db.Close()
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
