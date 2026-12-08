package cmd

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/cycloidio/sqlr"
	"github.com/golang-jwt/jwt/v5"
	"github.com/gorilla/handlers"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/soheilhy/cmux"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	workerv1 "github.com/pikoci/pikoci/gen/worker/v1"
	"github.com/pikoci/pikoci/pikoci"
	"github.com/pikoci/pikoci/pikoci/config"
	"github.com/xescugc/duration"
	pikogrpc "github.com/pikoci/pikoci/pikoci/grpc"
	"github.com/pikoci/pikoci/pikoci/notifier"
	"github.com/pikoci/pikoci/pikoci/scheduler"
	"github.com/pikoci/pikoci/pikoci/mysql"
	"github.com/pikoci/pikoci/pikoci/mysql/migrate"
	"github.com/xyproto/randomstring"
	tshttp "github.com/pikoci/pikoci/pikoci/transport/http"
	"github.com/pikoci/pikoci/pikoci/unitwork"
	"github.com/pikoci/pikoci/pikoci/user"
	"github.com/pikoci/pikoci/worker"
	"google.golang.org/grpc"

	"github.com/adrg/xdg"
)

// mainTeamCanonical is the default team canonical name used at startup.
var mainTeamCanonical = "main"

// serverViper is the viper instance used for server command flag and env var binding.
var serverViper = viper.New()

// sqliteDBFile returns the SQLite file to open for --db-name, and a warning
// to log when it opens a different file than the one named.
//
// Before --db-name was honoured for SQLite, all data lived in legacyFile even
// when --db-name was set. If the named file holds no database but legacyFile
// does, legacyFile is kept so an upgrade neither loses data nor stops the
// server. An empty file counts as holding no database, because a path that was
// never used can still have one left behind by a touch or a failed run. If
// legacyFile was moved without its -wal file, which can hold all recent
// writes, opening the moved file would look like data loss, so that is an
// error.
func sqliteDBFile(dbName, legacyFile string) (path, warning string, err error) {
	path, err = filepath.Abs(dbName)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve --db-name %q: %w", dbName, err)
	}
	// The SQLite driver takes everything after the first '?' as DSN parameters,
	// so it would open a different file than the one requested.
	if strings.Contains(path, "?") {
		return "", "", fmt.Errorf("invalid --db-name %q: a SQLite path cannot contain '?'", dbName)
	}

	dir := filepath.Dir(path)
	if fi, err := os.Stat(dir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("--db-name %q: directory %s does not exist", dbName, dir)
		}
		return "", "", fmt.Errorf("--db-name %q: %w", dbName, err)
	} else if !fi.IsDir() {
		return "", "", fmt.Errorf("--db-name %q: %s is not a directory", dbName, dir)
	}

	if path == legacyFile {
		if err := dbFileWritable(path); err != nil {
			return "", "", err
		}
		return path, "", nil
	}

	pathExists, pathSize, err := statFile(path)
	if err != nil {
		return "", "", fmt.Errorf("--db-name %q: %w", dbName, err)
	}
	legacyExists, err := fileExists(legacyFile)
	if err != nil {
		return "", "", fmt.Errorf("failed to check for an existing database at %s: %w", legacyFile, err)
	}

	// An empty file holds no database, so it must not keep the fallback below
	// from finding the one that is already in use. The -wal guard further down
	// still keys off mere existence, so an empty file cannot mask a legacyFile
	// that was moved without its -wal.
	if pathSize == 0 && legacyExists {
		if err := dbFileWritable(legacyFile); err != nil {
			return "", "", err
		}
		reason := "does not exist"
		move := "To use %[1]s, stop the server and move %[2]s with its -wal and -shm files there."
		if pathExists {
			reason = "is an empty file and holds no database"
			move = "To use %[1]s, stop the server, delete the empty file, and move %[2]s with its -wal and -shm files there."
		}
		return legacyFile, fmt.Sprintf(
			"--db-name selects %[1]s, which "+reason+", so the existing database at %[2]s is used instead "+
				"(earlier versions ignored --db-name for SQLite). "+move,
			path, legacyFile,
		), nil
	}

	if pathExists && !legacyExists {
		fi, err := os.Stat(legacyFile + "-wal")
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", "", fmt.Errorf("failed to check for an existing database at %s: %w", legacyFile, err)
		}
		if err == nil && fi.Size() > 0 {
			return "", "", fmt.Errorf(
				"%[1]s-wal still holds data, but %[1]s is gone. Recent writes are in that -wal file, so opening %[2]s without it would lose them. "+
					"Stop the server and move %[1]s-wal and %[1]s-shm next to %[2]s, renamed to %[2]s-wal and %[2]s-shm",
				legacyFile, path,
			)
		}
	}

	if err := dbFileWritable(path); err != nil {
		return "", "", err
	}

	return path, "", nil
}

// statFile reports whether path exists and, if it does, its size. Errors other
// than "not found", such as a permission error, are returned rather than
// treated as missing.
func statFile(path string) (exists bool, size int64, err error) {
	fi, err := os.Stat(path)
	if err == nil {
		return true, fi.Size(), nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, 0, nil
	}
	return false, 0, err
}

// dbFileWritable reports an error when path exists but cannot be opened for
// writing. Without this check SQLite fails later, during migrations, with
// "attempt to write a readonly database", which under a supervisor that
// restarts the server becomes a crash loop that never names the file at fault.
// A missing file is fine: SQLite creates it, and the parent directory is
// already checked by the caller.
func dbFileWritable(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf(
				"database file %s exists but is not writable by the user running the server, so migrations would fail. "+
					"Check its owner and mode. Do not replace it with an empty file: the database in use may be at another path",
				path,
			)
		}
		return fmt.Errorf("failed to open database file %s for writing: %w", path, err)
	}
	return f.Close()
}

// fileExists reports whether path exists. Errors other than "not found", such
// as a permission error, are returned rather than treated as missing.
func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// serverCmd is the cobra command that starts the PikoCI server.
var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Starts the PikoCI server",
	RunE: func(cmd *cobra.Command, args []string) error {
		ctx, cancel := context.WithCancel(cmd.Context())
		defer cancel()

		// Load config file if provided
		cfgFile, _ := cmd.Flags().GetString("config")
		if cfgFile != "" {
			serverViper.SetConfigFile(cfgFile)
			if err := serverViper.ReadInConfig(); err != nil {
				return fmt.Errorf("error loading config file: %v", err)
			}
		}

		var cfg config.Config
		if err := serverViper.Unmarshal(&cfg); err != nil {
			return fmt.Errorf("error unmarshalling config: %v", err)
		}

		if cfg.JWTSecret == "" {
			return fmt.Errorf("required flag \"jwt-secret\" not set")
		}
		jwtSecret := []byte(cfg.JWTSecret)

		// Before connecting: a bad value must not leave migrations applied.
		if err := validateDefaultCheckInterval(cfg.DefaultCheckInterval); err != nil {
			return err
		}
		if cfg.KeepVersions < 0 {
			return fmt.Errorf("invalid --keep-versions value %d: must be 0 or more", cfg.KeepVersions)
		}

		logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: parseSlogLevel(cfg.LogLevel)}))
		logger = logger.With("service", "pikoci")

		if cfg.DBSystem != mysql.Mem && cfg.DBSystem != mysql.MySQL && cfg.DBSystem != mysql.SQLite && cfg.DBSystem != mysql.PostgreSQL {
			return fmt.Errorf("invalid DBSystem %q, should be one of: %s, %s, %s or %s", cfg.DBSystem, mysql.Mem, mysql.MySQL, mysql.SQLite, mysql.PostgreSQL)
		}

		var dbFile string
		if cfg.DBSystem == mysql.SQLite {
			var err error
			if cfg.DBName == "" {
				dbFile, err = xdg.DataFile(filepath.Join(AppName, AppName+".db"))
				if err != nil {
					return fmt.Errorf("failed to create dbFile: %v", err)
				}
			} else {
				var warning string
				dbFile, warning, err = sqliteDBFile(cfg.DBName, filepath.Join(xdg.DataHome, AppName, AppName+".db"))
				if err != nil {
					return err
				}
				if warning != "" {
					logger.Warn(warning)
				}
			}
			logger.Info("Using SQLite database", "path", dbFile)
		}
		logger.Info("DB connection starting ...", "db-system", cfg.DBSystem)
		db, err := mysql.New(cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, mysql.Options{
			DBName:          cfg.DBName,
			MultiStatements: true,
			ClientFoundRows: true,
			System:          cfg.DBSystem,
			DBFile:          dbFile,
		})
		if err != nil {
			return fmt.Errorf("failed to connect to database: %w", err)
		}
		logger.Info("DB connection started", "db-system", cfg.DBSystem)

		if serverViper.GetBool("run-migrations") {
			logger.Info("Running migrations")
			err := migrate.Migrate(db, cfg.DBSystem)
			if err != nil {
				return fmt.Errorf("failed to run migrations: %w", err)
			}
			logger.Info("Migrations ran")
		}

		var querier sqlr.Querier = db
		if mysql.IsPostgreSQL(cfg.DBSystem) {
			querier = mysql.NewPGQuerier(db)
		}

		ur := mysql.NewUserRepository(querier)
		tr := mysql.NewTeamRepository(querier)
		ppr := mysql.NewPipelineRepository(querier)
		jr := mysql.NewJobRepository(querier)
		rr := mysql.NewResourceRepository(querier, cfg.DBSystem)
		rt := mysql.NewResourceTypeRepository(querier)
		br := mysql.NewBuildRepository(querier, cfg.DBSystem)
		rur := mysql.NewRunnerRepository(querier)
		str := mysql.NewSecretTypeRepository(querier)
		tgr := mysql.NewTriggerRepository(querier)
		wr := mysql.NewWorkerRepository(querier, cfg.DBSystem)
		atr := mysql.NewApiTokenRepository(querier)
		alr := mysql.NewAuditLogRepository(querier)
		opr := mysql.NewOAuthProviderRepository(querier)
		sr := mysql.NewSecretRepository(querier)

		suow := unitwork.NewStartUnitOfWork(db, cfg.DBSystem)

		wn := notifier.New()

		logger.Info("initializing service")
		var svc = pikoci.New(ctx, ur, tr, ppr, jr, rr, rt, br, rur, str, tgr, wr, atr, alr, opr, suow, jwtSecret, wn, logger)

		// The secret store is optional. With no --secret-key the server runs
		// exactly as before and secret operations report that they are not
		// configured, rather than failing startup for everyone who does not
		// use secrets.
		svc.EnableSecretStore(sr, cfg.SecretKey)
		if cfg.SecretKey == "" {
			logger.Info("secret encryption disabled: set --secret-key or PIKOCI_SECRET_KEY to store and read secrets. Plain config entries still work")
		}

		if cfg.SessionLifetime != "" && cfg.SessionLifetime != "0" {
			d, err := duration.Parse(cfg.SessionLifetime)
			if err != nil {
				return fmt.Errorf("invalid --session-lifetime value %q: %w", cfg.SessionLifetime, err)
			}
			svc.SessionLifetime = d
			logger.Info("session lifetime configured", "duration", d)
		}

		if cfg.DefaultCheckInterval != "" {
			svc.DefaultCheckInterval = cfg.DefaultCheckInterval
		}
		svc.KeepVersions = cfg.KeepVersions

		// Recover builds orphaned by a previous crash or unclean shutdown.
		if n, err := svc.RecoverOrphanedBuilds(ctx); err != nil {
			logger.Error("failed to recover orphaned builds", "error", err)
		} else if n > 0 {
			logger.Warn("failed orphaned builds from previous shutdown", "count", n)
		}

		svc.StartScheduler(ctx)
		logger.Info("initialized service")

		oauthStateStore := pikoci.NewOAuthStateStore(ctx)
		if normalizedExternalURL, ok := tshttp.NormalizeExternalURL(cfg.ExternalURL); !ok {
			logger.Warn("external-url is not set; OAuth callback URLs will be derived from each request's host, set --external-url (EXTERNAL_URL) to the server's public URL to pin them")
		} else if err := tshttp.ValidateExternalURL(normalizedExternalURL); err != nil {
			return fmt.Errorf("invalid --external-url %q: %w", cfg.ExternalURL, err)
		}

		logger.Info("initializing http handlers")
		var handler = tshttp.Handler(svc, jwtSecret, logger.With("component", "HTTP"), db, cfg.DBSystem, Version, Commit, cfg.ExternalURL, oauthStateStore)
		logger.Info("initialized http handlers")

		reg := prometheus.NewRegistry()
		reg.MustRegister(collectors.NewGoCollector())
		reg.MustRegister(collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))

		httpRequests := prometheus.NewCounterVec(
			prometheus.CounterOpts{Name: "http_requests_total", Help: "Total HTTP requests by status code and method."},
			[]string{"code", "method"},
		)
		httpDuration := prometheus.NewHistogramVec(
			prometheus.HistogramOpts{Name: "http_request_duration_seconds", Help: "HTTP request duration in seconds."},
			[]string{"code", "method"},
		)
		reg.MustRegister(httpRequests, httpDuration)

		workersGauge := prometheus.NewGaugeVec(
			prometheus.GaugeOpts{Name: "pikoci_workers", Help: "Number of registered workers by status."},
			[]string{"status"},
		)
		reg.MustRegister(workersGauge)

		// Update worker metrics periodically
		go func() {
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				workers, err := svc.ListWorkers(ctx)
				if err == nil {
					counts := map[string]float64{"healthy": 0, "stale": 0}
					for _, w := range workers {
						counts[string(w.Status)]++
					}
					for status, count := range counts {
						workersGauge.WithLabelValues(status).Set(count)
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				}
			}
		}()

		instrumentedHandler := promhttp.InstrumentHandlerCounter(httpRequests,
			promhttp.InstrumentHandlerDuration(httpDuration, handler),
		)

		mux := http.NewServeMux()
		mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))
		mux.Handle("/", instrumentedHandler)

		// Create gRPC server for worker streaming
		streamMgr := pikogrpc.NewWorkerStreamManager()
		grpcServer := pikogrpc.NewServer(svc, wn, streamMgr, jwtSecret, tr, logger.With("component", "gRPC"))
		grpcSrv := grpc.NewServer()
		workerv1.RegisterWorkerServiceServer(grpcSrv, grpcServer)

		// Store gRPC server on the service for cancellation routing
		svc.GRPCServer = grpcServer
		svc.TeamWorkerChecker = streamMgr

		svr := &http.Server{
			Handler: handlers.CombinedLoggingHandler(os.Stdout, mux),
		}

		errs := make(chan error, 1)

		// Use cmux to multiplex gRPC and HTTP on the same port
		lis, err := net.Listen("tcp", fmt.Sprintf(":%d", cfg.Port))
		if err != nil {
			return fmt.Errorf("failed to listen on port %d: %w", cfg.Port, err)
		}
		m := cmux.New(lis)
		grpcLis := m.MatchWithWriters(cmux.HTTP2MatchHeaderFieldSendSettings("content-type", "application/grpc"))
		httpLis := m.Match(cmux.Any())

		go func() {
			logger.Info("starting gRPC transport", "port", cfg.Port)
			if err := grpcSrv.Serve(grpcLis); err != nil {
				errs <- fmt.Errorf("gRPC server error: %w", err)
			}
		}()
		go func() {
			logger.Info("starting HTTP transport", "port", cfg.Port)
			if err := svr.Serve(httpLis); err != nil && err != http.ErrServerClosed {
				errs <- fmt.Errorf("HTTP server error: %w", err)
			}
		}()
		go func() {
			if err := m.Serve(); err != nil {
				// cmux.ErrListenerClosed is expected on shutdown
				select {
				case <-ctx.Done():
				default:
					errs <- fmt.Errorf("cmux error: %w", err)
				}
			}
		}()

		if !cfg.RunWorker {
			wt := generateWorkerJWT(jwtSecret)
			logger.Info("Worker token for standalone workers", "token", wt)
		}

		// Seed the --pipeline-* and --users flags before the embedded worker
		// starts, so it cannot claim jobs while the pipeline is still being
		// reconciled.
		pipelineName := serverViper.GetString("pipeline-name")
		if pipelineName != "" {
			pipelineConfig := serverViper.GetString("pipeline-config")
			pipelineVars := serverViper.GetString("vars")
			teamCanonical := serverViper.GetString("team-canonical")
			err = createOrUpdatePipeline(ctx, svc, teamCanonical, pipelineName, pipelineConfig, pipelineVars)
			if err != nil {
				return err
			}
		}
		if users := cfg.Users; len(users) != 0 {
			for _, u := range users {
				us := strings.SplitN(u, userPasswordSeparator, 2)
				if len(us) != 2 {
					return fmt.Errorf("invalid user format %q, expected USERNAME:HASH", u)
				}
				isHashed := true
				_, err = svc.CreateOrUpdateUser(ctx, user.User{FullName: us[0], Username: us[0], Password: us[1]}, isHashed)
				if err != nil {
					return fmt.Errorf("failed to create user %q: %w", us[0], err)
				}
			}
		}

		var workers []*worker.Worker
		var wg *sync.WaitGroup
		if cfg.RunWorker {
			logger.Info("Starting Worker ...")
			var werr error
			embeddedName := "embedded-" + randomstring.HumanFriendlyEnglishString(8)
			workers, wg, werr = runWorker(ctx, svc, cfg.Concurrency, cfg.LogLevel, embeddedName, nil, false)
			if werr != nil {
				return fmt.Errorf("worker failed to start: %w", werr)
			}
		}

		drainTimeout, err := time.ParseDuration(cfg.DrainTimeout)
		if err != nil {
			return fmt.Errorf("invalid drain-timeout %q: %w", cfg.DrainTimeout, err)
		}

		quit := make(chan os.Signal, 1)
		stop := make(chan os.Signal, 1)
		signal.Notify(quit, syscall.SIGQUIT)
		signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

		select {
		case sig := <-quit:
			logger.Info("received signal, starting graceful shutdown", "signal", sig)

			// Single deadline shared across both embedded and separated worker drain.
			deadline := time.After(drainTimeout)

			if cfg.RunWorker && workers != nil {
				for _, w := range workers {
					w.Drain()
				}
				logger.Info("workers draining, waiting for in-flight jobs to finish...", "timeout", drainTimeout)

				done := make(chan struct{})
				go func() { wg.Wait(); close(done) }()

				select {
				case <-done:
					logger.Info("all embedded workers finished")
				case <-deadline:
					logger.Warn("embedded worker drain timed out")
				}
			}

			// Wait for any remaining started builds (from separated workers).
			for {
				n, err := svc.CountStartedBuilds(ctx)
				if err != nil {
					logger.Error("failed to count started builds during drain", "error", err)
					break
				}
				if n == 0 {
					logger.Info("no running builds remaining")
					break
				}
				logger.Info("waiting for running builds to finish", "count", n)
				select {
				case <-time.After(2 * time.Second):
					continue
				case <-deadline:
					failed, err := svc.RecoverOrphanedBuilds(ctx)
					if err != nil {
						logger.Error("failed to recover orphaned builds during drain", "error", err)
					} else {
						logger.Warn("drain timeout expired, failed remaining builds", "count", failed)
					}
					goto shutdown
				}
			}
		shutdown:

			// Cancel the main context so any blocked Receive() calls
			// unblock and worker goroutines can exit.
			cancel()

			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer shutdownCancel()

			// GracefulStop doesn't accept a context, so enforce the
			// shutdown timeout manually and fall back to a hard Stop.
			grpcDone := make(chan struct{})
			go func() {
				grpcSrv.GracefulStop()
				close(grpcDone)
			}()
			select {
			case <-grpcDone:
			case <-shutdownCtx.Done():
				logger.Warn("gRPC graceful stop timed out, forcing stop")
				grpcSrv.Stop()
			}

			// shutdownCtx is shared: HTTP shutdown gets whatever time remains.
			svr.Shutdown(shutdownCtx)

		case sig := <-stop:
			logger.Info("received signal, shutting down immediately", "signal", sig)
			cancel()
			grpcSrv.Stop()
			svr.Close()

		case err := <-errs:
			logger.Error("component failed", "error", err)
			cancel()
			grpcSrv.Stop()
			svr.Close()
		}

		return nil
	},
}

func init() {
	serverCmd.Flags().StringP("config", "c", "", "Path to the config file")

	serverCmd.Flags().IntP("port", "p", 8080, "Port in which to start the server")
	serverCmd.Flags().String("jwt-secret", "", "Declares the Secret used to sign the JWT when user login")
	serverCmd.Flags().String("secret-key", "", "Master key used to encrypt stored secrets (env PIKOCI_SECRET_KEY). Optional: without it the secret store is unavailable. Losing it makes every stored secret unrecoverable")
	serverCmd.Flags().StringSlice("users", nil, "List of Users as 'USERNAME:HASH-PASSWORD' to create at startup or override default passwords. Use the 'user-password' command to generate hashes")
	serverCmd.Flags().String("db-system", mysql.Mem, "Which DB system to use (mem, sqlite, mysql, postgresql)")
	serverCmd.Flags().String("db-host", "", "Database Host")
	serverCmd.Flags().Int("db-port", 0, "Database Port")
	serverCmd.Flags().String("db-user", "", "Database User")
	serverCmd.Flags().String("db-password", "", "Database Password")
	serverCmd.Flags().String("db-name", "", "Database name, or for sqlite the path of the database file (default: pikoci/pikoci.db in the XDG data directory)")
	serverCmd.Flags().Bool("run-migrations", true, "Flag to know if migrations should be ran")
	serverCmd.Flags().Bool("run-worker", true, "Runs a worker with PikoCI server")
	serverCmd.Flags().Int("concurrency", 1, "Number of workers to start in one instance")
	serverCmd.Flags().String("drain-timeout", "10m", "Maximum time to wait for in-flight jobs to finish during graceful shutdown (SIGQUIT)")
	serverCmd.Flags().String("log-level", "info", "Sets the log level ('debug', 'info', 'warn', 'error')")
	serverCmd.Flags().String("external-url", "", "External URL for OAuth callbacks (e.g. https://ci.pikoci.com)")
	serverCmd.Flags().String("session-lifetime", "0", "Maximum session duration before re-login is required (e.g. 24h, 7d, 30d). 0 means sessions never expire")
	serverCmd.Flags().String("default-check-interval", scheduler.DefaultCheckInterval, "Check schedule for resources with no check_interval (cron syntax or '@every <duration>', e.g. '@every 6h')")
	serverCmd.Flags().Int("keep-versions", 0, "Number of versions each resource keeps; older versions no build, job or pin references are deleted when a new one is created. 0 keeps every version")
	serverCmd.Flags().String("team-canonical", mainTeamCanonical, "Team Canonical to scope the action")
	serverCmd.Flags().String("pipeline-config", "", "Path to the Pipeline config file")
	serverCmd.Flags().StringP("vars", "v", "", "Path to the Pipeline var file (JSON)")
	serverCmd.Flags().StringP("pipeline-name", "n", "", "Name of the Pipeline")

	// Bind all flags to viper
	serverViper.BindPFlags(serverCmd.Flags())

	// Env var support: JWT_SECRET, DB_SYSTEM, etc.
	serverViper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	serverViper.AutomaticEnv()

	// The master key is bound explicitly so it can be given the unambiguous
	// PIKOCI_SECRET_KEY name. AutomaticEnv alone would only match the bare
	// SECRET_KEY, which is generic enough to collide in a shared environment.
	serverViper.BindEnv("secret-key", "PIKOCI_SECRET_KEY", "SECRET_KEY")
}

func parseSlogLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func generateWorkerJWT(js []byte) string {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"is_from_worker": true,
	})
	tokenString, err := token.SignedString(js)
	if err != nil {
		panic(err)
	}
	return tokenString
}

// validateDefaultCheckInterval checks the --default-check-interval value. An
// empty one means the built-in default.
func validateDefaultCheckInterval(spec string) error {
	if spec == "" {
		return nil
	}
	if err := scheduler.ValidateCheckInterval(spec); err != nil {
		return fmt.Errorf("invalid --default-check-interval value %q: %w", spec, err)
	}
	return nil
}
