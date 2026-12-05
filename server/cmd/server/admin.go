package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"rea-anything/server/internal/origin"
	"rea-anything/server/internal/store"
)

const (
	ownerShown   = 8
	errorShown   = 60
	defaultShown = 50
	mostShown    = 1000
)

var (
	report        io.Writer = os.Stdout
	knownStatuses           = []string{"queued", "running", "completed", "failed", "timeout", "budget_exceeded", "step_limit", "token_limit"}
)

func clock(at *time.Time) string {
	if at == nil {
		return "-"
	}
	return at.UTC().Format("01-02 15:04:05")
}

func took(job store.AdminJob) string {
	if job.StartedAt == nil || job.FinishedAt == nil {
		return "-"
	}
	return job.FinishedAt.Sub(*job.StartedAt).Round(time.Second).String()
}

func oneLine(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > limit {
		return text[:limit] + "…"
	}
	return text
}

func flagsOf(job store.AdminJob) string {
	marks := []string{}
	if !job.TakenDown && job.Status == store.StatusCompleted {
		marks = append(marks, "public")
	}
	if job.TakenDown {
		marks = append(marks, "taken-down")
	}
	if job.KeySource == store.KeyUser {
		marks = append(marks, "own-key")
	}
	if len(marks) == 0 {
		return "-"
	}
	return strings.Join(marks, ",")
}

func listJobs(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("jobs", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	status := flags.String("status", "", "only jobs in this status: "+strings.Join(knownStatuses, ", "))
	limit := flags.Int("limit", defaultShown, "most jobs to list, newest first")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *status != "" && !contains(knownStatuses, *status) {
		return fmt.Errorf("unknown status %q, want one of %s", *status, strings.Join(knownStatuses, ", "))
	}
	if *limit <= 0 || *limit > mostShown {
		return fmt.Errorf("limit must be between 1 and %d", mostShown)
	}
	db, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	jobs, err := db.AdminJobs(ctx, *status, *limit)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	table := tabwriter.NewWriter(report, 0, 4, 2, ' ', 0)
	rows := []string{"ID\tSTATUS\tKIND\tBYTES\tCREATED (UTC)\tTOOK\tSTEPS\tUSD\tOWNER\tFLAGS\tERROR"}
	for _, job := range jobs {
		rows = append(rows, fmt.Sprintf("%s\t%s\t%s\t%d\t%s\t%s\t%d\t%.4f\t%s\t%s\t%s",
			job.ID, job.Status, job.Kind, job.Size, clock(&job.CreatedAt), took(job), job.Steps, job.SpentUSD,
			oneLine(job.Owner, ownerShown), flagsOf(job), oneLine(job.Error, errorShown)))
	}
	_, writeErr := io.WriteString(table, strings.Join(rows, "\n")+"\n")
	return errors.Join(writeErr, table.Flush(), db.Close())
}

func contains(list []string, wanted string) bool {
	for _, item := range list {
		if item == wanted {
			return true
		}
	}
	return false
}

func tallyRows(title string, tallies []store.Tally) []string {
	rows := []string{title + "\tJOBS\tUSD"}
	for _, item := range tallies {
		rows = append(rows, fmt.Sprintf("  %s\t%d\t%.4f", item.Name, item.Jobs, item.SpentUSD))
	}
	return append(rows, "\t\t")
}

func showStats(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("stats", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	db, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	now := time.Now()
	health, err := db.Health(ctx, now)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	totals, err := db.Totals(ctx)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	typical, err := db.TypicalRunSeconds(ctx, defaultShown)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	platform, err := db.PlatformStatus(ctx)
	if err != nil {
		return errors.Join(err, db.Close())
	}
	waiting := "-"
	if health.OldestQueued != nil {
		waiting = now.Sub(*health.OldestQueued).Round(time.Second).String()
	}
	rows := []string{
		fmt.Sprintf("queued\t%d\t", health.Queued),
		fmt.Sprintf("running\t%d\t", health.Running),
		fmt.Sprintf("oldest queued job has waited\t%s\t", waiting),
		fmt.Sprintf("platform key\t%s\t", platformKeyState(platform, now)),
		fmt.Sprintf("platform lanes open\t%s\t", platformLanes(platform, now)),
		fmt.Sprintf("typical run of the last %d completed\t%s\t", defaultShown, (time.Duration(typical) * time.Second).String()),
		fmt.Sprintf("spent today (UTC), platform key\t%.4f\t", health.PlatformSpendUSD),
		fmt.Sprintf("spent today (UTC), user keys\t%.4f\t", health.UserSpendUSD),
		fmt.Sprintf("stored uploads\t%d\t%d bytes", health.StoredUploads, health.StoredBytes),
		fmt.Sprintf("unfinished uploads in parts\t%d\t", health.OpenSessions),
		fmt.Sprintf("distinct owners\t%d\t", totals.Owners),
		fmt.Sprintf("public reports\t%d\t", totals.Public),
		fmt.Sprintf("jobs taken down\t%d\t", totals.TakenDown),
		"\t\t",
	}
	rows = append(rows, tallyRows("BY STATUS", totals.ByStatus)...)
	rows = append(rows, tallyRows("BY KIND", totals.ByKind)...)
	rows = append(rows, tallyRows("BY KEY", totals.ByKeySource)...)
	table := tabwriter.NewWriter(report, 0, 4, 2, ' ', 0)
	_, writeErr := io.WriteString(table, strings.Join(rows, "\n")+"\n")
	return errors.Join(writeErr, table.Flush(), db.Close())
}

func platformKeyState(status store.PlatformStatus, now time.Time) string {
	if status.Pause == nil {
		return "usable"
	}
	pause := status.Pause
	return fmt.Sprintf("paused (%s) for %s, %d failed probes, next probe in %s", pause.Reason,
		now.Sub(pause.Since).Round(time.Second), pause.Probes, max(pause.ProbeAt.Sub(now), 0).Round(time.Second))
}

func platformLanes(status store.PlatformStatus, now time.Time) string {
	if status.LanesAt == nil {
		return "never reported"
	}
	return fmt.Sprintf("%d, reported %s ago", status.OpenLanes, now.Sub(*status.LanesAt).Round(time.Second))
}

func fillOrigins(ctx context.Context, args []string, stderr io.Writer) error {
	flags := flag.NewFlagSet("origins", flag.ContinueOnError)
	flags.SetOutput(stderr)
	dbPath := flags.String("db", "data/app.db", "SQLite database path")
	all := flags.Bool("all", false, "recompute every origin, not only the missing ones; use after the rules change")
	if err := flags.Parse(args); err != nil {
		return err
	}
	db, err := store.Open(ctx, *dbPath)
	if err != nil {
		return err
	}
	entries := 0
	findings, err := db.RewriteEvidence(ctx, func(evidence []store.Evidence) bool {
		touched := false
		for index := range evidence {
			item := &evidence[index]
			place := origin.Normalize(item.Source)
			if item.Origin != nil && (!*all || *item.Origin == place) {
				continue
			}
			item.Origin = &place
			entries++
			touched = true
		}
		return touched
	})
	if err != nil {
		return errors.Join(err, db.Close())
	}
	_, writeErr := fmt.Fprintf(report, "origins written for %d evidence entries in %d findings\n", entries, findings)
	return errors.Join(writeErr, db.Close())
}
