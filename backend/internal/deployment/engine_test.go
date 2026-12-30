package deployment

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Amar788kar/deployhub/backend/internal/project"
)

type env struct {
	e      *Engine
	store  *memStore
	docker *fakeDocker
	git    *fakeGit
	prober *fakeProber
}

func newEnv(t *testing.T) *env {
	t.Helper()
	cfg := DefaultConfig()
	cfg.WorkDir = t.TempDir()
	cfg.HealthTimeout = 200 * time.Millisecond
	cfg.PollInterval = 10 * time.Millisecond
	cfg.PublicHost = "apps.local"
	projects := fakeProjects{
		1: {ID: 1, Name: "demo", RepoURL: "https://github.com/o/demo", Branch: "develop", ContainerPort: 3000},
		2: {ID: 2, Name: "other", RepoURL: "https://github.com/o/other", Branch: "main", ContainerPort: 80},
	}
	en := &env{store: newMemStore(), docker: newFakeDocker(), git: &fakeGit{}, prober: &fakeProber{}}
	en.e = NewEngine(cfg, en.store, projects, en.docker, en.git, en.prober)
	en.e.probeWait = 10 * time.Millisecond
	return en
}

// deploy queues a deployment of project 1 and processes it synchronously.
func (en *env) deploy(t *testing.T) Deployment {
	t.Helper()
	d, err := en.e.Deploy(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	en.drain(t)
	got, _ := en.store.Get(context.Background(), d.ID)
	return got
}

func (en *env) drain(t *testing.T) {
	t.Helper()
	for {
		d, ok, err := en.store.ClaimNext(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			return
		}
		en.e.process(context.Background(), d)
	}
}

func (en *env) logText(id int64) string {
	logs, _ := en.store.ListLogs(context.Background(), id, 0, 10000)
	var b strings.Builder
	for _, l := range logs {
		b.WriteString(l.Line + "\n")
	}
	return b.String()
}

func TestCanTransition(t *testing.T) {
	allowed := map[[2]Status]bool{
		{StatusQueued, StatusBuilding}:  true,
		{StatusQueued, StatusFailed}:    true,
		{StatusBuilding, StatusRunning}: true,
		{StatusBuilding, StatusFailed}:  true,
		{StatusRunning, StatusStopped}:  true,
		{StatusRunning, StatusFailed}:   true,
	}
	all := []Status{StatusQueued, StatusBuilding, StatusRunning, StatusFailed, StatusStopped}
	for _, from := range all {
		for _, to := range all {
			if got := CanTransition(from, to); got != allowed[[2]Status{from, to}] {
				t.Errorf("CanTransition(%s, %s) = %v", from, to, got)
			}
		}
	}
}

func TestDeploySuccess(t *testing.T) {
	en := newEnv(t)
	d := en.deploy(t)

	if d.Status != StatusRunning {
		t.Fatalf("status = %s, error = %v", d.Status, deref(d.Error))
	}
	if d.CommitSHA == nil || len(*d.CommitSHA) != 40 {
		t.Fatalf("commit sha = %v", d.CommitSHA)
	}
	if want := "deployhub/demo:1-000000000000"; d.ImageTag == nil || *d.ImageTag != want {
		t.Fatalf("image tag = %v, want %s", deref(d.ImageTag), want)
	}
	if d.URL == nil || !strings.HasPrefix(*d.URL, "http://apps.local:") || d.HostPort == nil {
		t.Fatalf("url = %v", deref(d.URL))
	}
	if d.StartedAt == nil || d.FinishedAt == nil {
		t.Fatal("timestamps not set")
	}
	if en.git.branches[0] != "develop" {
		t.Fatalf("cloned branch %v", en.git.branches)
	}
	if len(en.docker.running()) != 1 {
		t.Fatalf("running containers: %v", en.docker.running())
	}
	spec := en.docker.containers[en.docker.running()[0]].spec
	if spec.MemoryBytes == 0 || spec.NanoCPUs == 0 || spec.PidsLimit == 0 || spec.BindIP != "127.0.0.1" {
		t.Fatalf("limits not applied: %+v", spec)
	}
	logs := en.logText(d.ID)
	for _, want := range []string{"deployment queued", "cloning https://github.com/o/demo", "Step 1/1", "image built", "running at http://apps.local"} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs miss %q:\n%s", want, logs)
		}
	}
	if entries, _ := os.ReadDir(en.e.cfg.WorkDir); len(entries) != 0 {
		t.Fatalf("temporary directory not cleaned: %v", entries)
	}
}

func TestNewDeploymentReplacesPrevious(t *testing.T) {
	en := newEnv(t)
	first := en.deploy(t)
	second := en.deploy(t)

	if second.Status != StatusRunning || en.store.status(first.ID) != StatusStopped {
		t.Fatalf("statuses: first %s, second %s", en.store.status(first.ID), second.Status)
	}
	if running := en.docker.running(); len(running) != 1 || running[0] != *second.ContainerID {
		t.Fatalf("running containers %v, want only %s", running, *second.ContainerID)
	}
}

func TestFailuresKeepPreviousRunning(t *testing.T) {
	cases := map[string]func(en *env){
		"clone fails":       func(en *env) { en.git.err = errors.New("repository not found") },
		"no Dockerfile":     func(en *env) { en.git.noDockerfile = true },
		"build fails":       func(en *env) { en.docker.buildErr = errors.New("npm ERR! missing script") },
		"container crashes": func(en *env) { en.docker.exitOnRun = true },
		"app never answers": func(en *env) { en.prober.fail = true },
		"run fails":         func(en *env) { en.docker.runErr = errors.New("port is already allocated") },
	}
	for name, breakIt := range cases {
		t.Run(name, func(t *testing.T) {
			en := newEnv(t)
			good := en.deploy(t)
			breakIt(en)
			bad := en.deploy(t)

			if bad.Status != StatusFailed || bad.Error == nil || bad.FinishedAt == nil {
				t.Fatalf("bad deployment: status %s, error %v", bad.Status, deref(bad.Error))
			}
			if got := en.store.status(good.ID); got != StatusRunning {
				t.Fatalf("previous deployment is %s, want running", got)
			}
			if running := en.docker.running(); len(running) != 1 || running[0] != *good.ContainerID {
				t.Fatalf("running containers %v, want only %s", running, *good.ContainerID)
			}
			if _, leftover := en.docker.containers["c2"]; leftover {
				t.Fatal("failed container was not removed")
			}
			if !strings.Contains(en.logText(bad.ID), "deployment failed") {
				t.Fatal("failure not logged")
			}
		})
	}
}

func TestOneActiveDeploymentPerProject(t *testing.T) {
	en := newEnv(t)
	ctx := context.Background()
	if _, err := en.e.Deploy(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := en.e.Deploy(ctx, 1); !errors.Is(err, ErrActiveDeployment) {
		t.Fatalf("second deploy: %v, want ErrActiveDeployment", err)
	}
	if _, err := en.e.Deploy(ctx, 2); err != nil {
		t.Fatalf("other project blocked: %v", err)
	}
	if _, err := en.e.Deploy(ctx, 99); !errors.Is(err, project.ErrNotFound) {
		t.Fatalf("unknown project: %v", err)
	}
}

func TestRollback(t *testing.T) {
	en := newEnv(t)
	ctx := context.Background()
	v1 := en.deploy(t)
	v2 := en.deploy(t)
	clones := en.git.count()

	rb, err := en.e.Rollback(ctx, v1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rb.Status != StatusQueued || rb.RollbackOf == nil || *rb.RollbackOf != v1.ID || *rb.ImageTag != *v1.ImageTag {
		t.Fatalf("rollback deployment %+v", rb)
	}
	en.drain(t)
	rb, _ = en.store.Get(ctx, rb.ID)

	if rb.Status != StatusRunning {
		t.Fatalf("rollback status %s: %v", rb.Status, deref(rb.Error))
	}
	if en.git.count() != clones || len(en.docker.builds) != 2 {
		t.Fatal("rollback cloned or built again")
	}
	if en.store.status(v2.ID) != StatusStopped {
		t.Fatalf("v2 is %s, want stopped", en.store.status(v2.ID))
	}
	spec := en.docker.containers[*rb.ContainerID].spec
	if spec.Image != *v1.ImageTag {
		t.Fatalf("rollback runs %s, want %s", spec.Image, *v1.ImageTag)
	}
	if !strings.Contains(en.logText(rb.ID), "no clone and no build") {
		t.Fatal("rollback not logged")
	}

	// v2 can now be rolled back to as well.
	if _, err := en.e.Rollback(ctx, v2.ID); err != nil {
		t.Fatalf("rollback to v2: %v", err)
	}
}

func TestRollbackRejected(t *testing.T) {
	en := newEnv(t)
	ctx := context.Background()
	v1 := en.deploy(t)

	if _, err := en.e.Rollback(ctx, v1.ID); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("rollback to running: %v", err)
	}

	en.docker.buildErr = errors.New("boom")
	failed := en.deploy(t)
	if _, err := en.e.Rollback(ctx, failed.ID); !errors.Is(err, ErrNotRollbackable) {
		t.Fatalf("rollback to failed: %v", err)
	}
	en.docker.buildErr = nil

	en.deploy(t) // v1 becomes stopped
	delete(en.docker.images, *v1.ImageTag)
	if _, err := en.e.Rollback(ctx, v1.ID); !errors.Is(err, ErrNotRollbackable) {
		t.Fatalf("rollback to deleted image: %v", err)
	}
	if _, err := en.e.Rollback(ctx, 999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rollback to unknown: %v", err)
	}
}

func TestRecover(t *testing.T) {
	en := newEnv(t)
	ctx := context.Background()
	alive := en.deploy(t) // running, container exists

	now := time.Now()
	sha, img := "abc", "deployhub/other:9-abc"
	en.store.set(Deployment{ID: 10, ProjectID: 2, Status: StatusRunning, ContainerID: ptr("vanished"),
		ImageTag: &img, CommitSHA: &sha, StartedAt: &now})
	en.store.set(Deployment{ID: 11, ProjectID: 2, Status: StatusBuilding, ContainerID: ptr("half-started"), StartedAt: &now})
	en.store.set(Deployment{ID: 12, ProjectID: 3, Status: StatusQueued})
	en.docker.containers["half-started"] = &fakeContainer{running: true, spec: RunSpec{Labels: map[string]string{LabelDeployment: "11"}}}
	en.docker.containers["orphan"] = &fakeContainer{running: true, spec: RunSpec{Labels: map[string]string{LabelDeployment: "5"}}}
	if err := os.MkdirAll(filepath.Join(en.e.cfg.WorkDir, "deploy-stale"), 0o700); err != nil {
		t.Fatal(err)
	}
	keep := filepath.Join(en.e.cfg.WorkDir, "not-ours")
	if err := os.MkdirAll(keep, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := en.e.Start(cancelledCtx()); err != nil {
		t.Fatal(err)
	}
	en.e.Wait()

	checks := map[int64]Status{alive.ID: StatusRunning, 10: StatusFailed, 11: StatusFailed, 12: StatusQueued}
	for id, want := range checks {
		if got := en.store.status(id); got != want {
			t.Errorf("deployment %d: %s, want %s", id, got, want)
		}
	}
	d11, _ := en.store.Get(ctx, 11)
	if d11.Error == nil || !strings.Contains(*d11.Error, "API restarted") {
		t.Errorf("error = %q", deref(d11.Error))
	}
	got := en.docker.running()
	if len(got) != 1 || got[0] != *alive.ContainerID {
		t.Errorf("containers left: %v, want only %s", got, *alive.ContainerID)
	}
	if _, err := os.Stat(filepath.Join(en.e.cfg.WorkDir, "deploy-stale")); !os.IsNotExist(err) {
		t.Error("stale work dir kept")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Error("foreign directory removed")
	}
}

func TestWorkersRunQueuedDeployments(t *testing.T) {
	en := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := en.e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	a, _ := en.e.Deploy(ctx, 1)
	b, _ := en.e.Deploy(ctx, 2)

	deadline := time.Now().Add(5 * time.Second)
	for en.store.status(a.ID) != StatusRunning || en.store.status(b.ID) != StatusRunning {
		if time.Now().After(deadline) {
			t.Fatalf("statuses: %s %s", en.store.status(a.ID), en.store.status(b.ID))
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	en.e.Wait()
}

func TestStopProject(t *testing.T) {
	en := newEnv(t)
	ctx := context.Background()
	en.deploy(t)
	if _, err := en.e.Deploy(ctx, 2); err != nil {
		t.Fatal(err)
	}
	if err := en.e.StopProject(ctx, 2); !errors.Is(err, project.ErrConflict) {
		t.Fatalf("stop while queued: %v", err)
	}
	if err := en.e.StopProject(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if len(en.docker.running()) != 0 {
		t.Fatalf("containers left: %v", en.docker.running())
	}
}

func TestHubDropsSlowSubscriber(t *testing.T) {
	h := NewHub()
	fast, cancelFast := h.Subscribe(1)
	defer cancelFast()
	slow, cancelSlow := h.Subscribe(1)
	defer cancelSlow()

	for i := 0; i < subscriberBuffer+1; i++ {
		h.Publish(1, Event{Type: EventLog, Log: &Log{ID: int64(i)}})
		<-fast
	}
	n := 0
	for range slow {
		n++
	}
	if n != subscriberBuffer {
		t.Fatalf("slow subscriber got %d events before being dropped", n)
	}
	if h.Subscribers(1) != 1 {
		t.Fatalf("subscribers = %d", h.Subscribers(1))
	}
}

func TestWriteContextTar(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("Dockerfile", "FROM scratch\n")
	write("src/app.js", "console.log(1)")
	write(".git/config", "secret")
	if err := os.Symlink("/etc/passwd", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := WriteContextTar(&buf, dir, 1<<20); err != nil {
		t.Fatal(err)
	}
	names := map[string]*tar.Header{}
	tr := tar.NewReader(&buf)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names[h.Name] = h
	}
	var got []string
	for n := range names {
		got = append(got, n)
	}
	sort.Strings(got)
	if strings.Join(got, ",") != "Dockerfile,link,src/,src/app.js" {
		t.Fatalf("entries: %v", got)
	}
	if h := names["link"]; h.Typeflag != tar.TypeSymlink || h.Linkname != "/etc/passwd" || h.Size != 0 {
		t.Fatalf("symlink was followed: %+v", h)
	}

	if err := WriteContextTar(io.Discard, dir, 10); !errors.Is(err, ErrContextTooLarge) {
		t.Fatalf("size limit: %v", err)
	}
}

func cancelledCtx() context.Context {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return ctx
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}
