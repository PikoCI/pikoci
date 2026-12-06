# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Breaking

- **`--db-name` now sets the SQLite database file path** instead of being ignored: before upgrading, check that `DB_NAME` does not name a different database, or leave it unset to keep the one in use. Existing databases are kept until you move them, with their `-wal` and `-shm` files, as described in [Upgrading](docs/Upgrading.md#sqlite-db_name-is-now-honoured). ([#688](https://github.com/PikoCI/pikoci/issues/688))

### Added

- **`--keep-versions` server flag**: keeps the newest N versions of each resource and deletes older ones when a new version is created, except versions a build, a build's get step, a job baseline or a pin still references. A `cron` resource on a one-minute schedule adds 1,440 versions a day; the version list of such a resource grew without bound and made the API response slow. `0` (default) keeps every version.
- **Default check interval**: `--default-check-interval` sets the check schedule for resources with no `check_interval`, so busy servers can poll less often. `cron` resources keep `@every 1m`, and the API returns the schedule in force as `effective_check_interval`. ([#719](https://github.com/PikoCI/pikoci/issues/719))
- **`squash_pending` on jobs**: when `true`, a new pending build cancels the job's older pending builds, so a job with a frequent trigger and a long run (e.g. `cron` every minute) does not pile up a queue; running, waiting-for-approval and retry builds are kept.

### Fixed

- **Updating a public pipeline made it private again**: a config update (`pipelines update` without `--public`, or the server's `--pipeline-config` reconcile at every start) now keeps the pipeline's visibility; only `--public` changes it. ([#729](https://github.com/PikoCI/pikoci/pull/729))
- **Server crash-looped when `DB_NAME` named a stray empty file**: an empty file is now ignored so the existing database is kept, and a file the server cannot write is reported by name instead of failing during migrations. ([#727](https://github.com/PikoCI/pikoci/issues/727))
- **`deploy/pikoci.env.example` named a path that held no database**: `DB_NAME` is now commented out, so servers created from it keep using the XDG default instead of failing to start once `--db-name` is honoured. ([#718](https://github.com/PikoCI/pikoci/pull/718))
- **Containers outliving a timed-out or cancelled step**: only the `docker run` client was killed, so the container kept running with its workdir deleted. The container is now force-removed before the step ends. ([#723](https://github.com/PikoCI/pikoci/issues/723))

## [0.8.0] - 2026-10-25

### Added

- **Pipelines list pagination**: the grid loads 24 at a time with search and sort via `limit`, `offset`, `q` and `sort`; status polling is limited to visible cards. ([#696](https://github.com/PikoCI/pikoci/issues/696))
- **Secret store**: store secrets and plain values in PikoCI, team- or pipeline-scoped, age-encrypted and masked in logs; use them with `secret "pikoci" { key = "..." }`. ([#667](https://github.com/PikoCI/pikoci/issues/667))
- **`on_trigger` hook on jobs**: notifies all reachable jobs before builds are created, so GitHub Checks show `queued` immediately. ([#528](https://github.com/PikoCI/pikoci/issues/528))
- **Conditional job execution (`if`/`else_if`/`else`)**: jobs can branch on runtime values (`$GET_*`, `$INPUT_*`, ...); skipped branches show a muted badge. ([#164](https://github.com/PikoCI/pikoci/issues/164))
- **Parameterized manual triggers**: jobs declare `input` blocks (typed, defaults, dropdowns) collected on manual trigger as `$INPUT_<name>`. ([#467](https://github.com/PikoCI/pikoci/issues/467))
- **`interruptible` on jobs**: when `true`, a new build cancels older running, pending and waiting builds of the job. ([#612](https://github.com/PikoCI/pikoci/issues/612))
- **`allow_failure` on jobs**: when `true`, a failed build becomes `warning` and no longer blocks downstream jobs; failed builds can also be marked as warning in the UI. ([#610](https://github.com/PikoCI/pikoci/issues/610))
- **`disable_retry` on jobs**: Prevents build retries via API and hides the retry button in the UI ([#617](https://github.com/PikoCI/pikoci/issues/617)).
- **Notification integration tests**: worker-level tests with a mock HTTP server cover notify steps, lifecycle filtering and message interpolation. ([#608](https://github.com/PikoCI/pikoci/issues/608))

### Changed

- **Graph zoom**: plain mouse wheel now scrolls the page over a pipeline graph; zoom with Ctrl/⌘+wheel, trackpad pinch, or the +/− buttons. Fullscreen still zooms on wheel.
- **Pipeline editor**: the Update/Create button now sits above the graph preview instead of below it.
- **Static asset caching**: assets serve from a per-build path with a one-year immutable cache, fixing Safari running stale JS after a deploy. ([#693](https://github.com/PikoCI/pikoci/pull/693))
- **Build list page load**: `GET /jobs/:name/builds` omits `steps` for list views (~16MB to ~50KB for 50 builds); steps load when a tab is opened. ([#652](https://github.com/PikoCI/pikoci/issues/652))
- **Pipeline image query**: `image.dot` uses a lightweight query, cutting response time from 6-8s to under 1s. ([#652](https://github.com/PikoCI/pikoci/issues/652))

### Security

- **Worker tokens could reach every route not explicitly denied**: worker access is now an allowlist and team-scoped tokens are refused outside their team. ([#704](https://github.com/PikoCI/pikoci/issues/704))

### Fixed

- **Images and `deploy.sh` builds reported `dev (unknown)`**: published Docker images and self-deploy binaries now get the version and commit, so assets key off the commit. ([#699](https://github.com/PikoCI/pikoci/issues/699))
- **OAuth login failed without `--external-url`**: the server now derives the redirect URL from the request when the flag is unset, and the admin page shows the callback URL it sends. ([#702](https://github.com/PikoCI/pikoci/issues/702))
- **Resource checks starved on busy servers**: due resources are now checked longest-waiting first, with webhook and manual triggers ahead. ([#708](https://github.com/PikoCI/pikoci/issues/708))
- **Server failed to restart with `--pipeline-*` flags**: startup seeding now updates an existing pipeline instead of failing on the unique index. ([#686](https://github.com/PikoCI/pikoci/issues/686))
- **Unpinned `get` pulled the oldest version**: `buildPullParams` reversed an already newest-first list; it now picks the newest version by id ([#694](https://github.com/PikoCI/pikoci/issues/694)).
- **Second `get` in a job never resolved**: the queued version id now applies only to the triggering resource. ([#680](https://github.com/PikoCI/pikoci/issues/680))
- **Zombie processes accumulate as PID 1**: `tini` is now the entrypoint init, reaping orphaned helper processes until the pids limit is hit ([#681](https://github.com/PikoCI/pikoci/issues/681)).
- **Windows startup panic loading embedded templates**: template lookups use `path.Join`, as `embed.FS` requires forward slashes. ([#641](https://github.com/PikoCI/pikoci/issues/641))
- **Running step elapsed time not shown**: steps in progress now display a live elapsed timer. ([#655](https://github.com/PikoCI/pikoci/issues/655))
- **Services inside `if` branches not stopped**: they are now returned to the plan runner and stopped, even when the branch fails. ([#664](https://github.com/PikoCI/pikoci/issues/664))
- **Consecutive `if` blocks merged into one chain**: a second `if` now starts its own chain, so `else`/`else_if` attach to the right `if`. ([#664](https://github.com/PikoCI/pikoci/issues/664))
- **`on_trigger` notify hooks always failing**: script args were pre-expanded, blanking shell variables like `$HEAD_SHA`; they are now passed as-is. ([#671](https://github.com/PikoCI/pikoci/issues/671))
- **Route vars clobbered by request body**: `createPipeline`, `createPipelineImage` and `createTrigger` now assign path variables after decoding the body. ([#639](https://github.com/PikoCI/pikoci/issues/639))
- **Condition variable injection**: `$VAR` values are substituted after parsing so they cannot alter the condition, and malformed conditions are rejected at save time ([#662](https://github.com/PikoCI/pikoci/issues/662)).
- **`passed` constraint infinite trigger loop**: `checkPassedConstraints` now requests only `succeeded`/`warning` builds, so builds are no longer deleted and re-triggered. ([#656](https://github.com/PikoCI/pikoci/issues/656))
- **Concurrency fixes**: `ready_check` respects build cancellation, API token last-used writes are bounded, and the gRPC server reacts to send errors. ([#658](https://github.com/PikoCI/pikoci/issues/658))
- **`for_each` name collision**: expanding a `for_each` job now errors at save time if a generated name collides with a declared job. ([#660](https://github.com/PikoCI/pikoci/issues/660))
- **Non-deterministic job ordering**: job queries and pipeline scans now use a stable tiebreaker when jobs share an order value. ([#660](https://github.com/PikoCI/pikoci/issues/660))
- **Input defaults missing on auto-triggered builds**: resource-check triggers now apply declared `input` defaults, so `INPUT_*` is always set. ([#650](https://github.com/PikoCI/pikoci/issues/650))
- **Build list tabs show stale status**: tabs now refresh when a build moves to a terminal state instead of staying on "running".
- **Trigger handler authorization bypass**: JSON body could override route vars to trigger jobs in unauthorized teams; body is now decoded before route vars are applied ([#644](https://github.com/PikoCI/pikoci/issues/644)).
- **Active build data overwritten by stale snapshot**: `onFullBuildFetched` now merges only enrichment fields into the polling state.
- **Git resource check on empty ref**: `git` checks now fail instead of recording an empty-ref version when `ls-remote` finds no ref. ([#676](https://github.com/PikoCI/pikoci/issues/676))

## [0.7.0] - 2026-07-08

### Added

- **JWT session expiration**: Configurable `--session-lifetime` flag (e.g. `24h`, `7d`, `30d`) adds `exp` claim to session tokens. Default `0` preserves current behavior (no expiry) ([#599](https://github.com/PikoCI/pikoci/issues/599)).
- **Password-change session invalidation**: Changing a password (self or admin reset) immediately invalidates all existing sessions for that user via a `token_gen` generation counter ([#599](https://github.com/PikoCI/pikoci/issues/599)).
- **Password strength validation**: Enforce minimum 8-character passwords with inline frontend hints ([#597](https://github.com/PikoCI/pikoci/issues/597)).

### Fixed

- **Build status not updating in UI**: Active build view now detects when a build transitions to a terminal state (succeeded/failed/cancelled) and re-fetches it, instead of requiring a manual page reload.
- **Build polling fan-out CPU spike**: Jobs view now fetches all non-terminal builds in a single `?status=` request instead of one HTTP call per build every 2s. Added in-flight guard and `setTimeout`-based scheduling to `usePolling` to prevent overlapping request storms.
- **N+1 query elimination**: Pipeline image, job list, and resource list endpoints now use batch queries (`FilterByPipeline`, `LatestVersionByResources`, batch serial-group loading) instead of per-item DB calls.

### Changed

- **Role rename**: Viewer→Read, Operator→Write, Maintainer→Maintain to match GitHub's model. DB migration auto-renames stored values. CLI, UI, and docs updated.
- **Modulepreload hints**: Add `<link rel="modulepreload">` for all 27 ES modules, collapsing 4 discovery rounds to 1 parallel fetch ([#575](https://github.com/PikoCI/pikoci/issues/575)).

### Added

- **OIDC/OAuth2 authentication**: Single sign-on with GitHub, Google, GitLab, Keycloak, Microsoft, or any OIDC/OAuth2 provider. Admin UI with provider templates, account linking, and local auth toggle ([#249](https://github.com/PikoCI/pikoci/issues/249)).
- **Secret chaining**: Secret `path`/`key` fields and `secret_type` config can now reference other variables, resolved in dependency order with cycle detection ([#248](https://github.com/PikoCI/pikoci/issues/248)).
- **Approval gates**: `approve` HCL block on jobs creates a human approval gate. Purple "Waiting for Approval" status, approve/reject UI+CLI+API (Maintain+), configurable count, notifications, version pinning, audit events ([#152](https://github.com/PikoCI/pikoci/issues/152)).
- **Version pinning at build creation**: Downstream builds snapshot triggered resource versions at creation time, matching Concourse CI behavior.
- **Audit log**: Append-only team audit trail with 16 event types, filterable UI/CLI/API, cursor-based pagination. Read+ access ([#532](https://github.com/PikoCI/pikoci/issues/532)).
- **Secrets masking in build logs**: Secret values replaced with `***` in stdout/stderr. Real-time and stored output. Skips values < 3 chars ([#147](https://github.com/PikoCI/pikoci/issues/147)).
- **Build report export**: JSON report for any build containing status, steps, logs, approvals, and version data. Available via API (`GET .../builds/{bn}/report`), CLI (`builds report`), and UI Export button. Read+ access ([#531](https://github.com/PikoCI/pikoci/issues/531)).
- **Worker team isolation**: Team-scoped worker tokens restrict workers to their team's builds with automatic global-worker deferral ([#12](https://github.com/PikoCI/pikoci/issues/12), [#98](https://github.com/PikoCI/pikoci/issues/98)).

### Fixed

- `GracefulStop()` hanging indefinitely after SIGQUIT when workers reconnect during drain, leaving the server alive but not accepting connections (502 from reverse proxy) (#572).

## [0.6.1] - 2026-06-23

### Fixed

- Builds stuck in "started" status after server restart (#569). Server now polls DB for running builds during SIGQUIT graceful shutdown (not just embedded workers), recovers orphaned builds on startup, and workers retry build updates with backoff.

## [0.6.0] - 2026-06-22

### Changed

- **Frontend migrated from BackboneJS to Preact + HTM**. Replaces Backbone, jQuery, and Underscore (~100KB) with Preact, HTM, preact-router, and @preact/signals (~24KB). No build step, no bundler, same no-npm philosophy. Virtual DOM eliminates flickering from full re-renders. All existing features preserved with 70+ Selenium tests passing.
- CI pipeline restructured: consolidated Go lint/test-mock/test-http into single `go` job, added new `js` job (node:20-slim) for JS linting and unit tests
- Polling now pauses when the browser tab is hidden (Visibility API via `usePolling` hook), reducing wasted network requests by ~50%

### Added

- JavaScript unit tests: 102 tests covering utilities, state management, API layer, hooks, toast system, and component snapshots using Node.js built-in test runner (`node --test`)
- JavaScript linting with oxlint (833 rules, single binary, no npm required)
- `make test-js` and `make lint-js` Makefile targets
- New Selenium tests for build log steps, resource pin/unpin, webhook panel, editor features (vars tab, blocks panel, fullscreen, error diagnostics, graph-node-to-block jump), users CRUD, workers page, pipeline pause/unpause, dark mode persistence, navigation edge cases, and public resource versions access control
- HTTP API integration tests covering all endpoints with real in-memory DB, reorganized `integration/` directory (`integration/selenium/`, `integration/http/`), and new Selenium tests for view switcher, gear/share/resources panels, and version scope banner ([#545](https://github.com/PikoCI/pikoci/issues/545))
- **Version tracking**: Track a specific resource version through the pipeline to see which jobs it passed through and their build status. Available from the resource versions page (Track button), the Resources panel (expandable version list with Track/Trigger/Pin), and a new version dropdown in the list view. When tracking, both graph and list views scope to only the version's path, a banner shows progress, and the URL is shareable via `?version=ID` ([#432](https://github.com/PikoCI/pikoci/issues/432))
- New `GetResourceVersionPath` API endpoint (`GET /teams/{tc}/pipelines/{pc}/resources/{rCan}/versions/{vID}/path`) returns the ordered chain of jobs a version passes through, with build status for each job including retries. Follows version propagation through intermediate put/get resources ([#432](https://github.com/PikoCI/pikoci/issues/432))
- Pipeline graph image endpoint now accepts a `version_id` query parameter to filter the graph to only the tracked version's path with version-specific build colors ([#432](https://github.com/PikoCI/pikoci/issues/432))
- Resource version rows now show a colored status dot indicating the aggregate build status of all jobs that consumed that version ([#534](https://github.com/PikoCI/pikoci/issues/534))
- Pipeline show page now has a "Resources" button that opens a slide-out panel listing all pipeline resources with name, type, latest version, build status, last check time, and a "Check Now" button ([#536](https://github.com/PikoCI/pikoci/issues/536))
- Resource nodes in the pipeline graph view now show a native browser tooltip on hover with the latest version's key-value pairs and aggregate build status ([#537](https://github.com/PikoCI/pikoci/issues/537))
- Pipeline show page now has a **List view** with a [Graph] [Pipeline] [List] view switcher toolbar. The list view shows an execution chain scoped to a selected trigger resource, with jobs displayed in a tree layout reflecting the pipeline DAG. Parallel siblings are grouped under collapsible headers. Clicking a job shows its builds in the right panel (reusing the existing job builds view). A resource selector bar at the top lets you switch between trigger resources and trigger resource checks. View preference, selected resource/job, and collapsed groups persist across reloads ([#538](https://github.com/PikoCI/pikoci/issues/538))
- New `ListPipelineJobs` API endpoint (`GET /teams/{tc}/pipelines/{pc}/jobs`) returns all pipeline jobs enriched with latest build status, running state, build number, duration, and start time. Supports public pipeline fallback ([#538](https://github.com/PikoCI/pikoci/issues/538))
- Pipeline graph view now has a gear icon (⚙) with a "Hide intermediate resources" toggle that removes resource nodes between jobs and draws direct job-to-job edges, keeping only entry-point trigger resources ([#548](https://github.com/PikoCI/pikoci/issues/548), [#539](https://github.com/PikoCI/pikoci/issues/539), [#431](https://github.com/PikoCI/pikoci/issues/431))
- Gear panel now has a "Group parallel jobs" toggle that collapses jobs sharing identical upstream parents into a single compact node with a colored status dot per job and individually clickable rows ([#540](https://github.com/PikoCI/pikoci/issues/540))
- Pipeline graph view now has a share button that opens a panel with copyable SVG, PNG, and Markdown image URLs reflecting the current gear options. List view linear job chains no longer render nested — only parallel groups and fan-in structures create visual nesting ([#517](https://github.com/PikoCI/pikoci/issues/517))

### Fixed

- "Group parallel jobs" now correctly groups root jobs (jobs with no `passed` constraints) that share the same trigger resource, such as parallel CI jobs triggered by the same git resource ([#432](https://github.com/PikoCI/pikoci/issues/432))
- List view: resource selector bar now polls for updates on the same interval as job data, keeping the status dot, latest version, and "checked X ago" timestamp fresh without manual refresh. Updates are applied in-place when the dropdown is open so it stays open ([#558](https://github.com/PikoCI/pikoci/issues/558))
- List view: fan-in jobs (jobs with multiple upstream parents in a parallel group) now render with a left-side bar grouping their parents and the fan-in job indented after the bar, clearly showing the dependency relationship ([#551](https://github.com/PikoCI/pikoci/issues/551))
- Resource versions page: status dots now update in real-time as builds progress, and new versions from "Trigger Resource" appear at the top in correct order with the "latest" badge ([#560](https://github.com/PikoCI/pikoci/issues/560))
- Pipeline toolbar: Resources button and gear icon are now right-aligned, and icon-to-text spacing in toolbar buttons is consistent ([#563](https://github.com/PikoCI/pikoci/issues/563))
- Retrying a build now reuses the resource versions from the original build instead of fetching the latest version ([#552](https://github.com/PikoCI/pikoci/issues/552))
- `in_parallel` sub-step durations now display as formatted time (`HH:MM:SS`) instead of raw nanoseconds ([#526](https://github.com/PikoCI/pikoci/issues/526))
- Webhook triggers now work correctly after the `tags` column was added to resources. `FindByWebhookToken` was missing the `tags` Scan destination, causing all webhook calls to return 400 ([#544](https://github.com/PikoCI/pikoci/issues/544))
- Version tracking banner now adapts to light/dark mode using CSS variables instead of hardcoded dark blue background
- Resources panel close button now renders correctly (Bootstrap Icon instead of raw HTML entity)
- Resources panel version list is now visible to public pipeline viewers (read-only, no trigger/pin buttons)
- Resource panel version text is no longer invisible in light mode (white-on-white)

## [0.5.1] - 2026-06-16

### Added

- Worker list now shows full version with commit hash (e.g., `v0.5.0 (abc1234)`) and flags outdated workers with a warning icon and banner when their version+commit doesn't match the server ([#522](https://github.com/PikoCI/pikoci/issues/522))

### Fixed

- Hook steps (`on_success`, `on_failure`, `ensure`) now correctly report their exit code. A failing hook command marks the step as `Failed` in the UI while leaving the overall build status unchanged ([#518](https://github.com/PikoCI/pikoci/issues/518))
- `$PIKOCI_OUTPUT` now works in Docker runner tasks. The host path is remapped to the container workdir (detected via `-w`/`--workdir`) and injected as an `-e` flag during `$env` expansion ([#519](https://github.com/PikoCI/pikoci/issues/519))

## [0.5.0] - 2026-06-15

### Refactored

- Consolidate duplicated `clickLink` method from seven Backbone views into a single shared helper in `namespace.js`. Uses `event.target.closest('a')` for safe anchor resolution and adds a null guard for clicks on non-anchor areas ([#447](https://github.com/PikoCI/pikoci/issues/447))

### Fixed

- Persist `runner` override for `notification_type`, `resource_type`, and `secret_type`. The field was parsed from HCL but never saved to the database, silently dropping runner override configuration on reload ([#506](https://github.com/PikoCI/pikoci/issues/506))
- Add missing `hcl:"runner,block"` tag to `Runner` field on `ResourceType`, `SecretType`, `NotificationType`, and `Service` domain types. Built-in HCL definitions decoded directly into these types would silently ignore `runner {}` blocks ([#507](https://github.com/PikoCI/pikoci/issues/507))
- Pipeline updates no longer unpause paused jobs. The `paused` state is now exclusively managed by the dedicated pause/unpause actions, preventing HCL-parsed zero values from overwriting runtime state ([#495](https://github.com/PikoCI/pikoci/issues/495))
- New jobs with `trigger = true` no longer replay the entire version backlog. Jobs now record a `baseline_version_id` at creation time, and the scheduler only considers versions newer than that baseline ([#492](https://github.com/PikoCI/pikoci/issues/492))

### Changed

- Downstream jobs with `passed` constraints are now triggered immediately when upstream builds succeed, instead of waiting for the 10-second scheduler tick. The scheduler remains as a fallback ([#496](https://github.com/PikoCI/pikoci/issues/496))

### Added

- Support referencing specific `for_each` job instances in `passed`, notification `jobs`, and notification `exclude` (e.g., `passed = ["test--a"]`). Also fixes a bug where notification `jobs`/`exclude` with group names never matched `for_each` instance builds at runtime ([#512](https://github.com/PikoCI/pikoci/issues/512))
- Cross-reference validation in `ReadPipeline()`: pipeline saves now catch invalid references to non-existent jobs, resources, runners, notifications, resource types, notification types, and secret types. All errors are reported at once. Also surfaces graph rendering errors in the pipeline editor and show views ([#497](https://github.com/PikoCI/pikoci/issues/497))
- `pipeline validate` CLI command: validate pipeline HCL files for syntax and structural errors without a running server. Supports `--var key=value` and `--vars vars.json` flags. Useful for CI/CD checks, pre-commit hooks, and headless environments ([#155](https://github.com/PikoCI/pikoci/issues/155))
- Release pipeline with .deb/.rpm packages: binaries are now named `pikoci-<os>-<arch>` (with `.exe` for Windows), Linux packages (.deb and .rpm) are generated via nfpm for amd64/arm64, and a SHA256SUMS file is included in GitHub Releases. The release job is split into discrete tasks (install-tools, build-binaries, package-deb-rpm, create-release) with tool caching ([#346](https://github.com/PikoCI/pikoci/issues/346))
- `in_parallel` plan step: run multiple steps concurrently within a job. Supports `limit` (max concurrency) and `fail_fast` (cancel remaining on first failure). Allowed inner step types: `get`, `task`, `put`, `notify`. Nested `in_parallel` and `service` steps are rejected at parse time. Sub-steps stream progress in real-time (CLI and UI), and queued steps show as pending. The UI displays step count on the collapsed header ([#170](https://github.com/PikoCI/pikoci/issues/170))
- Worker tagging: route jobs and resource checks to specific workers using `tags = ["gpu"]` on jobs/resources in the pipeline HCL and `--tags gpu` on workers. Matching uses AND logic (all job tags must be present on the worker). Untagged work runs on any non-exclusive worker. Add `--exclusive-tags` to restrict a worker to only handle matching tagged work. Tags and exclusive status are visible in the workers dashboard. Also fixes resource checks being dispatched to multiple workers simultaneously by adding optimistic locking ([#98](https://github.com/PikoCI/pikoci/issues/98))
- Worker health monitoring: workers send periodic heartbeats to the server, which tracks their status as healthy or stale (no heartbeat for over 90 seconds). Admin users see all workers in a new dashboard with status, queues, platform, version, and uptime. A warning banner appears when no healthy workers are detected. Admins can delete stale workers from the UI or via `DELETE /workers/{name}`. Includes a `pikoci_workers` Prometheus gauge with `status` label for alerting ([#482](https://github.com/PikoCI/pikoci/issues/482))
- Built-in `fs` resource type for watching local files and directories. Triggers jobs when file contents change (SHA256 hash comparison). Supports both single files (with path, hash, modified, size metadata) and directories (tree hash). Use `source = "pikoci://fs"` ([#493](https://github.com/PikoCI/pikoci/issues/493))
- Better error reporting for param typos: pipeline schema validation now catches typos in block names (e.g. `tsk` → `task`) and attributes (e.g. `triggr` → `trigger`, `arg` → `args`) at save time with line-accurate errors and Levenshtein-based suggestions. At runtime, unrecognized resource/notification/service params show warnings in step logs with "did you mean?" hints, and failed commands list available environment variable names to help diagnose missing params ([#116](https://github.com/PikoCI/pikoci/issues/116))
- Documentation: added "Build Logs & Security" section to Pipeline Reference, added job block summary table, added missing sub-block fields to all config tables, fixed mkdocs nav (removed phantom Queue.md, added Pause and Resource Pinning pages). Full docs audit: removed non-existent `secrets` field from step tables, fixed variable types to include `number`/`bool`, fixed secret `path` as optional, added `--var` flag to Variables docs, corrected `$CACHE_DIR` scope to include push, added resource `tags` field, added `setsymmetricdifference` function, updated docker runner example to match actual built-in, fixed Pause.md CLI section ([#502](https://github.com/PikoCI/pikoci/issues/502))

## [0.4.0] - 2026-06-08

### Added

- Runtime variable interpolation in notification messages: `message` fields on `notify` steps and `notification` blocks now expand `$VAR` references at build time (`$BUILD_*`, `$GET_*`, `$TASK_*`). Literal `\n` sequences are converted to real newlines, enabling multiline content like changelogs from `$PIKOCI_OUTPUT` ([#477](https://github.com/PikoCI/pikoci/issues/477))
- `for_each` and `matrix` on jobs: generate multiple job instances from a single definition using `for_each = toset(...)`, `for_each = { key = "value" }`, or `matrix { axis = [...] }`. Each instance gets independent builds, status, and logs. Downstream `passed` constraints automatically fan-in across all instances. Also expands HCL functions to match Terraform (`startswith`, `endswith`, `base64encode`/`decode`, `urlencode`, `timestamp`, `formatdate`, `alltrue`, `anytrue`, `one`, `sum`, `transpose`, `toset`, `setproduct`, `setintersection`, `setunion`, type conversions, and more) ([#193](https://github.com/PikoCI/pikoci/issues/193), [#472](https://github.com/PikoCI/pikoci/issues/472))
- Include resource name in webhook URLs for readability: tokens now use `{canonical}_{uuid}` format instead of bare UUIDs. Old tokens continue to work unchanged ([#470](https://github.com/PikoCI/pikoci/issues/470))
- Add `serial_groups` on jobs for cross-job mutual exclusion ([#186](https://github.com/PikoCI/pikoci/issues/186))
- Step metadata export: get steps auto-forward version metadata to subsequent steps as `GET_<STEPNAME>_<KEY>` env vars, and task steps can write `KEY=VALUE` lines to `$PIKOCI_OUTPUT` to export custom values as `TASK_<STEPNAME>_<KEY>` env vars ([#459](https://github.com/PikoCI/pikoci/issues/459))
- Loading indicators on action buttons: all mutating buttons (trigger, cancel, retry, delete, pause, unpause, pin, etc.) now show a spinner and loading text while the request is in flight, preventing double-clicks and providing visual feedback ([#453](https://github.com/PikoCI/pikoci/issues/453))
- Built-in `shell` runner for simplified shell command execution. Supports inline `cmd` mode (`run "shell" { cmd = "..." }`) and script `file` mode (`run "shell" { file = "script.sh" }`), with optional `shell` param to override the default `/bin/sh` ([#458](https://github.com/PikoCI/pikoci/issues/458))

## [0.3.0] - 2026-06-03

### Added

- Job-level timeout: set `timeout` on a job (e.g. `timeout = "30m"`) to limit total wall-clock time for plan steps. When exceeded the build fails with a "job timed out" error and `on_cancel`/`ensure` hooks still run ([#60](https://github.com/PikoCI/pikoci/issues/60))
- Resource pinning and trigger with specific version: pin a resource to lock the pipeline to a known-good version — the scheduler, worker, and manual job triggers all respect the pin. Trigger downstream jobs with any specific version via the play button. Pinned resources show an amber border in the pipeline graph and a sticky banner on the versions page. Pinning cancels mismatched pending builds. Cron resource GET steps now print the trigger date ([#151](https://github.com/PikoCI/pikoci/issues/151))
- Pause/unpause pipelines and jobs: temporarily stop build triggering without deleting configuration or history. Pausing a pipeline pauses all its jobs; unpausing individual jobs is supported. Resource checks continue running while paused. Paused jobs appear blue in the pipeline graph ([#148](https://github.com/PikoCI/pikoci/issues/148))
- Persistent resource caching: `cache = true` on `resource_type` enables a persistent `$CACHE_DIR` for check and pull scripts, with per-resource override support. The built-in `git` resource type uses caching by default — maintaining a bare clone for faster `git fetch` checks and `--reference-if-able` pulls ([#216](https://github.com/PikoCI/pikoci/issues/216))
- Type-level runner overrides: `resource_type`, `notification_type`, `secret_type`, and `service_type` definitions can specify a `runner` block to override where their exec commands execute, e.g. run inside Docker without modifying the type's command definitions ([#221](https://github.com/PikoCI/pikoci/issues/221))
- Floating toast notifications for success and error feedback on all mutating actions (trigger, delete, retry, cancel, etc.) with auto-dismiss and dark mode support ([#351](https://github.com/PikoCI/pikoci/issues/351))
- File secret type: auto-detect format from file extension (`json`, `yaml`, `env`, `raw`), add `json` and `yaml` as explicit format options, and fix multi-line JSON parsing ([#435](https://github.com/PikoCI/pikoci/issues/435))
- Built-in `artifact` resource type for passing build outputs between jobs using local filesystem storage with content-addressable deduplication, implicit get-after-put for `passed` constraint support, and `$CACHE_DIR` for push steps ([#150](https://github.com/PikoCI/pikoci/issues/150))
- First-class notification entities: `notification_type`, `notification`, and `notify` steps for fire-and-forget notifications with automatic dispatch, job scoping, and `github-check`/`slack`/`discord` notification types ([#154](https://github.com/PikoCI/pikoci/issues/154))
- SVG and PNG pipeline graph formats for embedding in READMEs and dashboards ([#332](https://github.com/PikoCI/pikoci/issues/332))

### Changed

- Removed `.json` URL suffix trick from API endpoints ([#427](https://github.com/PikoCI/pikoci/issues/427))

### Fixed

- After first-login forced password change, user stays on profile page instead of being redirected to the teams page ([#442](https://github.com/PikoCI/pikoci/issues/442))
- Build status transitions not visible in real-time on non-active build tabs in the job builds page ([#444](https://github.com/PikoCI/pikoci/issues/444))
- Toast notifications overlap action buttons on wide screens and cannot be dismissed by clicking ([#443](https://github.com/PikoCI/pikoci/issues/443))
- Job builds view defaults to newest build instead of navigating to the running/pending build ([#441](https://github.com/PikoCI/pikoci/issues/441))
- Pipelines link on team edit page causes full page reload instead of client-side navigation ([#445](https://github.com/PikoCI/pikoci/issues/445))
- Git resource tag mode returns all tags on every check, triggering builds for every historical tag after pipeline recreation ([#419](https://github.com/PikoCI/pikoci/issues/419))
- Pipeline graph shows original build color instead of successful retry when a new build is running ([#421](https://github.com/PikoCI/pikoci/issues/421))
- Pipeline graph shows gray (pending) for jobs with pending + running + succeeded builds instead of the succeeded color ([#429](https://github.com/PikoCI/pikoci/issues/429))

## [0.2.2] - 2026-05-29

### Added

- Local pipeline editor: `pikoci pipeline edit ./file.hcl` opens the browser-based editor for local HCL files with live graph preview and save-to-disk ([#353](https://github.com/PikoCI/pikoci/issues/353))
- `base_url` param for `github-check` resource type to auto-construct a Details link on GitHub check runs from build metadata ([#257](https://github.com/PikoCI/pikoci/issues/257))
- Display current deployed version and commit hash in the web UI header dropdown and via `/version.json` API endpoint ([#392](https://github.com/PikoCI/pikoci/issues/392))
- `--version` CLI flag to print the application version and commit hash ([#392](https://github.com/PikoCI/pikoci/issues/392))
- Docker pull and run instructions in README Quick Start ([#387](https://github.com/PikoCI/pikoci/issues/387))

### Changed

- Refactored frontend JavaScript from a single inline `<script>` block into ES modules under `js/app/` ([#317](https://github.com/PikoCI/pikoci/issues/317))

### Fixed

- Webhook tokens lost on every pipeline update, causing GitHub webhooks to return 400 ([#408](https://github.com/PikoCI/pikoci/issues/408))
- Active build view not refreshing steps and logs during execution ([#411](https://github.com/PikoCI/pikoci/issues/411))
- Scheduler keeps creating pending builds while a build is already running ([#413](https://github.com/PikoCI/pikoci/issues/413))
- Re-enqueue pending builds on server startup so they are not stranded forever ([#399](https://github.com/PikoCI/pikoci/issues/399))
- Error banner persists after backend reconnects: polling successes now clear errors, connection failures show "Connection lost. Retrying...", and polling errors are debounced ([#400](https://github.com/PikoCI/pikoci/issues/400))

## [0.2.1] - 2026-05-27

### Added

- Comprehensive godoc documentation across all packages: package-level comments, exported types, interfaces, functions, methods, and constants ([#395](https://github.com/PikoCI/pikoci/issues/395))
- Go Reference badge on README

### Changed

- Renamed Go module path from `github.com/xescugc/pikoci` to `github.com/pikoci/pikoci` ([#397](https://github.com/PikoCI/pikoci/issues/397))

### Added

- Lazy loading (infinite scroll) for job builds and resource versions: only the newest 50 items load initially, with older items fetched on scroll and new items appearing via polling. CLI backward compatibility preserved with `limit=0`. Cursor-based pagination uses `before`/`after`/`limit` query params with `has_more` metadata ([#345](https://github.com/PikoCI/pikoci/issues/345))

## [0.2.0] - 2026-05-27

### Added

- Documentation site at docs.pikoci.com using MkDocs Material with search, PICO-8 themed light/dark mode, and auto-deploy on master push ([#377](https://github.com/PikoCI/pikoci/issues/377))
- Separate queues for jobs and resource checks: long-running jobs no longer block resource version detection. New `--queues` flag lets operators run dedicated check-only or job-only workers ([#368](https://github.com/PikoCI/pikoci/issues/368))
- User management: Profile page, admin Users page, CLI commands, force password change on default `admin/admin123`, and `--users` flag preserves UI/CLI password changes ([#237](https://github.com/PikoCI/pikoci/issues/237))
- Pipeline graph zoom, pan, and fullscreen controls: scroll-wheel zoom toward cursor, click-drag pan (including on nodes), zoom buttons, reset, fullscreen overlay with navbar visible, pinch-zoom on mobile, and auto-sizing that prevents small pipelines from appearing oversized ([#338](https://github.com/PikoCI/pikoci/issues/338))
- Database export: admin-only `GET /admin/export` endpoint, CLI `pikoci client export -o file.db`, and web UI dropdown button to download the full database as a portable SQLite file ([#275](https://github.com/PikoCI/pikoci/issues/275))

### Fixed

- Drain hanging on SIGQUIT: `Drain()` now cancels the receive context immediately so blocked `Receive()` calls unblock without waiting for the drain timeout ([#390](https://github.com/PikoCI/pikoci/issues/390))
- Documentation: update stale GitHub/Docker URLs to PikoCI org and GHCR, fix outdated claims, add missing docs for `run`, `export`, `pipelines rename`, `on_cancel` hook, and `/metrics` endpoint ([#388](https://github.com/PikoCI/pikoci/issues/388))
- Trigger Resource new version appears at bottom of versions list instead of at top ([#380](https://github.com/PikoCI/pikoci/issues/380))
- SIGQUIT graceful shutdown hanging forever: cancel the main context after workers drain so blocked Receive() calls unblock and the process exits cleanly ([#384](https://github.com/PikoCI/pikoci/issues/384))
- Worker stuck in loop after build cancellation: use parent server context for DB operations so writes survive job cancellation but respect server shutdown ([#382](https://github.com/PikoCI/pikoci/issues/382))
- Follow button: fix race conditions between auto-scroll and scroll listeners, target running step in multi-step builds, and improve visual feedback with "Following"/"Follow" text and solid/outline styles ([#343](https://github.com/PikoCI/pikoci/issues/343))
- Pending builds showing gray on pipeline graph instead of previous build's color with dashed border
- Concurrency re-queuing infinite loop: builds are now created as Pending at trigger time and transitioned to Started atomically by workers, eliminating duplicate build creation from re-queued messages ([#358](https://github.com/PikoCI/pikoci/issues/358), [#246](https://github.com/PikoCI/pikoci/issues/246))
- Resource "Last checked" showing raw duration (e.g., "739760d ago") instead of "never" for resources that have never been checked ([#367](https://github.com/PikoCI/pikoci/issues/367))

### Changed

- CLI outputs JSON instead of Go struct dumps for all commands, making output parseable and pipeable to tools like `jq` ([#360](https://github.com/PikoCI/pikoci/issues/360))
- Make web UI mobile-friendly: viewport meta tag, hamburger menu, responsive CSS for graphs, logs, tables, and touch targets; login page centered without scroll ([#350](https://github.com/PikoCI/pikoci/issues/350))
- Build detail and resource views now show relative timestamps ("5m ago") with absolute time on hover ([#344](https://github.com/PikoCI/pikoci/issues/344))
- Pipeline editor: clicking a block or graph node now scrolls it to the top of the viewport, and resource blocks in the sidebar show `type.label` (e.g., `git.pikoci_pr`) instead of just the type ([#336](https://github.com/PikoCI/pikoci/issues/336))

## [0.1.0] - 2026-05-23

### Added

- Local pipeline execution: `pikoci run -p pipeline.hcl -j test` runs any job locally without a server. Supports `--resource type.name=path` overrides and `--var key=value` ([#161](https://github.com/PikoCI/pikoci/issues/161))
- Pipeline rename via UI and CLI through the existing `UpdatePipeline` flow ([#337](https://github.com/PikoCI/pikoci/issues/337))
- Pipeline names with spaces and special characters, auto-slugified for URLs ([#333](https://github.com/PikoCI/pikoci/issues/333))
- Full CLI for all API operations: pipelines, jobs, builds, resources, teams, users, triggers ([#327](https://github.com/PikoCI/pikoci/issues/327))
- CodeMirror HCL editor for pipeline create/edit with syntax highlighting, block panel, and graph preview ([#320](https://github.com/PikoCI/pikoci/issues/320))
- Job concurrency limits ([#319](https://github.com/PikoCI/pikoci/issues/319))
- Job build retry: re-run builds with `PARENT.N` numbering (e.g. "3.1", "3.2") via UI or API ([#312](https://github.com/PikoCI/pikoci/issues/312))
- Job cancellation with `on_cancel` hook via DB polling ([#321](https://github.com/PikoCI/pikoci/issues/321))
- Built-in trigger resource type for manual triggers ([#326](https://github.com/PikoCI/pikoci/issues/326))
- Worker authentication via `--worker-token` for distributed deployments ([#309](https://github.com/PikoCI/pikoci/issues/309))
- Sequential build numbers per job instead of global DB IDs ([#310](https://github.com/PikoCI/pikoci/issues/310))
- `inputs` and `outputs` on task steps for declarative filesystem checks ([#177](https://github.com/PikoCI/pikoci/issues/177))
- Live status toggle on pipelines list for auto-refreshing graph images ([#282](https://github.com/PikoCI/pikoci/issues/282))
- Graceful shutdown with `SIGQUIT`: drains in-flight jobs before exiting ([#281](https://github.com/PikoCI/pikoci/issues/281))
- Live build log streaming with 2s DB flushes and auto-scroll ([#13](https://github.com/PikoCI/pikoci/issues/13))
- Sticky step header and auto-scroll for long build logs ([#318](https://github.com/PikoCI/pikoci/issues/318))
- Secret-backed variables: `secret` block on variables for lazy runtime resolution from secret types
- GitHub Checks support via `github-check` resource type and build metadata env vars ([#179](https://github.com/PikoCI/pikoci/issues/179))
- `service_type` blocks for ephemeral per-job processes (databases, caches) with ready_check polling ([#227](https://github.com/PikoCI/pikoci/issues/227))
- `secret_type` and `secret` blocks with built-in `pikoci://vault` and `pikoci://file` types ([#12](https://github.com/PikoCI/pikoci/issues/12))
- `raw` and `env` format support for the built-in `file` secret type
- `attempts` field on steps for automatic retry on failure ([#174](https://github.com/PikoCI/pikoci/issues/174))
- `timeout` field on steps for execution time limits ([#173](https://github.com/PikoCI/pikoci/issues/173))
- `source` field on `resource_type`, `runner_type`, and `service_type` for URL-based definitions ([#11](https://github.com/PikoCI/pikoci/issues/11))
- Built-in `git` resource type with API-aware check for GitHub/GitLab
- Built-in `docker` runner ([#206](https://github.com/PikoCI/pikoci/issues/206))
- HCL standard functions (string, collection, numeric, encoding, regex) ([#104](https://github.com/PikoCI/pikoci/issues/104))
- Public pipelines: read-only views of graph, jobs, builds, and resources without authentication ([#100](https://github.com/PikoCI/pikoci/issues/100))
- Webhook triggers for resources with token regeneration ([#144](https://github.com/PikoCI/pikoci/issues/144))
- Ordered plan execution and `put` step support for CD workflows ([#169](https://github.com/PikoCI/pikoci/issues/169))
- Users and teams with role-based access control ([#124](https://github.com/PikoCI/pikoci/pull/124))
- PostgreSQL, RabbitMQ, and Kafka backend support ([#128](https://github.com/PikoCI/pikoci/pull/128))
- `/metrics` endpoint for Prometheus scraping ([#234](https://github.com/PikoCI/pikoci/issues/234))
- Database-polling scheduler for horizontal scaling with PostgreSQL/MySQL ([#213](https://github.com/PikoCI/pikoci/issues/213))
- Documentation wiki with GitHub Actions sync ([#211](https://github.com/PikoCI/pikoci/issues/211))
- Deployment infrastructure: systemd unit, Docker Compose, Caddy reverse proxy, deploy script
- Bootstrap Icons across the UI with copy-to-clipboard on build logs ([#254](https://github.com/PikoCI/pikoci/issues/254))
- pikoci.com landing page with automated deploys

### Changed

- Unified `--pipeline-vars` to `--vars`/`-v` across server, client, and run commands
- Replaced `urfave/cli` + `koanf` with `cobra` + `viper` for CLI and config ([#238](https://github.com/PikoCI/pikoci/issues/238))
- Replaced `mattn/go-sqlite3` (CGO) with `modernc.org/sqlite` (pure Go) for cross-compilation
- Replaced shellquote splitting with native HCL list args for runner commands ([#201](https://github.com/PikoCI/pikoci/issues/201))
- Passed constraints now require a common resource version across all upstream jobs ([#253](https://github.com/PikoCI/pikoci/issues/253))
- `--users` flag is idempotent: existing users get password updated ([#232](https://github.com/PikoCI/pikoci/issues/232))
- Redesigned UI with PICO-8 color palette, dark mode, and modernized layout ([#133](https://github.com/PikoCI/pikoci/issues/133))
- Replaced pixel-art logo with hexagonal SVG logo ([#202](https://github.com/PikoCI/pikoci/issues/202))
- Migrated Docker images from Docker Hub to GHCR (`ghcr.io/pikoci/pikoci`)
- Renamed QID to PikoCI ([#136](https://github.com/PikoCI/pikoci/issues/136))

### Fixed

- Pipeline graph shows retry status instead of original build status ([#334](https://github.com/PikoCI/pikoci/issues/334))
- Job status display on pipeline view ([#325](https://github.com/PikoCI/pikoci/issues/325))
- Duplicate resource version rows on poll refresh ([#315](https://github.com/PikoCI/pikoci/issues/315))
- Hide retry and cancel buttons on public pipeline views ([#331](https://github.com/PikoCI/pikoci/issues/331))
- Hide unlinked resources from pipeline graph ([#256](https://github.com/PikoCI/pikoci/issues/256))
- Browser back navigation from build page ([#263](https://github.com/PikoCI/pikoci/issues/263))
- Accordion closing on live updates ([#289](https://github.com/PikoCI/pikoci/issues/289))
- Secret fetch commands running from wrong directory
- SPA catch-all intercepting API requests ([#140](https://github.com/PikoCI/pikoci/issues/140))
- Entity still shown in collection when backend creation fails ([#123](https://github.com/PikoCI/pikoci/issues/123))
- User permission changes not reflected until re-login ([#126](https://github.com/PikoCI/pikoci/pull/126))
- CLI `pipelines update` using POST instead of PUT ([#339](https://github.com/PikoCI/pikoci/issues/339))
- Update handler preserving `team_canonical` from URL after JSON decode

[unreleased]: https://github.com/PikoCI/pikoci/compare/v0.5.1...HEAD
[0.5.1]: https://github.com/PikoCI/pikoci/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/PikoCI/pikoci/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/PikoCI/pikoci/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/PikoCI/pikoci/compare/v0.2.2...v0.3.0
[0.2.2]: https://github.com/PikoCI/pikoci/compare/v0.2.1...v0.2.2
[0.2.1]: https://github.com/PikoCI/pikoci/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/PikoCI/pikoci/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/PikoCI/pikoci/releases/tag/v0.1.0
