package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Amar788kar/deployhub/backend/internal/deployment"
	"github.com/Amar788kar/deployhub/backend/internal/project"
)

var secret = []byte("test-webhook-secret-0123456789")

type fakeProjects struct {
	list []project.Project
	err  error
}

func (f *fakeProjects) List(context.Context) ([]project.Project, error) { return f.list, f.err }

type fakeDeployer struct {
	mu     sync.Mutex
	next   int64
	calls  []int64
	errFor map[int64]error
}

func (f *fakeDeployer) Deploy(_ context.Context, id int64) (deployment.Deployment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, id)
	if err := f.errFor[id]; err != nil {
		return deployment.Deployment{}, err
	}
	f.next++
	return deployment.Deployment{ID: 100 + f.next, ProjectID: id}, nil
}

type memDeliveries struct {
	mu       sync.Mutex
	seen     map[string]bool
	err      error
	released []string
}

func (m *memDeliveries) Claim(_ context.Context, id, _ string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.err != nil {
		return false, m.err
	}
	if m.seen[id] {
		return false, nil
	}
	m.seen[id] = true
	return true, nil
}

func (m *memDeliveries) Release(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.seen, id)
	m.released = append(m.released, id)
	return nil
}

type env struct {
	h          *Handler
	projects   *fakeProjects
	deployer   *fakeDeployer
	deliveries *memDeliveries
}

func newEnv() *env {
	e := &env{
		projects: &fakeProjects{list: []project.Project{
			{ID: 1, Name: "api", RepoURL: "https://github.com/Acme/Shop", Branch: "main"},
			{ID: 2, Name: "api-staging", RepoURL: "https://github.com/acme/shop.git", Branch: "staging"},
			{ID: 3, Name: "api-copy", RepoURL: "https://github.com/acme/shop/", Branch: "main"},
			{ID: 4, Name: "other", RepoURL: "https://github.com/acme/other", Branch: "main"},
		}},
		deployer:   &fakeDeployer{errFor: map[int64]error{}},
		deliveries: &memDeliveries{seen: map[string]bool{}},
	}
	e.h = NewHandler(secret, e.projects, e.deployer, e.deliveries)
	return e
}

func push(ref string) []byte {
	b, _ := json.Marshal(map[string]any{
		"ref":     ref,
		"after":   "0123456789abcdef0123456789abcdef01234567",
		"deleted": false,
		"repository": map[string]any{
			"full_name": "acme/shop",
			"html_url":  "https://github.com/acme/shop",
			"clone_url": "https://github.com/acme/shop.git",
		},
	})
	return b
}

type req struct {
	body      []byte
	event     string
	delivery  string
	signature *string // nil: sign body with secret
}

func (e *env) do(t *testing.T, rq req) (int, Result) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/webhooks/github", strings.NewReader(string(rq.body)))
	r.Header.Set("Content-Type", "application/json")
	if rq.event != "" {
		r.Header.Set("X-GitHub-Event", rq.event)
	}
	if rq.delivery != "" {
		r.Header.Set("X-GitHub-Delivery", rq.delivery)
	}
	if rq.signature == nil {
		r.Header.Set("X-Hub-Signature-256", Sign(secret, rq.body))
	} else if *rq.signature != "" {
		r.Header.Set("X-Hub-Signature-256", *rq.signature)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	var res Result
	_ = json.Unmarshal(w.Body.Bytes(), &res)
	return w.Code, res
}

func strp(s string) *string { return &s }

const guid = "72d3162e-cc78-11e3-81ab-4c9367dc0958"

func TestPushDeploysMatchingProjects(t *testing.T) {
	e := newEnv()
	code, res := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: guid})
	if code != http.StatusAccepted || res.Status != "queued" {
		t.Fatalf("got %d %+v", code, res)
	}
	// Projects 1 and 3 track acme/shop@main (case, ".git" and "/" ignored); 2 is another branch, 4 another repo.
	if got := e.deployer.calls; len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("deployed projects %v, want [1 3]", got)
	}
	if len(res.Deployments) != 2 {
		t.Fatalf("deployments %v", res.Deployments)
	}
}

func TestOnlyConfiguredBranch(t *testing.T) {
	e := newEnv()
	code, res := e.do(t, req{body: push("refs/heads/feature/x"), event: "push", delivery: guid})
	if code != http.StatusAccepted || res.Status != "ignored" || len(e.deployer.calls) != 0 {
		t.Fatalf("got %d %+v calls=%v", code, res, e.deployer.calls)
	}
	code, res = e.do(t, req{body: push("refs/heads/staging"), event: "push", delivery: guid + "-2"})
	if code != http.StatusAccepted || res.Status != "queued" || len(e.deployer.calls) != 1 || e.deployer.calls[0] != 2 {
		t.Fatalf("staging: got %d %+v calls=%v", code, res, e.deployer.calls)
	}
}

func TestTagPushAndDeletedBranchIgnored(t *testing.T) {
	e := newEnv()
	code, res := e.do(t, req{body: push("refs/tags/v1.0.0"), event: "push", delivery: guid})
	if code != http.StatusAccepted || res.Status != "ignored" {
		t.Fatalf("tag: %d %+v", code, res)
	}
	var ev map[string]any
	_ = json.Unmarshal(push("refs/heads/main"), &ev)
	ev["deleted"] = true
	body, _ := json.Marshal(ev)
	code, res = e.do(t, req{body: body, event: "push", delivery: guid})
	if code != http.StatusAccepted || res.Status != "ignored" || res.Reason != "branch deleted" {
		t.Fatalf("deleted: %d %+v", code, res)
	}
	if len(e.deployer.calls) != 0 {
		t.Fatalf("unexpected deploys %v", e.deployer.calls)
	}
}

func TestDuplicateDeliveryIgnored(t *testing.T) {
	e := newEnv()
	body := push("refs/heads/main")
	if code, _ := e.do(t, req{body: body, event: "push", delivery: guid}); code != http.StatusAccepted {
		t.Fatalf("first delivery: %d", code)
	}
	code, res := e.do(t, req{body: body, event: "push", delivery: guid})
	if code != http.StatusOK || res.Status != "duplicate" {
		t.Fatalf("redelivery: %d %+v", code, res)
	}
	if len(e.deployer.calls) != 2 {
		t.Fatalf("deploys after redelivery: %v, want 2 (first delivery only)", e.deployer.calls)
	}
}

func TestConcurrentDuplicatesDeployOnce(t *testing.T) {
	e := newEnv()
	e.projects.list = e.projects.list[:1]
	body := push("refs/heads/main")
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := httptest.NewRequest(http.MethodPost, "/webhooks/github", strings.NewReader(string(body)))
			r.Header.Set("X-GitHub-Event", "push")
			r.Header.Set("X-GitHub-Delivery", guid)
			r.Header.Set("X-Hub-Signature-256", Sign(secret, body))
			e.h.ServeHTTP(httptest.NewRecorder(), r)
		}()
	}
	wg.Wait()
	if len(e.deployer.calls) != 1 {
		t.Fatalf("deploys %v, want exactly 1", e.deployer.calls)
	}
}

func TestSignatureRequired(t *testing.T) {
	body := push("refs/heads/main")
	other := Sign([]byte("another-secret-of-some-length"), body)
	cases := map[string]string{
		"missing":       "",
		"wrong secret":  other,
		"sha1 prefix":   "sha1=" + strings.TrimPrefix(Sign(secret, body), "sha256="),
		"no prefix":     strings.TrimPrefix(Sign(secret, body), "sha256="),
		"truncated":     Sign(secret, body)[:40],
		"not hex":       "sha256=" + strings.Repeat("z", 64),
		"upper padding": Sign(secret, body) + "00",
	}
	for name, sig := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			code, _ := e.do(t, req{body: body, event: "push", delivery: guid, signature: strp(sig)})
			if code != http.StatusUnauthorized {
				t.Fatalf("got %d, want 401", code)
			}
			if len(e.deployer.calls) != 0 || len(e.deliveries.seen) != 0 {
				t.Fatal("an unauthenticated request changed state")
			}
		})
	}
}

func TestTamperedBodyRejected(t *testing.T) {
	e := newEnv()
	body := push("refs/heads/main")
	sig := Sign(secret, body)
	tampered := []byte(strings.Replace(string(body), "acme/shop", "acme/evil", 1))
	if code, _ := e.do(t, req{body: tampered, event: "push", delivery: guid, signature: &sig}); code != http.StatusUnauthorized {
		t.Fatalf("got %d, want 401", code)
	}
}

func TestOtherEventsIgnored(t *testing.T) {
	e := newEnv()
	body := []byte(`{"action":"opened"}`)
	code, res := e.do(t, req{body: body, event: "pull_request", delivery: guid})
	if code != http.StatusAccepted || res.Status != "ignored" {
		t.Fatalf("got %d %+v", code, res)
	}
	code, res = e.do(t, req{body: []byte(`{"zen":"Keep it simple."}`), event: "ping", delivery: guid})
	if code != http.StatusOK || res.Status != "pong" {
		t.Fatalf("ping: %d %+v", code, res)
	}
	if len(e.deliveries.seen) != 0 || len(e.deployer.calls) != 0 {
		t.Fatal("ignored events must not be recorded or deployed")
	}
}

func TestBadRequests(t *testing.T) {
	e := newEnv()
	if code, _ := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: ""}); code != http.StatusBadRequest {
		t.Fatalf("missing delivery: %d", code)
	}
	if code, _ := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: "bad id;"}); code != http.StatusBadRequest {
		t.Fatalf("invalid delivery: %d", code)
	}
	if code, _ := e.do(t, req{body: []byte(`{not json`), event: "push", delivery: guid}); code != http.StatusBadRequest {
		t.Fatalf("bad json: %d", code)
	}
}

func TestBodyTooLarge(t *testing.T) {
	e := newEnv()
	body := []byte(`{"ref":"` + strings.Repeat("a", MaxBodyBytes) + `"}`)
	if code, _ := e.do(t, req{body: body, event: "push", delivery: guid}); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("got %d, want 413", code)
	}
}

func TestBusyProjectSkipped(t *testing.T) {
	e := newEnv()
	e.deployer.errFor[1] = deployment.ErrActiveDeployment
	e.deployer.errFor[3] = deployment.ErrActiveDeployment
	code, res := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: guid})
	if code != http.StatusAccepted || res.Status != "skipped" || len(res.Skipped) != 2 {
		t.Fatalf("got %d %+v", code, res)
	}
}

func TestServerErrorReleasesDelivery(t *testing.T) {
	e := newEnv()
	e.projects.err = errors.New("db down")
	if code, _ := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: guid}); code != http.StatusInternalServerError {
		t.Fatalf("got %d, want 500", code)
	}
	if len(e.deliveries.released) != 1 || e.deliveries.seen[guid] {
		t.Fatal("delivery must be released so GitHub can redeliver")
	}
	e.projects.err = nil
	if code, res := e.do(t, req{body: push("refs/heads/main"), event: "push", delivery: guid}); code != http.StatusAccepted || res.Status != "queued" {
		t.Fatalf("redelivery after error: %d %+v", code, res)
	}
}

func TestDisabledWithoutSecret(t *testing.T) {
	e := newEnv()
	e.h = NewHandler(nil, e.projects, e.deployer, e.deliveries)
	body := push("refs/heads/main")
	r := httptest.NewRequest(http.MethodPost, "/webhooks/github", strings.NewReader(string(body)))
	r.Header.Set("X-GitHub-Event", "push")
	r.Header.Set("X-GitHub-Delivery", guid)
	// Signed with an empty key: must still be refused.
	r.Header.Set("X-Hub-Signature-256", Sign(nil, body))
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	if w.Code != http.StatusNotFound || len(e.deployer.calls) != 0 {
		t.Fatalf("got %d calls=%v", w.Code, e.deployer.calls)
	}
}

func TestValidSignatureKnownVector(t *testing.T) {
	// Example from GitHub's "Validating webhook deliveries" documentation.
	sig := "sha256=757107ea0eb2509fc211221cce984b8a37570b6d7586c22c46f4379c8b043e17"
	if !ValidSignature([]byte("It's a Secret to Everybody"), []byte("Hello, World!"), sig) {
		t.Fatal("GitHub documentation vector rejected")
	}
}
