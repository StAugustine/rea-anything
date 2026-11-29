package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"rea-anything/server/internal/appid"
)

const publiclyListed = `j.visibility = '` + VisibilityPublic + `' AND j.status = '` + StatusCompleted + `' AND j.taken_down = 0`

func (s *Store) SetJobApp(ctx context.Context, jobID string, app appid.App, now time.Time) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO job_apps (job_id, app_id, app_key, platform, identifier, version, build, signer, verified, team, created_at)
		 SELECT id, ?, ?, ?, ?, ?, ?, ?, ?, ?, ? FROM jobs WHERE id = ? AND status = ?
		 ON CONFLICT (job_id) DO NOTHING`,
		app.ID, app.Key, app.Platform, app.Identifier, app.Version, app.Build, app.Signer, app.Verified, app.Team, millis(now), jobID, StatusRunning)
	if err != nil {
		return fmt.Errorf("set job app: %w", err)
	}
	return nil
}

func (s *Store) JobApp(ctx context.Context, jobID string) (appid.App, bool, error) {
	var app appid.App
	err := s.db.QueryRowContext(ctx,
		`SELECT app_id, app_key, platform, identifier, version, build, signer, verified, team FROM job_apps WHERE job_id = ?`, jobID).
		Scan(&app.ID, &app.Key, &app.Platform, &app.Identifier, &app.Version, &app.Build, &app.Signer, &app.Verified, &app.Team)
	if errors.Is(err, sql.ErrNoRows) {
		return appid.App{}, false, nil
	}
	if err != nil {
		return appid.App{}, false, fmt.Errorf("job app: %w", err)
	}
	return app, true, nil
}

type AppFilter struct {
	Query    string
	Platform string
}

type AppSummary struct {
	App      appid.App
	Versions int
	Latest   time.Time
}

type AppVersion struct {
	Listing Listing
	Version string
	Build   string
}

func (s *Store) summaries(ctx context.Context, action, where string, args ...any) (apps []AppSummary, err error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT a.app_id, a.platform, a.identifier, a.signer, a.verified, a.team, COUNT(*), MAX(j.finished_at)
		 FROM job_apps a JOIN jobs j ON j.id = a.job_id
		 WHERE `+publiclyListed+` AND `+where+`
		 GROUP BY a.app_id ORDER BY MAX(j.finished_at) DESC, a.app_id LIMIT ?`, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var item AppSummary
		var latest int64
		if err := rows.Scan(&item.App.ID, &item.App.Platform, &item.App.Identifier, &item.App.Signer, &item.App.Verified, &item.App.Team, &item.Versions, &latest); err != nil {
			return nil, fmt.Errorf("%s: %w", action, err)
		}
		item.Latest = fromMillis(latest)
		apps = append(apps, item)
	}
	return apps, rows.Err()
}

func (s *Store) PublicApps(ctx context.Context, filter AppFilter, limit int) ([]AppSummary, error) {
	where, args := `1 = 1`, []any{}
	if filter.Platform != "" {
		where += ` AND a.platform = ?`
		args = append(args, filter.Platform)
	}
	if filter.Query != "" {
		where += ` AND a.identifier LIKE ? ESCAPE '\'`
		args = append(args, `%`+likeEscaper.Replace(filter.Query)+`%`)
	}
	return s.summaries(ctx, "list public apps", where, append(args, limit)...)
}

func (s *Store) PublicApp(ctx context.Context, appID string) (AppSummary, bool, error) {
	found, err := s.summaries(ctx, "public app", `a.app_id = ?`, appID, 1)
	if err != nil || len(found) == 0 {
		return AppSummary{}, false, err
	}
	return found[0], true, nil
}

func (s *Store) PublicAppsNamed(ctx context.Context, platform, identifier, exceptID string, limit int) ([]AppSummary, error) {
	return s.summaries(ctx, "apps sharing an identifier", `a.platform = ? AND a.identifier = ? AND a.app_id != ?`, platform, identifier, exceptID, limit)
}

func (s *Store) PublicAppVersions(ctx context.Context, appID string, limit int) (versions []AppVersion, err error) {
	listings, err := s.list(ctx, "list app versions",
		`j.id IN (SELECT job_id FROM job_apps WHERE app_id = ?) AND `+publiclyListed, `j.finished_at DESC, j.id`, appID, limit)
	if err != nil || len(listings) == 0 {
		return nil, err
	}
	ids := make([]any, 0, len(listings))
	for _, listing := range listings {
		ids = append(ids, listing.Job.ID)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT job_id, version, build FROM job_apps WHERE job_id IN (?`+strings.Repeat(`, ?`, len(ids)-1)+`)`, ids...)
	if err != nil {
		return nil, fmt.Errorf("list app versions: %w", err)
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	named := map[string][2]string{}
	for rows.Next() {
		var id, version, build string
		if err := rows.Scan(&id, &version, &build); err != nil {
			return nil, fmt.Errorf("list app versions: %w", err)
		}
		named[id] = [2]string{version, build}
	}
	for _, listing := range listings {
		versions = append(versions, AppVersion{Listing: listing, Version: named[listing.Job.ID][0], Build: named[listing.Job.ID][1]})
	}
	return versions, rows.Err()
}
