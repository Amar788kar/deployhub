// Command api runs the DeployHub HTTP API and its deployment engine.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Amar788kar/deployhub/backend/internal/auth"
	"github.com/Amar788kar/deployhub/backend/internal/config"
	"github.com/Amar788kar/deployhub/backend/internal/database"
	"github.com/Amar788kar/deployhub/backend/internal/deployment"
	"github.com/Amar788kar/deployhub/backend/internal/httpx"
	"github.com/Amar788kar/deployhub/backend/internal/project"
)

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	setupLogger(cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.Migrate(ctx, pool); err != nil {
		return err
	}

	authSvc, err := auth.NewService(auth.NewPGStore(pool), cfg.JWTSecret, cfg.JWTTTL, 0)
	if err != nil {
		return err
	}
	if cfg.AdminEmail != "" {
		created, err := authSvc.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword)
		if err != nil {
			return err
		}
		slog.Info("admin account ready", "email", cfg.AdminEmail, "created", created)
	}

	docker, err := deployment.NewDockerSDK(ctx)
	if err != nil {
		return err
	}
	defer docker.Close()

	projects := project.NewPGStore(pool)
	deployments := deployment.NewPGStore(pool)
	engine := deployment.NewEngine(engineConfig(cfg.Engine), deployments, projects,
		docker, deployment.GitCloner{}, deployment.NewHTTPProber())

	engineCtx, stopEngine := context.WithCancel(context.Background())
	defer stopEngine()
	if err := engine.Start(engineCtx); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           newRouter(pool, authSvc, projects, deployments, engine, cfg.AllowedOrigins),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		slog.Info("shutting down")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = srv.Shutdown(shutdownCtx)
	// In-flight deployments are marked failed; queued ones resume at the next start.
	stopEngine()
	engine.Wait()
	return err
}

func engineConfig(c config.Engine) deployment.Config {
	d := deployment.DefaultConfig()
	d.Workers = c.Workers
	d.WorkDir = c.WorkDir
	d.PublicHost = c.PublicHost
	d.BindIP = c.BindIP
	d.Network = c.Network
	d.ProbeViaNetwork = c.ProbeViaNetwork
	d.CloneTimeout = c.CloneTimeout
	d.BuildTimeout = c.BuildTimeout
	d.HealthTimeout = c.HealthTimeout
	d.MaxContextBytes = c.MaxContextMB << 20
	d.AppMemoryBytes = c.AppMemoryMB << 20
	d.AppNanoCPUs = int64(c.AppCPUs * 1e9)
	d.AppPidsLimit = c.AppPidsLimit
	d.BuildLimits = deployment.BuildLimits{MemoryBytes: c.BuildMemoryMB << 20, CPUQuota: int64(c.BuildCPUs * 100_000)}
	return d
}

func newRouter(pool *pgxpool.Pool, authSvc *auth.Service, projects *project.PGStore,
	deployments *deployment.PGStore, engine *deployment.Engine, origins []string) http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID, middleware.RealIP, httpx.Logger, httpx.Recoverer)
	r.NotFound(httpx.NotFound)
	r.MethodNotAllowed(httpx.MethodNotAllowed)

	r.Get("/healthz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "database": "down"})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "database": "up"})
	})

	r.Post("/auth/login", authSvc.LoginHandler)

	depHandler := deployment.NewHandler(engine, deployments, origins)
	projHandler := project.NewHandler(projects).
		BeforeDelete(engine.StopProject).
		With(depHandler.ProjectRoutes)

	r.Group(func(r chi.Router) {
		r.Use(authSvc.Middleware)
		r.Mount("/projects", projHandler.Routes())
		r.Mount("/deployments", depHandler.Routes())
	})
	// Browsers cannot set headers on a WebSocket: the token may come in the query.
	r.With(auth.QueryToken, authSvc.Middleware).Get("/deployments/{id}/logs/ws", depHandler.LogsWebSocket)
	return r
}

func setupLogger(level string) {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(level)); err != nil {
		lvl = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lvl})))
}
