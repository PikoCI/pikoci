// Package pikoci implements the core orchestration layer for the PikoCI continuous
// integration system. It provides the Service interface that defines all operations
// for managing users, teams, pipelines, jobs, builds, resources, and triggers. The
// PikoCI struct is the primary implementation of this interface, coordinating between
// repository backends, message queues, and the background scheduler.
package pikoci

import (
	"context"
	"time"

	"github.com/pikoci/pikoci/pikoci/apitoken"
	"github.com/pikoci/pikoci/pikoci/auditlog"
	"github.com/pikoci/pikoci/pikoci/build"
	"github.com/pikoci/pikoci/pikoci/job"
	"github.com/pikoci/pikoci/pikoci/notifier"
	"github.com/pikoci/pikoci/pikoci/oauthprovider"
	"github.com/pikoci/pikoci/pikoci/pipeline"
	"github.com/pikoci/pikoci/pikoci/resource"
	"github.com/pikoci/pikoci/pikoci/restype"
	"github.com/pikoci/pikoci/pikoci/role"
	"github.com/pikoci/pikoci/pikoci/runner"
	"github.com/pikoci/pikoci/pikoci/scheduler"
	"github.com/pikoci/pikoci/pikoci/secret"
	"github.com/pikoci/pikoci/pikoci/sectype"
	"github.com/pikoci/pikoci/pikoci/team"
	"github.com/pikoci/pikoci/pikoci/trigger"
	"github.com/pikoci/pikoci/pikoci/unitwork"
	"github.com/pikoci/pikoci/pikoci/user"
	"github.com/pikoci/pikoci/pikoci/wkr"

	"log/slog"
)

//go:generate go tool mockgen -destination=mock/service.go -mock_names=Service=Service -package mock github.com/pikoci/pikoci/pikoci Service

// Service defines the complete set of operations exposed by the PikoCI orchestration
// layer. It covers user authentication, team management, pipeline CRUD, job triggering,
// build lifecycle, resource version tracking, webhook handling, and trigger management.
type Service interface {
	// UserLogin authenticates a user by username and password, returning the user
	// with team memberships and a signed JWT token.
	UserLogin(ctx context.Context, un, pass string) (*user.WithMemberships, string, error)
	// RefreshToken generates a new JWT token for the given username without
	// requiring the password.
	RefreshToken(ctx context.Context, un string) (*user.WithMemberships, string, error)

	// GetUser retrieves a user and their team memberships by username.
	GetUser(ctx context.Context, un string) (*user.WithMemberships, error)
	// CreateUser creates a new user. If isHash is true, the password is already
	// hashed; otherwise it will be hashed before storage.
	CreateUser(ctx context.Context, u user.User, isHash bool) (*user.User, error)
	// ListUsers returns all registered users.
	ListUsers(ctx context.Context) ([]*user.User, error)
	// UpdateUser updates an existing user identified by username. If isHash is
	// true, the password is treated as already hashed.
	UpdateUser(ctx context.Context, un string, u user.User, isHash bool) (*user.User, error)
	// DeleteUser removes a user by username.
	DeleteUser(ctx context.Context, un string) error
	// ChangePassword updates the password for the given user after verifying the
	// old password.
	ChangePassword(ctx context.Context, un, oldPassword, newPassword string) error
	// UpdateProfile updates a user's display name and optionally their username.
	UpdateProfile(ctx context.Context, un string, fullName, newUsername string) (*user.User, error)

	// CreateTeam creates a new team and adds the specified user as its admin member.
	CreateTeam(ctx context.Context, un string, t team.Team) (*team.WithMembers, error)
	// ListTeams returns all teams that the given user is a member of.
	ListTeams(ctx context.Context, un string) ([]*team.WithMembers, error)
	// GetTeam retrieves a team by its canonical name, including its members.
	GetTeam(ctx context.Context, tc string) (*team.WithMembers, error)
	// UpdateTeam updates a team's properties identified by its canonical name.
	UpdateTeam(ctx context.Context, tc string, t team.Team) (*team.WithMembers, error)
	// DeleteTeam removes a team by its canonical name.
	DeleteTeam(ctx context.Context, tc string) error

	// CreateTeamMember adds a new member to the specified team.
	CreateTeamMember(ctx context.Context, tc string, tm team.Member) (*team.Member, error)
	// UpdateTeamMember updates an existing team member's role within the team.
	UpdateTeamMember(ctx context.Context, tc, mc string, tm team.Member) (*team.Member, error)
	// DeleteTeamMember removes a member from the specified team.
	DeleteTeamMember(ctx context.Context, tc, mc string) error

	// CreatePipeline parses the raw HCL pipeline configuration and persists the
	// pipeline along with its jobs, resources, resource types, runners, and secret types.
	CreatePipeline(ctx context.Context, tc, pn string, pp []byte, vars map[string]interface{}) (*pipeline.Pipeline, error)
	// UpdatePipeline replaces an existing pipeline's configuration, performing a
	// diff-based reconciliation of jobs, resources, resource types, runners, and
	// secret types. An optional newName renames the pipeline.
	UpdatePipeline(ctx context.Context, tc, pCan string, pp []byte, vars map[string]interface{}, newName ...string) (*pipeline.Pipeline, error)
	// GetPipeline retrieves a pipeline by team canonical and pipeline canonical.
	GetPipeline(ctx context.Context, tc, pn string) (*pipeline.Pipeline, error)
	// DeletePipeline removes a pipeline and all its associated entities.
	DeletePipeline(ctx context.Context, tc, pn string) error
	// ListPipelines returns all pipelines for the given team, enriched with last
	// build timestamps.
	ListPipelines(ctx context.Context, tc string) ([]*pipeline.Pipeline, error)
	// ListPipelinesPage returns one page of the team's pipelines as summaries
	// and the number of pipelines matching q. See pipeline.Repository.FilterSummary.
	ListPipelinesPage(ctx context.Context, tc, q string, sort pipeline.Sort, limit, offset uint32) ([]*pipeline.Summary, uint32, error)

	// SetPipelinePublic toggles the public visibility of a pipeline.
	SetPipelinePublic(ctx context.Context, tc, pn string, public bool) error

	// PausePipeline pauses a pipeline, preventing all its jobs from being triggered.
	PausePipeline(ctx context.Context, tc, pCan string) error
	// UnpausePipeline unpauses a pipeline and unpauses all its jobs.
	UnpausePipeline(ctx context.Context, tc, pCan string) error
	// PauseJob pauses a specific job within a pipeline.
	PauseJob(ctx context.Context, tc, pCan, jn string) error
	// UnpauseJob unpauses a specific job within a pipeline.
	UnpauseJob(ctx context.Context, tc, pCan, jn string) error

	// GetPublicPipeline retrieves a public pipeline with sensitive fields sanitized.
	GetPublicPipeline(ctx context.Context, tc, pn string) (*pipeline.Pipeline, error)
	// GetPublicPipelineImage generates a DOT graph image for a public pipeline.
	GetPublicPipelineImage(ctx context.Context, tc, pn, format string, hideIntermediates, groupParallel bool, versionID *uint32) ([]byte, error)
	// GetPublicPipelineJob retrieves a job from a public pipeline.
	GetPublicPipelineJob(ctx context.Context, tc, pn, jn string) (*job.Job, error)
	// ListPublicJobBuilds returns paginated builds for a job on a public pipeline,
	// with secret step logs redacted.
	ListPublicJobBuilds(ctx context.Context, tc, pn, jn string, before *uint32, after *uint32, limit uint32, statuses []build.Status) ([]*build.Build, bool, error)
	// ListPublicPipelineResources returns all resources for a public pipeline with
	// sensitive fields sanitized.
	ListPublicPipelineResources(ctx context.Context, tc, pn string) ([]*resource.Resource, error)
	// GetPublicPipelineResource retrieves a resource from a public pipeline with
	// sensitive fields sanitized.
	GetPublicPipelineResource(ctx context.Context, tc, pn, rCan string) (*resource.Resource, error)
	// ListPublicResourceVersions returns paginated resource versions for a public pipeline.
	ListPublicResourceVersions(ctx context.Context, tc, pn, rCan string, before *uint32, after *uint32, limit uint32) ([]*resource.Version, bool, error)

	// GetResourceVersionPath returns the path of jobs a specific resource version
	// passes through, along with the build status for each job.
	GetResourceVersionPath(ctx context.Context, tc, pn, rCan string, versionID uint32) (*resource.VersionPathResponse, error)
	// GetPublicResourceVersionPath returns the version path for a public pipeline.
	GetPublicResourceVersionPath(ctx context.Context, tc, pn, rCan string, versionID uint32) (*resource.VersionPathResponse, error)

	// GetPipelineImage generates a DOT graph representation of a pipeline's jobs
	// and resources. When hideIntermediates is true, intermediate resource nodes
	// are removed and jobs connect directly. When groupParallel is true, jobs
	// sharing identical upstream parents are collapsed into a single HTML label node.
	// When versionID is non-nil, the graph is filtered to show only the version's path.
	GetPipelineImage(ctx context.Context, tc, pn, format string, hideIntermediates, groupParallel bool, versionID *uint32) ([]byte, error)
	// CreatePipelineImage generates a DOT graph image from raw pipeline
	// configuration bytes without persisting the pipeline.
	CreatePipelineImage(ctx context.Context, tc string, pp []byte, vars map[string]interface{}, format string) ([]byte, error)

	// TriggerPipelineJob creates a pending build for the specified job and enqueues
	// it for execution. inputValues provides parameter values for jobs with input
	// blocks; manual indicates whether this is a manual trigger (requiring required inputs).
	TriggerPipelineJob(ctx context.Context, tc, pn, jn string, inputValues map[string]string, manual bool) error
	// ListPipelineJobs returns all jobs for the given pipeline enriched with
	// their latest build status.
	ListPipelineJobs(ctx context.Context, tc, pn string) ([]job.WithStatus, error)
	// ListPublicPipelineJobs returns all jobs for a public pipeline enriched
	// with their latest build status.
	ListPublicPipelineJobs(ctx context.Context, tc, pn string) ([]job.WithStatus, error)
	// GetPipelineJob retrieves a job by its name within a pipeline.
	GetPipelineJob(ctx context.Context, tc, pn, jn string) (*job.Job, error)

	// CreateJobBuild creates a new pending build for the specified job.
	CreateJobBuild(ctx context.Context, tc, pn, jn string, b build.Build) (*build.Build, error)
	// CreateRetryJobBuild creates a retry build under the given parent build number.
	CreateRetryJobBuild(ctx context.Context, tc, pn, jn, parentBuildNumber string, b build.Build) (*build.Build, error)
	// UpdateJobBuild updates an existing build's state and metadata.
	UpdateJobBuild(ctx context.Context, tc, pn, jn string, buildNumber string, b build.Build) error
	// DeleteJobBuild removes a build by its build number.
	DeleteJobBuild(ctx context.Context, tc, pn, jn string, buildNumber string) error
	// ListJobBuilds returns paginated builds for a job, supporting cursor-based
	// pagination with before and after parameters. The boolean return value
	// indicates whether more results exist. When statuses is non-empty, only
	// builds matching one of the given statuses are returned.
	ListJobBuilds(ctx context.Context, tc, pn, jn string, before *uint32, after *uint32, limit uint32, statuses []build.Status) ([]*build.Build, bool, error)
	// ListJobBuildsSummary is like ListJobBuilds but omits step data for efficiency.
	// Use this for list views where only build metadata (id, build_number, status,
	// started_at, duration) is needed.
	ListJobBuildsSummary(ctx context.Context, tc, pn, jn string, before *uint32, after *uint32, limit uint32, statuses []build.Status) ([]*build.Build, bool, error)
	// GetJobBuild retrieves a single build by its build number.
	GetJobBuild(ctx context.Context, tc, pn, jn string, buildNumber string) (*build.Build, error)
	// CancelJobBuild cancels a running or pending build and notifies the next
	// pending build in the queue.
	CancelJobBuild(ctx context.Context, tc, pn, jn string, buildNumber string) error
	// GetBuildReport generates a structured JSON report for a build containing
	// all runtime data including approvals, versions, and step logs.
	GetBuildReport(ctx context.Context, tc, pn, jn, buildNumber string) (*build.BuildReport, error)
	// RetryJobBuild creates a retry of a completed build and enqueues it for execution.
	RetryJobBuild(ctx context.Context, tc, pn, jn, buildNumber string) error
	// FindBuildGetVersions returns the resource version IDs fetched during get
	// steps of the specified build.
	FindBuildGetVersions(ctx context.Context, tc, pn, jn string, buildID uint32) (map[string]uint32, error)

	// StartPendingBuild transitions a pending build to started status, respecting
	// the job's concurrency limit.
	StartPendingBuild(ctx context.Context, tc, pn, jn string, buildID uint32) (*build.Build, error)
	// FindOldestPendingBuild returns the oldest pending build for the specified job.
	FindOldestPendingBuild(ctx context.Context, tc, pn, jn string) (*build.Build, error)
	// NotifySerialGroupPendingBuilds finds all jobs sharing serial groups with the
	// given job and enqueues their oldest pending builds for execution.
	NotifySerialGroupPendingBuilds(ctx context.Context, tc, pn, jn string)

	// EvaluateDownstreamJobs checks all jobs in the pipeline that have passed
	// constraints referencing completedJobName. For each that is ready (all
	// upstream jobs succeeded with a common version), it creates a pending build.
	EvaluateDownstreamJobs(ctx context.Context, tc, pn, completedJobName string) error

	// ListPipelineResources returns all resources for the given pipeline.
	ListPipelineResources(ctx context.Context, tc, pn string) ([]*resource.Resource, error)
	// GetPipelineResource retrieves a resource by its canonical name within a pipeline.
	GetPipelineResource(ctx context.Context, tc, pn, rCan string) (*resource.Resource, error)
	// UpdatePipelineResource updates a resource's metadata within a pipeline.
	UpdatePipelineResource(ctx context.Context, tc, pn, rCan string, r resource.Resource) error
	// UpdateResourceCheckLogs records the output of a resource check. It is
	// the one resource write a worker makes, and it touches nothing but the
	// logs: the resource's type and params, which decide what a check runs,
	// stay whatever the pipeline config says.
	UpdateResourceCheckLogs(ctx context.Context, tc, pn, rCan, logs string) error
	// TriggerPipelineResource enqueues a resource check and updates the resource's
	// next check time.
	TriggerPipelineResource(ctx context.Context, tc, pn, rCan string) error
	// CreateResourceVersion creates a new version for the specified resource.
	CreateResourceVersion(ctx context.Context, tc, pn, rCan string, v resource.Version) (*resource.Version, error)
	// ListResourceVersions returns paginated versions for a resource, supporting
	// cursor-based pagination.
	ListResourceVersions(ctx context.Context, tc, pn, rCan string, before *uint32, after *uint32, limit uint32) ([]*resource.Version, bool, error)

	// InsertBuildGetVersion records the resource version fetched by a get step
	// during a build.
	InsertBuildGetVersion(ctx context.Context, tc, pn, jn string, buildID uint32, stepName string, versionID uint32) error

	// PinResourceVersion pins a resource to a specific version, preventing the scheduler from advancing.
	PinResourceVersion(ctx context.Context, tc, pn, rCan string, versionID uint32) error
	// UnpinResourceVersion removes the version pin from a resource.
	UnpinResourceVersion(ctx context.Context, tc, pn, rCan string) error
	// TriggerResourceVersion triggers immediate downstream jobs with a specific resource version.
	TriggerResourceVersion(ctx context.Context, tc, pn, rCan string, versionID uint32) error

	// WebhookTrigger triggers a resource check using the resource's unique
	// webhook token.
	WebhookTrigger(ctx context.Context, token string) error
	// RegenerateWebhookToken generates a new webhook token for the specified
	// resource, invalidating the old one.
	RegenerateWebhookToken(ctx context.Context, tc, pn, rCan string) (string, error)

	// CreateTrigger creates a new trigger event with the given name and version
	// data within a team.
	CreateTrigger(ctx context.Context, tc, name string, version map[string]interface{}) (*trigger.Trigger, error)
	// ListTriggersAfter returns all trigger events with IDs greater than afterID
	// for the given trigger name.
	ListTriggersAfter(ctx context.Context, tc, name string, afterID uint32) ([]*trigger.Trigger, error)

	// WorkerHeartbeat registers or updates a worker's heartbeat.
	WorkerHeartbeat(ctx context.Context, w wkr.Worker) error
	// ListWorkers returns all registered workers.
	ListWorkers(ctx context.Context) ([]*wkr.Worker, error)
	// WorkersHealth returns true if at least one worker is healthy.
	WorkersHealth(ctx context.Context) (bool, error)
	// DeleteWorker removes a worker by name.
	DeleteWorker(ctx context.Context, name string) error

	// CreateApiToken creates a new API token for the given user.
	// If personal is true, teamCanonical and tokenRole are ignored.
	CreateApiToken(ctx context.Context, username, name string, personal bool, teamCanonical string, tokenRole role.Role, expiresAt *time.Time) (*apitoken.WithPlaintext, error)
	// ListApiTokens returns all API tokens for the given user.
	ListApiTokens(ctx context.Context, username string) ([]*apitoken.Token, error)
	// DeleteApiToken deletes an API token by ID, scoped to the given user.
	DeleteApiToken(ctx context.Context, username string, tokenID uint32) error
	// FindApiTokenByHash looks up an API token by its SHA-256 hash.
	FindApiTokenByHash(ctx context.Context, tokenHash string) (*apitoken.AuthResult, error)
	// UpdateApiTokenLastUsed updates the last_used_at timestamp for a token.
	UpdateApiTokenLastUsed(ctx context.Context, tokenID uint32)

	// ApproveBuild records an approval vote for a build waiting for approval.
	ApproveBuild(ctx context.Context, tc, pc, jn, buildNumber, username, message string) error
	// RejectBuild records a rejection vote and immediately fails the build.
	RejectBuild(ctx context.Context, tc, pc, jn, buildNumber, username, message string) error
	// MarkBuildAsWarning changes a failed build to warning status and triggers
	// downstream job evaluation.
	MarkBuildAsWarning(ctx context.Context, tc, pc, jn, buildNumber string) error

	// ListAuditLog returns audit log entries for the given team matching the
	// filter options. The boolean return value indicates whether more results exist.
	ListAuditLog(ctx context.Context, tc string, opts auditlog.FilterOpts) ([]*auditlog.Entry, bool, error)

	// SetTeamSecret stores a team-scoped secret store entry.
	SetTeamSecret(ctx context.Context, tc, name, value string, kind secret.Kind) error
	// SetPipelineSecret stores a pipeline-scoped secret store entry.
	SetPipelineSecret(ctx context.Context, tc, pn, name, value string, kind secret.Kind) error
	// ListTeamSecrets returns the team-scoped entries. Plain entries carry
	// their value; secret values are never returned.
	ListTeamSecrets(ctx context.Context, tc string) ([]*secret.Entry, error)
	// ListPipelineSecrets returns the pipeline-scoped entries. Plain entries
	// carry their value; secret values are never returned.
	ListPipelineSecrets(ctx context.Context, tc, pn string) ([]*secret.Entry, error)
	// DeleteTeamSecret removes a team-scoped entry.
	DeleteTeamSecret(ctx context.Context, tc, name string) error
	// DeletePipelineSecret removes a pipeline-scoped entry.
	DeletePipelineSecret(ctx context.Context, tc, pn, name string) error
	// ResolvePipelineValues returns the values a pipeline references, with the
	// plain ones flagged so they are not masked. Used by workers at build time.
	ResolvePipelineValues(ctx context.Context, tc, pn string) (*secret.Resolved, error)

	// GenerateTeamWorkerToken generates (or regenerates) a team-scoped worker
	// token by creating a new salt, storing it, and signing a JWT.
	GenerateTeamWorkerToken(ctx context.Context, tc string) (string, error)
	// GetTeamWorkerToken returns the current team worker token, or empty string
	// if none has been generated.
	GetTeamWorkerToken(ctx context.Context, tc string) (string, error)
	// VerifyTeamWorkerTokenSalt reports whether salt is still the team's
	// current worker token salt, i.e. whether a team-scoped worker JWT
	// carrying it has not been revoked by a token regeneration.
	VerifyTeamWorkerTokenSalt(ctx context.Context, tc, salt string) (bool, error)

	// GetAuthMethods returns the enabled auth methods for the login page.
	GetAuthMethods(ctx context.Context) (*oauthprovider.AuthMethods, error)
	// GetOAuthProvider retrieves a single OAuth provider by canonical.
	GetOAuthProvider(ctx context.Context, canonical string) (*oauthprovider.Provider, error)
	// CreateOAuthProvider creates a new OAuth provider configuration.
	CreateOAuthProvider(ctx context.Context, p oauthprovider.Provider) (*oauthprovider.Provider, error)
	// ListOAuthProviders returns all OAuth provider configurations.
	ListOAuthProviders(ctx context.Context) ([]*oauthprovider.Provider, error)
	// UpdateOAuthProvider updates an existing OAuth provider.
	UpdateOAuthProvider(ctx context.Context, canonical string, p oauthprovider.Provider) (*oauthprovider.Provider, error)
	// DeleteOAuthProvider deletes an OAuth provider by canonical.
	DeleteOAuthProvider(ctx context.Context, canonical string) error
	// GetAuthSettings returns the global auth settings.
	GetAuthSettings(ctx context.Context) (*oauthprovider.AuthSettings, error)
	// UpdateAuthSettings updates the global auth settings.
	UpdateAuthSettings(ctx context.Context, settings oauthprovider.AuthSettings) error
	// ListLinkedAccounts returns the OAuth links for a user.
	ListLinkedAccounts(ctx context.Context, userID uint32) ([]*oauthprovider.LinkedAccount, error)
	// UnlinkAccount removes an OAuth link for a user.
	UnlinkAccount(ctx context.Context, userID uint32, canonical string) error
	// OAuthCompleteProfile creates a user from a temp OAuth token and links the account.
	OAuthCompleteProfile(ctx context.Context, tempToken, username, fullName string) (*user.WithMemberships, string, error)
	// FindOAuthUserLink looks up an OAuth user link by provider ID and subject.
	FindOAuthUserLink(ctx context.Context, providerID uint32, subject string) (*oauthprovider.UserLink, error)
	// CreateOAuthUserLink creates a new OAuth user link.
	CreateOAuthUserLink(ctx context.Context, link oauthprovider.UserLink) (uint32, error)
	// FindUserByID retrieves a user by their ID.
	FindUserByID(ctx context.Context, userID uint32) (*user.User, error)
}

// PikoCI is the primary implementation of the Service interface. It coordinates
// between repository backends for persistence, a work notifier for async job and
// resource check dispatching, and a background scheduler for periodic resource
// checks.
type PikoCI struct {
	// Notifier broadcasts work availability to waiting workers.
	Notifier *notifier.WorkNotifier
	// Users is the repository for user persistence.
	Users user.Repository
	// Teams is the repository for team persistence.
	Teams         team.Repository
	// Pipelines is the repository for pipeline persistence.
	Pipelines     pipeline.Repository
	// Jobs is the repository for job persistence.
	Jobs          job.Repository
	// Resources is the repository for resource persistence.
	Resources     resource.Repository
	// ResourceTypes is the repository for resource type persistence.
	ResourceTypes restype.Repository
	// Builds is the repository for build persistence.
	Builds        build.Repository
	// Runners is the repository for runner persistence.
	Runners       runner.Repository
	// SecretTypes is the repository for secret type persistence.
	SecretTypes   sectype.Repository
	// Secrets is the repository for the secret store. It is nil when the
	// store has not been enabled.
	Secrets       secret.Repository
	// Cipher encrypts and decrypts secret-kind values. It is nil when the
	// store has not been enabled, and unconfigured when no master key was
	// supplied; plain entries do not use it.
	Cipher        *secret.Cipher
	// Triggers is the repository for trigger persistence.
	Triggers      trigger.Repository
	// Workers is the repository for worker persistence.
	Workers       wkr.Repository
	// ApiTokens is the repository for API token persistence.
	ApiTokens     apitoken.Repository
	// AuditLogs is the repository for audit log persistence.
	AuditLogs     auditlog.Repository
	// OAuthProviders is the repository for OAuth provider persistence.
	OAuthProviders oauthprovider.Repository
	// StartUoW begins a new unit of work for transactional operations.
	StartUoW      unitwork.StartUnitOfWork
	// Ctx is the root context for the service.
	Ctx           context.Context

	// JWTSecret is the signing key used for JWT token generation and validation.
	JWTSecret []byte
	// SessionLifetime is the maximum duration a session token is valid.
	// Zero means sessions never expire.
	SessionLifetime time.Duration

	// DefaultCheckInterval is the check schedule of resources with no
	// check_interval. New sets it to scheduler.DefaultCheckInterval.
	DefaultCheckInterval string

	// KeepVersions is how many versions each resource keeps; older unreferenced
	// versions are deleted when a new one is created. Zero keeps every version.
	KeepVersions int

	// GRPCServer is set by the server command to enable cancellation routing
	// via gRPC streams. It is nil when no gRPC server is running.
	GRPCServer interface {
		CancelBuild(buildID string, reason string) error
	}

	// TeamWorkerChecker reports whether a team has online team-scoped workers.
	// Used by NextWork to let global workers defer to team workers.
	// Nil means no team workers exist (e.g. embedded worker mode).
	TeamWorkerChecker interface {
		HasTeamWorkers(tc string) bool
	}

	scheduler *scheduler.Scheduler
	logger    *slog.Logger
}

// New creates a new PikoCI service instance with all required dependencies. It
// initializes the internal scheduler for periodic resource checks and returns
// the configured service ready for use.
func New(ctx context.Context, ur user.Repository, tr team.Repository, pr pipeline.Repository, jr job.Repository, rr resource.Repository, rt restype.Repository, br build.Repository, rur runner.Repository, str sectype.Repository, tgr trigger.Repository, wr wkr.Repository, atr apitoken.Repository, alr auditlog.Repository, opr oauthprovider.Repository, suow unitwork.StartUnitOfWork, js []byte, wn *notifier.WorkNotifier, l *slog.Logger) *PikoCI {
	if l == nil {
		l = slog.Default()
	}
	sched := scheduler.New(rr, pr, wn, l)
	p := &PikoCI{
		Ctx:           ctx,
		Notifier:      wn,
		Users:         ur,
		Teams:         tr,
		Pipelines:     pr,
		Jobs:          jr,
		Resources:     rr,
		ResourceTypes: rt,
		Builds:        br,
		Runners:       rur,
		SecretTypes:   str,
		Triggers:      tgr,
		Workers:       wr,
		ApiTokens:     atr,
		AuditLogs:     alr,
		OAuthProviders: opr,
		StartUoW:      suow,
		JWTSecret:     js,
		DefaultCheckInterval: scheduler.DefaultCheckInterval,
		logger:        l,
		scheduler:     sched,
	}
	sched.SetEvaluator(p)
	return p
}

// cronResourceType is the name of the built-in resource type that emits a new
// version on each check.
const cronResourceType = "cron"

// checkIntervalSpec returns the schedule for a resource's check_interval,
// falling back to the server default when the resource does not set one. A
// cron resource does not take the server default: its interval is how often
// it fires, not how often it is polled, so it must not change with a setting
// meant to reduce polling.
func (q *PikoCI) checkIntervalSpec(resourceType, spec string) string {
	if spec != "" {
		return spec
	}
	if resourceType == cronResourceType {
		return scheduler.DefaultCheckInterval
	}
	return q.DefaultCheckInterval
}

// StartScheduler starts the background scheduler that polls for due resources.
func (q *PikoCI) StartScheduler(ctx context.Context) {
	q.scheduler.Start(ctx)
}
