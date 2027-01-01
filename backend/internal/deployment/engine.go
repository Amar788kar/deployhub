package deployment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Amar788kar/deployhub/backend/internal/project"
)

// Config tunes the engine.
type Config struct {
	Workers         int           // size of the worker pool
	WorkDir         string        // parent of the temporary clone directories
	PublicHost      string        // host used in the URLs returned to users
	BindIP          string        // host interface the app ports are published on
	Network         string        // Docker network the app containers join
	ProbeViaNetwork bool          // probe apps by container name (API runs in Docker) instead of the host port
	CloneTimeout    time.Duration //
	BuildTimeout    time.Duration //
	HealthTimeout   time.Duration // how long a new container has to answer
	PollInterval    time.Duration // fallback polling of the queue
	MaxContextBytes int64         // maximum size of the build context
	AppMemoryBytes  int64
	AppNanoCPUs     int64
	AppPidsLimit    int64
	BuildLimits     BuildLimits
}

// DefaultConfig returns safe defaults.
func DefaultConfig() Config {
	return Config{
		Workers:         2,
		WorkDir:         filepath.Join(os.TempDir(), "deployhub"),
		PublicHost:      "localhost",
		BindIP:          "127.0.0.1",
		Network:         "deployhub-apps",
		CloneTimeout:    2 * time.Minute,
		BuildTimeout:    10 * time.Minute,
		HealthTimeout:   60 * time.Second,
		PollInterval:    5 * time.Second,
		MaxContextBytes: 500 << 20,
		AppMemoryBytes:  512 << 20,
		AppNanoCPUs:     1_000_000_000,
		AppPidsLimit:    256,
		BuildLimits:     BuildLimits{MemoryBytes: 2 << 30, CPUQuota: 200_000},
	}
}

// Engine runs deployments with a pool of workers.
type Engine struct {
	cfg      Config
	store    Store
	projects Projects
	docker   Docker
	git      Cloner
	prober   Prober
	hub      *Hub

	wake      chan struct{}
	wg        sync.WaitGroup
	now       func() time.Time
	probeWait time.Duration
}

// NewEngine assembles an engine. Call Start to run the workers.
func NewEngine(cfg Config, store Store, projects Projects, docker Docker, git Cloner, prober Prober) *Engine {
	if cfg.Workers < 1 {
		cfg.Workers = 1
	}
	return &Engine{
		cfg: cfg, store: store, projects: projects, docker: docker, git: git, prober: prober,
		hub: NewHub(), wake: make(chan struct{}, 1), now: time.Now, probeWait: time.Second,
	}
}

// Hub returns the log broadcaster.
func (e *Engine) Hub() *Hub { return e.hub }

// Start prepares Docker and the work directory, recovers interrupted
// deployments, then starts the workers. Workers stop when ctx is canceled.
func (e *Engine) Start(ctx context.Context) error {
	if err := e.docker.EnsureNetwork(ctx, e.cfg.Network); err != nil {
		return fmt.Errorf("docker network %s: %w", e.cfg.Network, err)
	}
	if err := os.MkdirAll(e.cfg.WorkDir, 0o700); err != nil {
		return err
	}
	e.cleanWorkDir()
	if err := e.Recover(ctx); err != nil {
		return fmt.Errorf("recover deployments: %w", err)
	}
	for i := 0; i < e.cfg.Workers; i++ {
		e.wg.Add(1)
		go e.worker(ctx, i)
	}
	slog.Info("deployment engine started", "workers", e.cfg.Workers)
	return nil
}

// Wait blocks until every worker has returned.
func (e *Engine) Wait() { e.wg.Wait() }

func (e *Engine) notify() {
	select {
	case e.wake <- struct{}{}:
	default:
	}
}

// Deploy queues a new deployment of a project.
func (e *Engine) Deploy(ctx context.Context, projectID int64) (Deployment, error) {
	if _, err := e.projects.Get(ctx, projectID); err != nil {
		return Deployment{}, err
	}
	d, err := e.store.Create(ctx, Deployment{ProjectID: projectID, Status: StatusQueued})
	if err != nil {
		return Deployment{}, err
	}
	e.log(ctx, d.ID, StreamSystem, "deployment queued")
	e.notify()
	return d, nil
}

// Rollback queues a deployment that restarts the image of target.
func (e *Engine) Rollback(ctx context.Context, targetID int64) (Deployment, error) {
	t, err := e.store.Get(ctx, targetID)
	if err != nil {
		return Deployment{}, err
	}
	if t.Status == StatusRunning {
		return Deployment{}, ErrAlreadyRunning
	}
	if t.Status != StatusStopped || t.ImageTag == nil || t.StartedAt == nil {
		return Deployment{}, ErrNotRollbackable
	}
	ok, err := e.docker.ImageExists(ctx, *t.ImageTag)
	if err != nil {
		return Deployment{}, err
	}
	if !ok {
		return Deployment{}, ErrNotRollbackable
	}
	d, err := e.store.Create(ctx, Deployment{
		ProjectID: t.ProjectID, Status: StatusQueued, RollbackOf: &t.ID,
		ImageTag: t.ImageTag, CommitSHA: t.CommitSHA,
	})
	if err != nil {
		return Deployment{}, err
	}
	e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("rollback to deployment #%d queued (image %s)", t.ID, *t.ImageTag))
	e.notify()
	return d, nil
}

// StopProject removes every container of a project. It refuses while a
// deployment of the project is queued or building.
func (e *Engine) StopProject(ctx context.Context, projectID int64) error {
	active, err := e.store.ListByStatus(ctx, StatusQueued, StatusBuilding)
	if err != nil {
		return err
	}
	for _, d := range active {
		if d.ProjectID == projectID {
			return fmt.Errorf("%w: wait for deployment #%d to finish", project.ErrConflict, d.ID)
		}
	}
	cs, err := e.docker.ListManaged(ctx)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if c.ProjectID == projectID {
			if err := e.docker.Remove(ctx, c.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *Engine) worker(ctx context.Context, n int) {
	defer e.wg.Done()
	ticker := time.NewTicker(e.cfg.PollInterval)
	defer ticker.Stop()
	for {
		for ctx.Err() == nil {
			d, ok, err := e.store.ClaimNext(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Error("claim deployment", "worker", n, "err", err)
				}
				break
			}
			if !ok {
				break
			}
			e.process(ctx, d)
		}
		select {
		case <-ctx.Done():
			return
		case <-e.wake:
		case <-ticker.C:
		}
	}
}

// process runs one claimed (building) deployment to running or failed.
func (e *Engine) process(ctx context.Context, d Deployment) {
	e.log(ctx, d.ID, StreamSystem, "deployment started")
	e.hub.Publish(d.ID, Event{Type: EventStatus, Status: d.Status, Deployment: snapshot(&d)})

	if err := e.run(ctx, &d); err != nil {
		if ctx.Err() != nil {
			err = fmt.Errorf("interrupted: the API is shutting down")
		}
		e.fail(ctx, &d, err)
	}
}

func (e *Engine) run(ctx context.Context, d *Deployment) error {
	p, err := e.projects.Get(ctx, d.ProjectID)
	if err != nil {
		return fmt.Errorf("load project: %w", err)
	}

	if d.RollbackOf != nil {
		e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("rollback: reusing image %s, no clone and no build", *d.ImageTag))
		ok, err := e.docker.ImageExists(ctx, *d.ImageTag)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("image %s no longer exists", *d.ImageTag)
		}
	} else if err := e.cloneAndBuild(ctx, d, p); err != nil {
		return err
	}

	prev, err := e.store.Running(ctx, p.ID)
	if err != nil {
		return err
	}

	name := fmt.Sprintf("deployhub-%s-%d", p.Name, d.ID)
	e.log(ctx, d.ID, StreamSystem, "starting container "+name)
	res, err := e.docker.Run(ctx, RunSpec{
		Name:          name,
		Image:         *d.ImageTag,
		ContainerPort: p.ContainerPort,
		BindIP:        e.cfg.BindIP,
		Network:       e.cfg.Network,
		MemoryBytes:   e.cfg.AppMemoryBytes,
		NanoCPUs:      e.cfg.AppNanoCPUs,
		PidsLimit:     e.cfg.AppPidsLimit,
		Labels: map[string]string{
			LabelManaged:    "true",
			LabelProject:    strconv.FormatInt(p.ID, 10),
			LabelDeployment: strconv.FormatInt(d.ID, 10),
		},
	})
	if err != nil {
		return fmt.Errorf("start container: %w", err)
	}
	d.ContainerID, d.ContainerName, d.HostPort = &res.ID, &name, &res.HostPort
	d.URL = ptr(fmt.Sprintf("http://%s:%d", e.cfg.PublicHost, res.HostPort))
	if err := e.store.Update(ctx, *d, StatusBuilding); err != nil {
		e.removeContainer(ctx, d.ID, res.ID)
		return err
	}

	probeURL := fmt.Sprintf("http://127.0.0.1:%d/", res.HostPort)
	if e.cfg.ProbeViaNetwork {
		probeURL = fmt.Sprintf("http://%s:%d/", name, p.ContainerPort)
	}
	e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("waiting up to %s for the app to answer on port %d", e.cfg.HealthTimeout, p.ContainerPort))
	if err := e.waitHealthy(ctx, res.ID, probeURL); err != nil {
		e.removeContainer(ctx, d.ID, res.ID)
		if prev != nil {
			e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("previous deployment #%d keeps running", prev.ID))
		}
		return err
	}

	now := e.now()
	d.Status, d.FinishedAt, d.Error = StatusRunning, &now, nil
	if err := e.store.Promote(context.WithoutCancel(ctx), *d, prev); err != nil {
		e.removeContainer(ctx, d.ID, res.ID)
		d.Status = StatusBuilding
		return fmt.Errorf("promote deployment: %w", err)
	}
	if prev != nil && prev.ContainerID != nil {
		e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("stopping previous deployment #%d", prev.ID))
		e.removeContainer(ctx, d.ID, *prev.ContainerID)
		e.hub.Publish(prev.ID, Event{Type: EventStatus, Status: StatusStopped, Final: true})
	}
	e.log(ctx, d.ID, StreamSystem, "deployment running at "+*d.URL)
	e.hub.Publish(d.ID, Event{Type: EventStatus, Status: StatusRunning, Deployment: snapshot(d), Final: true})
	return nil
}

func (e *Engine) cloneAndBuild(ctx context.Context, d *Deployment, p project.Project) error {
	// The project was validated on write; check again since this is where it matters.
	if err := project.ValidateRepoURL(p.RepoURL); err != nil {
		return fmt.Errorf("repo_url: %w", err)
	}
	if err := project.ValidateBranch(p.Branch); err != nil {
		return fmt.Errorf("branch: %w", err)
	}

	dir, err := os.MkdirTemp(e.cfg.WorkDir, "deploy-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("remove clone dir", "dir", dir, "err", err)
		}
	}()

	e.log(ctx, d.ID, StreamSystem, fmt.Sprintf("cloning %s (branch %s)", p.RepoURL, p.Branch))
	cloneCtx, cancel := context.WithTimeout(ctx, e.cfg.CloneTimeout)
	sha, err := e.git.Clone(cloneCtx, p.RepoURL, p.Branch, dir)
	timedOut := errors.Is(cloneCtx.Err(), context.DeadlineExceeded)
	cancel()
	if err != nil {
		if timedOut {
			return fmt.Errorf("clone timed out after %s", e.cfg.CloneTimeout)
		}
		return fmt.Errorf("clone: %w", err)
	}
	short := sha
	if len(short) > 12 {
		short = short[:12]
	}
	tag := fmt.Sprintf("deployhub/%s:%d-%s", p.Name, d.ID, short)
	d.CommitSHA, d.ImageTag = &sha, &tag
	if err := e.store.Update(ctx, *d, StatusBuilding); err != nil {
		return err
	}
	e.log(ctx, d.ID, StreamSystem, "commit "+sha)

	if fi, err := os.Lstat(filepath.Join(dir, "Dockerfile")); err != nil || !fi.Mode().IsRegular() {
		return errors.New("no Dockerfile at the root of the repository")
	}

	e.log(ctx, d.ID, StreamSystem, "building image "+tag)
	buildCtx, cancel := context.WithTimeout(ctx, e.cfg.BuildTimeout)
	defer cancel()
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(WriteContextTar(pw, dir, e.cfg.MaxContextBytes)) }()
	err = e.docker.Build(buildCtx, pr, tag, e.cfg.BuildLimits, func(line string) {
		e.log(ctx, d.ID, StreamBuild, line)
	})
	_ = pr.CloseWithError(errors.New("build finished"))
	if err != nil {
		if errors.Is(buildCtx.Err(), context.DeadlineExceeded) {
			return fmt.Errorf("build timed out after %s", e.cfg.BuildTimeout)
		}
		return fmt.Errorf("build: %w", err)
	}
	e.log(ctx, d.ID, StreamSystem, "image built")
	return nil
}

func (e *Engine) waitHealthy(ctx context.Context, containerID, url string) error {
	ctx, cancel := context.WithTimeout(ctx, e.cfg.HealthTimeout)
	defer cancel()
	var lastErr error
	for {
		st, err := e.docker.State(ctx, containerID)
		if err == nil && (!st.Exists || !st.Running) {
			return fmt.Errorf("container stopped before answering (exit code %d)", st.ExitCode)
		}
		if err == nil {
			if lastErr = e.prober.Probe(ctx, url); lastErr == nil {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			if lastErr == nil {
				lastErr = ctx.Err()
			}
			return fmt.Errorf("app did not answer within %s: %w", e.cfg.HealthTimeout, lastErr)
		case <-time.After(e.probeWait):
		}
	}
}

func (e *Engine) removeContainer(ctx context.Context, deploymentID int64, containerID string) {
	if err := e.docker.Remove(context.WithoutCancel(ctx), containerID); err != nil {
		e.log(ctx, deploymentID, StreamSystem, "could not remove container: "+err.Error())
	}
}

func (e *Engine) fail(ctx context.Context, d *Deployment, cause error) {
	ctx = context.WithoutCancel(ctx)
	from := d.Status
	now := e.now()
	d.Status, d.FinishedAt, d.Error = StatusFailed, &now, ptr(cause.Error())
	if err := e.store.Update(ctx, *d, from); err != nil {
		slog.Error("mark deployment failed", "deployment", d.ID, "err", err)
	}
	e.log(ctx, d.ID, StreamSystem, "deployment failed: "+cause.Error())
	e.hub.Publish(d.ID, Event{Type: EventStatus, Status: StatusFailed, Deployment: snapshot(d), Final: true})
}

// Recover fixes the state left by a crash or restart:
//   - building deployments were cut in the middle: they become failed;
//   - queued deployments stay queued and are resumed by the workers;
//   - running deployments whose container vanished become failed, and the
//     host port is refreshed for the others;
//   - managed containers that no running deployment owns are removed.
func (e *Engine) Recover(ctx context.Context) error {
	building, err := e.store.ListByStatus(ctx, StatusBuilding)
	if err != nil {
		return err
	}
	for _, d := range building {
		if d.ContainerID != nil {
			e.removeContainer(ctx, d.ID, *d.ContainerID)
		}
		e.fail(ctx, &d, errors.New("interrupted: the API restarted during the deployment"))
	}

	running, err := e.store.ListByStatus(ctx, StatusRunning)
	if err != nil {
		return err
	}
	owned := map[string]bool{}
	for _, d := range running {
		if d.ContainerID == nil {
			e.fail(ctx, &d, errors.New("running deployment without a container"))
			continue
		}
		st, err := e.docker.State(ctx, *d.ContainerID)
		if err != nil {
			return err
		}
		if !st.Exists {
			e.fail(ctx, &d, errors.New("container no longer exists"))
			continue
		}
		owned[*d.ContainerID] = true
		if st.HostPort != 0 && (d.HostPort == nil || *d.HostPort != st.HostPort) {
			d.HostPort = &st.HostPort
			d.URL = ptr(fmt.Sprintf("http://%s:%d", e.cfg.PublicHost, st.HostPort))
			if err := e.store.Update(ctx, d, StatusRunning); err != nil {
				return err
			}
		}
	}

	cs, err := e.docker.ListManaged(ctx)
	if err != nil {
		return err
	}
	for _, c := range cs {
		if !owned[c.ID] {
			slog.Info("removing orphan container", "container", c.ID, "deployment", c.DeploymentID)
			if err := e.docker.Remove(ctx, c.ID); err != nil {
				return err
			}
		}
	}

	queued, err := e.store.ListByStatus(ctx, StatusQueued)
	if err != nil {
		return err
	}
	for _, d := range queued {
		e.log(ctx, d.ID, StreamSystem, "API restarted: deployment resumes from the queue")
	}
	if len(building)+len(queued) > 0 {
		slog.Info("deployments recovered", "failed", len(building), "resumed", len(queued))
	}
	return nil
}

// cleanWorkDir deletes clone directories left by a crash. Only entries with
// the "deploy-" prefix inside WorkDir are touched.
func (e *Engine) cleanWorkDir() {
	entries, err := os.ReadDir(e.cfg.WorkDir)
	if err != nil {
		return
	}
	for _, en := range entries {
		if en.IsDir() && strings.HasPrefix(en.Name(), "deploy-") {
			_ = os.RemoveAll(filepath.Join(e.cfg.WorkDir, en.Name()))
		}
	}
}

// maxLogLine caps one stored log line.
const maxLogLine = 4096

// log stores and broadcasts one or more lines. It never fails the deployment.
func (e *Engine) log(ctx context.Context, deploymentID int64, stream, text string) {
	if deploymentID == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", ""), "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			continue
		}
		if len(line) > maxLogLine {
			line = line[:maxLogLine] + " [truncated]"
		}
		l, err := e.store.AppendLog(ctx, Log{DeploymentID: deploymentID, Stream: stream, Line: line})
		if err != nil {
			slog.Error("store deployment log", "deployment", deploymentID, "err", err)
			continue
		}
		e.hub.Publish(deploymentID, Event{Type: EventLog, Log: &l})
	}
}

// snapshot copies d so subscribers never share memory with the worker.
func snapshot(d *Deployment) *Deployment {
	c := *d
	return &c
}
