---
description: "PikoCI server configuration. All flags, environment variables, database backends, metrics, health checks, and signal handling."
---

# Server Configuration

Start the PikoCI server with:

```bash
pikoci server [flags]
```

## Flags

| Flag | Alias | Default | Required | Description |
|------|-------|---------|----------|-------------|
| `--port` | `-p` | `8080` | no | HTTP port |
| `--jwt-secret` | | | **yes** | Secret used to sign JWT tokens |
| `--users` | | | no | List of `USERNAME:HASHED_PASSWORD` pairs |
| `--db-system` | | `mem` | no | Database backend: `mem`, `sqlite`, `mysql`, `postgresql` |
| `--db-host` | | | no | Database host |
| `--db-port` | | | no | Database port |
| `--db-user` | | | no | Database user |
| `--db-password` | | | no | Database password |
| `--db-name` | | | no | Database name. For `sqlite`, the path of the database file (default: `pikoci/pikoci.db` in the XDG data directory) |
| `--run-migrations` | | `true` | no | Run database migrations on startup |
| `--run-worker` | | `true` | no | Run an embedded worker |
| `--concurrency` | | `1` | no | Number of worker goroutines |
| `--drain-timeout` | | `10m` | no | Max time to wait for in-flight jobs during graceful shutdown (`SIGQUIT`) |
| `--log-level` | | `info` | no | Log level: `debug`, `info`, `warn`, `error` |
| `--external-url` | | | no | Public URL users reach the server at (e.g., `https://ci.example.com`). It is the base of the `/auth/oauth/<provider>/callback` redirect URI. When unset, the URL is derived from each request (`X-Forwarded-Proto`/`X-Forwarded-Host`/`X-Forwarded-Port`, else scheme and `Host`); set it when the server is reachable under several hostnames or the proxy does not forward the original host. |
| `--session-lifetime` | | `0` | no | Maximum session duration before re-login is required. Supports Go duration syntax plus days/weeks/months (e.g. `24h`, `7d`, `30d`). `0` means sessions never expire. |
| `--default-check-interval` | | `@every 1m` | no | Check schedule for resources with no `check_interval`, as cron syntax or `@every <duration>` (minimum 10s). Prefer `@every`: a cron expression makes every such resource due at the same moment. `cron` resources are not affected. |
| `--keep-versions` | | `0` | no | Number of versions each resource keeps. When a resource gets a new version, its versions older than the newest N are deleted, except those a build, a build's get step, a job baseline or a pin still references. A `cron` resource adds a version per tick, so set this on a server with a frequent cron. `0` keeps every version. |
| `--config` | `-c` | | no | Path to a config file |
| `--team-canonical` | | `main` | no | Team to use for `--pipeline-*` flags |
| `--pipeline-config` | | | no | Load a pipeline config file at startup |
| `--vars` | `-v` | | no | Path to a JSON vars file for the startup pipeline |
| `--pipeline-name` | `-n` | | no | Name for the startup pipeline |

## Environment variables

All flags can be set via environment variables. Use the flag name in uppercase with hyphens replaced by underscores:

```
<FLAG_NAME_UPPERCASED_WITH_UNDERSCORES>
```

Examples:

```bash
export PORT=9090
export JWT_SECRET=my-secret
export DB_SYSTEM=sqlite
```

## Default user

The initial database migration seeds a default user: `admin` / `admin123`. On first login with the default password, the UI will redirect to the Profile page and require a password change before continuing. Use the `--users` flag to create users or override the default password at startup.

```bash
# Override the default admin password
./pikoci user-password -u admin -p new-secure-password
# Output: admin:$2a$10$...

./pikoci server --jwt-secret my-secret --users 'admin:$2a$10$...'

# Add a new user
./pikoci user-password -u deploy -p s3cret
# Output: deploy:$2a$10$...

./pikoci server --jwt-secret my-secret --users 'admin:$2a$10$...' --users 'deploy:$2a$10$...'
```

The `--users` flag is safe to pass on every restart. It will set the password for the `admin` user if it still has the default `admin` / `admin123` credentials, but will not overwrite passwords that have been changed via the UI or CLI.

## Examples

### In-memory (development)

```bash
pikoci server --jwt-secret dev-secret --db-system mem
```

### SQLite (single node)

```bash
pikoci server --jwt-secret prod-secret --db-system sqlite --db-name pikoci.db
```

### PostgreSQL (production)

```bash
pikoci server \
  --jwt-secret prod-secret \
  --db-system postgresql \
  --db-host db.example.com \
  --db-port 5432 \
  --db-user pikoci \
  --db-password secret \
  --db-name pikoci \
  --run-worker=false
```

When `--run-worker=false`, the server logs a pre-generated worker token on startup. Copy this token to configure standalone workers with `--worker-token`. See [Running Workers Separately](Workers.md).

### Load a pipeline at startup

```bash
pikoci server \
  --jwt-secret my-secret \
  --pipeline-name my-pipeline \
  --pipeline-config pipeline.hcl \
  --vars vars.json
```

## Horizontal scaling

PikoCI supports running multiple server instances concurrently when using PostgreSQL or MySQL as the database backend. The scheduler uses `SELECT ... FOR UPDATE SKIP LOCKED` to ensure each resource check is processed by only one instance.

SQLite and in-memory backends are single-instance only (no locking support).

## Metrics

PikoCI exposes a `/metrics` endpoint in Prometheus format with Go runtime metrics (goroutines, memory, GC), HTTP request counts by status code and method, and HTTP request duration histograms.

```bash
curl http://localhost:8080/metrics
```

See [Deployment: Monitoring](Deployment.md#monitoring) for setting up Prometheus and Grafana.

## Health check

PikoCI exposes a `GET /health` endpoint that checks database connectivity and returns the server version. It requires no authentication, making it suitable for load balancers, Kubernetes probes, and uptime monitors.

**Healthy response** (HTTP 200):

```json
{"status":"ok","db":"connected","version":"0.7.0"}
```

**Unhealthy response** (HTTP 503):

```json
{"status":"error","db":"disconnected","error":"...","version":"0.7.0"}
```

Usage examples:

```bash
curl http://localhost:8080/health
```

Kubernetes liveness/readiness probe:

```yaml
livenessProbe:
  httpGet:
    path: /health
    port: 8080
```

Docker healthcheck:

```dockerfile
HEALTHCHECK CMD curl -f http://localhost:8080/health || exit 1
```

## Signal handling

PikoCI supports two shutdown modes:

| Signal | Behavior |
|--------|----------|
| `SIGQUIT` | **Graceful shutdown.** Stops accepting new jobs, waits for in-flight jobs to finish (up to `--drain-timeout`, default 10m), then gracefully shuts down the HTTP server. |
| `SIGTERM` / `SIGINT` | **Immediate shutdown.** Cancels all running jobs and exits. |

Graceful shutdown (`SIGQUIT`) is designed for zero-downtime self-deploys: a pipeline job builds the new binary, copies it, and sends `SIGQUIT`. The running job finishes, PikoCI exits cleanly, and systemd restarts with the new binary.

When `--run-worker=false` (external workers), the server shuts down the HTTP server immediately on `SIGQUIT` since workers are separate processes.

```bash
# Graceful shutdown (finish running jobs first)
kill -QUIT $(pidof pikoci)

# Immediate shutdown
kill -TERM $(pidof pikoci)
```

See also: [Database Backends](Database.md) · [Running Workers Separately](Workers.md)
