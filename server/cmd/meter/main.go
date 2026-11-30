package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"rea-anything/server/internal/cost"
	"rea-anything/server/internal/dshrun"
)

const (
	exitNotCompleted = 3
	pricingTimeout   = 30 * time.Second
	killTimeout      = 30 * time.Second
)

func killContainer(name string) error {
	if name == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), killTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, "docker", "rm", "--force", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("remove container %s: %w: %s", name, err, output)
	}
	return nil
}

func run() (int, error) {
	task := flag.String("task", "", "task label written to the ledger")
	ledgerPath := flag.String("ledger", ".loop/spend.jsonl", "spend ledger path")
	model := flag.String("model", "deepseek/deepseek-v4.1-flash", "model id in the pricing catalog")
	modelsURL := flag.String("models-url", "https://zenmux.ai/api/v1/models", "pricing catalog URL")
	runLimit := flag.Float64("run-limit", 0.50, "USD limit for this run")
	totalLimit := flag.Float64("total-limit", 3.00, "USD limit across the ledger")
	maxSteps := flag.Int("max-steps", 40, "model step limit")
	maxTokens := flag.Int64("max-tokens", 3_000_000, "token limit across all steps")
	timeout := flag.Duration("timeout", 10*time.Minute, "wall clock limit")
	container := flag.String("container", "", "container name force-removed when the run ends")
	flag.Parse()
	if *task == "" || flag.NArg() == 0 {
		return 2, errors.New("usage: meter -task NAME [flags] -- command [args...]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pricingCtx, cancel := context.WithTimeout(ctx, pricingTimeout)
	rates, err := cost.FetchRates(pricingCtx, &http.Client{}, *modelsURL, *model)
	cancel()
	if err != nil {
		return 1, err
	}
	meter, err := cost.NewMeter(*task, rates, cost.Limits{RunUSD: *runLimit, TotalUSD: *totalLimit}, cost.OpenLedger(*ledgerPath), time.Now)
	if err != nil {
		return 1, err
	}
	limits := dshrun.Limits{MaxSteps: *maxSteps, MaxTokens: *maxTokens, Timeout: *timeout}
	outcome, superviseErr := dshrun.Supervise(ctx, flag.Arg(0), flag.Args()[1:], meter, limits, os.Stdout, os.Stderr)
	if err := errors.Join(superviseErr, killContainer(*container)); err != nil {
		return 1, err
	}
	if err := json.NewEncoder(os.Stderr).Encode(outcome); err != nil {
		return 1, err
	}
	if outcome.Status != dshrun.StatusCompleted {
		return exitNotCompleted, nil
	}
	return 0, nil
}

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "meter:", err)
	}
	os.Exit(code)
}
