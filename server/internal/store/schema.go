package store

type column struct {
	table string
	name  string
}

var droppedIndexes = []string{"jobs_public"}

var droppedTables = []string{"jobs_kept_local"}

var droppedColumns = []column{
	{table: "jobs", name: "visibility"},
	{table: "jobs", name: "public_evidence"},
}

const schema = `
CREATE TABLE IF NOT EXISTS uploads (
	id TEXT PRIMARY KEY,
	owner TEXT NOT NULL,
	sha256 TEXT NOT NULL,
	filename TEXT NOT NULL,
	kind TEXT NOT NULL,
	size INTEGER NOT NULL,
	path TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL,
	deleted_at INTEGER
);
CREATE INDEX IF NOT EXISTS uploads_expiry ON uploads (expires_at) WHERE deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS upload_sessions (
	id TEXT PRIMARY KEY,
	owner TEXT NOT NULL,
	filename TEXT NOT NULL,
	size INTEGER NOT NULL,
	platform_key INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS upload_sessions_owner ON upload_sessions (owner);

CREATE TABLE IF NOT EXISTS jobs (
	id TEXT PRIMARY KEY,
	upload_id TEXT NOT NULL REFERENCES uploads (id),
	owner TEXT NOT NULL,
	status TEXT NOT NULL,
	key_source TEXT NOT NULL,
	error TEXT NOT NULL DEFAULT '',
	report TEXT NOT NULL DEFAULT '',
	spent_usd REAL NOT NULL DEFAULT 0,
	steps INTEGER NOT NULL DEFAULT 0,
	overview TEXT NOT NULL DEFAULT '',
	redactions INTEGER NOT NULL DEFAULT 0,
	taken_down INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	started_at INTEGER,
	finished_at INTEGER
);
CREATE INDEX IF NOT EXISTS jobs_queue ON jobs (created_at) WHERE status = 'queued';

CREATE TABLE IF NOT EXISTS findings (
	job_id TEXT NOT NULL REFERENCES jobs (id),
	seq INTEGER NOT NULL,
	category TEXT NOT NULL,
	label TEXT NOT NULL,
	summary TEXT NOT NULL,
	evidence TEXT NOT NULL,
	confidence TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	PRIMARY KEY (job_id, seq)
);

CREATE TABLE IF NOT EXISTS job_keys (
	job_id TEXT PRIMARY KEY REFERENCES jobs (id),
	sealed BLOB NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS rate_events (
	subject TEXT NOT NULL,
	at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS rate_events_lookup ON rate_events (subject, at);
CREATE INDEX IF NOT EXISTS jobs_listed ON jobs (finished_at) WHERE status = 'completed' AND taken_down = 0;
CREATE INDEX IF NOT EXISTS jobs_owner ON jobs (owner, created_at);

CREATE TABLE IF NOT EXISTS takedowns (
	sha256 TEXT PRIMARY KEY,
	job_id TEXT NOT NULL,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_returns (
	job_id TEXT PRIMARY KEY REFERENCES jobs (id),
	returns INTEGER NOT NULL,
	returned_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_activity (
	job_id TEXT PRIMARY KEY,
	tool TEXT NOT NULL,
	symbol TEXT NOT NULL DEFAULT '',
	in_flight INTEGER NOT NULL,
	calls INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_prep (
	job_id TEXT PRIMARY KEY,
	phase TEXT NOT NULL,
	done INTEGER NOT NULL,
	total INTEGER NOT NULL,
	updated_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS job_apps (
	job_id TEXT PRIMARY KEY REFERENCES jobs (id),
	app_id TEXT NOT NULL,
	app_key TEXT NOT NULL,
	platform TEXT NOT NULL,
	identifier TEXT NOT NULL,
	version TEXT NOT NULL DEFAULT '',
	build TEXT NOT NULL DEFAULT '',
	signer TEXT NOT NULL DEFAULT '',
	verified INTEGER NOT NULL,
	team TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS job_apps_id ON job_apps (app_id);
CREATE INDEX IF NOT EXISTS job_apps_identifier ON job_apps (platform, identifier);

CREATE TABLE IF NOT EXISTS platform_status (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	pause_reason TEXT NOT NULL DEFAULT '',
	paused_at INTEGER,
	probe_at INTEGER,
	probes INTEGER NOT NULL DEFAULT 0,
	open_lanes INTEGER NOT NULL DEFAULT 0,
	lanes_at INTEGER
);

CREATE TABLE IF NOT EXISTS reports (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	job_id TEXT NOT NULL REFERENCES jobs (id),
	reason TEXT NOT NULL,
	created_at INTEGER NOT NULL
);
`
