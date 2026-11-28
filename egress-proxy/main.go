package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const shutdownGrace = 5 * time.Second

func run(args []string) error {
	flags := flag.NewFlagSet("egress-proxy", flag.ContinueOnError)
	listen := flags.String("listen", ":3128", "listen address")
	allow := flags.String("allow", "", "comma-separated host:port destinations that may be tunnelled to")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *allow == "" {
		return errors.New("usage: egress-proxy -allow host:port[,host:port] [-listen :3128]")
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)
	proxy, err := NewProxy(strings.Split(*allow, ","), false, logger)
	if err != nil {
		return err
	}
	server := proxy.Server(*listen)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	logger.Printf("egress proxy on %s allowing %s", *listen, *allow)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "egress-proxy:", err)
		os.Exit(1)
	}
}
