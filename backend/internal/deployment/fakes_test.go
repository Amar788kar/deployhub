package deployment

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/Amar788kar/deployhub/backend/internal/project"
)

// memStore mimics PGStore, including its unique constraints.
type memStore struct {
	mu      sync.Mutex
	deps    map[int64]Deployment
	logs    []Log
	nextID  int64
	nextLog int64
}

func newMemStore() *memStore { return &memStore{deps: map[int64]Deployment{}} }

func (m *memStore) Create(_ context.Context, d Deployment) (Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, o := range m.deps {
		if o.ProjectID == d.ProjectID && (o.Status == StatusQueued || o.Status == StatusBuilding) {
			return Deployment{}, ErrActiveDeployment
		}
	}
	m.nextID++
	d.ID, d.Status, d.CreatedAt = m.nextID, StatusQueued, time.Now()
	m.deps[d.ID] = d
	return d, nil
}

func (m *memStore) Get(_ context.Context, id int64) (Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.deps[id]
	if !ok {
		return Deployment{}, ErrNotFound
	}
	return d, nil
}

func (m *memStore) sorted(keep func(Deployment) bool) []Deployment {
	out := []Deployment{}
	for _, d := range m.deps {
		if keep(d) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m *memStore) ListByProject(_ context.Context, pid int64, limit int) ([]Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := m.sorted(func(d Deployment) bool { return d.ProjectID == pid })
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (m *memStore) ListByStatus(_ context.Context, sts ...Status) ([]Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.sorted(func(d Deployment) bool {
		for _, s := range sts {
			if d.Status == s {
				return true
			}
		}
		return false
	}), nil
}

func (m *memStore) ClaimNext(context.Context) (Deployment, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	q := m.sorted(func(d Deployment) bool { return d.Status == StatusQueued })
	if len(q) == 0 {
		return Deployment{}, false, nil
	}
	d := q[0]
	now := time.Now()
	d.Status, d.StartedAt = StatusBuilding, &now
	m.deps[d.ID] = d
	return d, true, nil
}

func (m *memStore) Update(_ context.Context, d Deployment, from Status) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cur, ok := m.deps[d.ID]
	if !ok || cur.Status != from || (d.Status != from && !CanTransition(from, d.Status)) {
		return ErrInvalidTransition
	}
	d.CreatedAt, d.StartedAt, d.RollbackOf, d.ProjectID = cur.CreatedAt, cur.StartedAt, cur.RollbackOf, cur.ProjectID
	m.deps[d.ID] = d
	return nil
}

func (m *memStore) Promote(_ context.Context, next Deployment, prev *Deployment) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if prev != nil {
		p, ok := m.deps[prev.ID]
		if !ok || p.Status != StatusRunning {
			return ErrInvalidTransition
		}
		p.Status = StatusStopped
		m.deps[p.ID] = p
	}
	cur, ok := m.deps[next.ID]
	if !ok || cur.Status != StatusBuilding {
		return ErrInvalidTransition
	}
	next.Status, next.CreatedAt, next.StartedAt, next.RollbackOf = StatusRunning, cur.CreatedAt, cur.StartedAt, cur.RollbackOf
	m.deps[next.ID] = next
	return nil
}

func (m *memStore) Running(_ context.Context, pid int64) (*Deployment, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, d := range m.deps {
		if d.ProjectID == pid && d.Status == StatusRunning {
			return &d, nil
		}
	}
	return nil, nil
}

func (m *memStore) AppendLog(_ context.Context, l Log) (Log, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nextLog++
	l.ID, l.CreatedAt = m.nextLog, time.Now()
	m.logs = append(m.logs, l)
	return l, nil
}

func (m *memStore) ListLogs(_ context.Context, id, after int64, limit int) ([]Log, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Log{}
	for _, l := range m.logs {
		if l.DeploymentID == id && l.ID > after && len(out) < limit {
			out = append(out, l)
		}
	}
	return out, nil
}

// status reads a deployment status without failing the test on error.
func (m *memStore) status(id int64) Status {
	d, _ := m.Get(context.Background(), id)
	return d.Status
}

func (m *memStore) set(d Deployment) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if d.ID > m.nextID {
		m.nextID = d.ID
	}
	m.deps[d.ID] = d
}

type fakeProjects map[int64]project.Project

func (f fakeProjects) Get(_ context.Context, id int64) (project.Project, error) {
	p, ok := f[id]
	if !ok {
		return project.Project{}, project.ErrNotFound
	}
	return p, nil
}

type fakeContainer struct {
	spec    RunSpec
	running bool
}

// fakeDocker keeps images and containers in memory.
type fakeDocker struct {
	mu         sync.Mutex
	images     map[string]bool
	containers map[string]*fakeContainer
	nextID     int
	nextPort   int
	buildErr   error
	runErr     error
	exitOnRun  bool // the container stops right after start
	builds     []string
	removed    []string
}

func newFakeDocker() *fakeDocker {
	return &fakeDocker{images: map[string]bool{}, containers: map[string]*fakeContainer{}, nextPort: 32000}
}

func (f *fakeDocker) EnsureNetwork(context.Context, string) error { return nil }

func (f *fakeDocker) Build(ctx context.Context, r io.Reader, tag string, _ BuildLimits, logLine func(string)) error {
	if _, err := io.Copy(io.Discard, r); err != nil {
		return err
	}
	f.mu.Lock()
	f.builds = append(f.builds, tag)
	err := f.buildErr
	f.mu.Unlock()
	logLine("Step 1/1 : FROM scratch\n")
	if err != nil {
		return err
	}
	f.mu.Lock()
	f.images[tag] = true
	f.mu.Unlock()
	return ctx.Err()
}

func (f *fakeDocker) ImageExists(_ context.Context, tag string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.images[tag], nil
}

func (f *fakeDocker) Run(_ context.Context, s RunSpec) (RunResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.runErr != nil {
		return RunResult{}, f.runErr
	}
	if !f.images[s.Image] {
		return RunResult{}, fmt.Errorf("no such image %s", s.Image)
	}
	f.nextID++
	f.nextPort++
	id := "c" + strconv.Itoa(f.nextID)
	f.containers[id] = &fakeContainer{spec: s, running: !f.exitOnRun}
	return RunResult{ID: id, HostPort: f.nextPort}, nil
}

func (f *fakeDocker) State(_ context.Context, id string) (ContainerState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.containers[id]
	if !ok {
		return ContainerState{}, nil
	}
	return ContainerState{Exists: true, Running: c.running, ExitCode: map[bool]int{true: 0, false: 1}[c.running]}, nil
}

func (f *fakeDocker) Remove(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.containers, id)
	f.removed = append(f.removed, id)
	return nil
}

func (f *fakeDocker) ListManaged(context.Context) ([]ManagedContainer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []ManagedContainer
	for id, c := range f.containers {
		dep, _ := strconv.ParseInt(c.spec.Labels[LabelDeployment], 10, 64)
		proj, _ := strconv.ParseInt(c.spec.Labels[LabelProject], 10, 64)
		out = append(out, ManagedContainer{ID: id, DeploymentID: dep, ProjectID: proj, Running: c.running})
	}
	return out, nil
}

func (f *fakeDocker) running() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for id, c := range f.containers {
		if c.running {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// fakeGit writes a Dockerfile and returns a fake SHA per clone.
type fakeGit struct {
	mu           sync.Mutex
	calls        int
	err          error
	noDockerfile bool
	branches     []string
}

func (g *fakeGit) Clone(_ context.Context, _, branch, dir string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	g.branches = append(g.branches, branch)
	if g.err != nil {
		return "", g.err
	}
	if !g.noDockerfile {
		if err := os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM scratch\n"), 0o600); err != nil {
			return "", err
		}
	}
	return fmt.Sprintf("%040d", g.calls), nil
}

func (g *fakeGit) count() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

type fakeProber struct {
	mu   sync.Mutex
	fail bool
	urls []string
}

func (p *fakeProber) Probe(_ context.Context, url string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.urls = append(p.urls, url)
	if p.fail {
		return errors.New("connection refused")
	}
	return nil
}
