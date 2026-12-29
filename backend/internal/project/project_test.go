package project

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

type memStore struct {
	mu     sync.Mutex
	items  map[int64]Project
	nextID int64
}

func newMemStore() *memStore { return &memStore{items: map[int64]Project{}} }

func (m *memStore) nameTaken(name string, except int64) bool {
	for id, p := range m.items {
		if id != except && strings.EqualFold(p.Name, name) {
			return true
		}
	}
	return false
}

func (m *memStore) List(context.Context) ([]Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []Project
	for _, p := range m.items {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *memStore) Get(_ context.Context, id int64) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.items[id]
	if !ok {
		return Project{}, ErrNotFound
	}
	return p, nil
}

func (m *memStore) Create(_ context.Context, in Input) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.nameTaken(in.Name, 0) {
		return Project{}, ErrConflict
	}
	m.nextID++
	now := time.Now()
	p := Project{ID: m.nextID, Name: in.Name, RepoURL: in.RepoURL, Branch: in.Branch,
		ContainerPort: in.ContainerPort, CreatedAt: now, UpdatedAt: now}
	m.items[p.ID] = p
	return p, nil
}

func (m *memStore) Update(_ context.Context, id int64, in Input) (Project, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.items[id]
	if !ok {
		return Project{}, ErrNotFound
	}
	if m.nameTaken(in.Name, id) {
		return Project{}, ErrConflict
	}
	p.Name, p.RepoURL, p.Branch, p.ContainerPort, p.UpdatedAt = in.Name, in.RepoURL, in.Branch, in.ContainerPort, time.Now()
	m.items[id] = p
	return p, nil
}

func (m *memStore) Delete(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.items[id]; !ok {
		return ErrNotFound
	}
	delete(m.items, id)
	return nil
}

func TestValidateRepoURL(t *testing.T) {
	ok := []string{
		"https://github.com/Amar788kar/neon-runner",
		"https://github.com/owner/repo.git",
		"https://github.com/owner/my.repo_name-2/",
	}
	bad := []string{
		"http://github.com/owner/repo",
		"https://gitlab.com/owner/repo",
		"https://github.com.evil.com/owner/repo",
		"https://user:pass@github.com/owner/repo",
		"https://github.com/owner",
		"https://github.com/owner/repo/tree/main",
		"https://github.com/owner/repo?x=1",
		"https://github.com/owner/repo#frag",
		"https://github.com/-owner/repo",
		"https://github.com/owner/..",
		"git@github.com:owner/repo.git",
		"file:///etc/passwd",
		"https://github.com/owner/repo;rm -rf /",
		"",
	}
	for _, u := range ok {
		if err := ValidateRepoURL(u); err != nil {
			t.Errorf("%q rejected: %v", u, err)
		}
	}
	for _, u := range bad {
		if err := ValidateRepoURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
}

func TestValidateBranch(t *testing.T) {
	ok := []string{"main", "develop", "feature/login", "release-1.2", "v1.0.0", "user/fix_bug"}
	bad := []string{"", "-delete", "--upload-pack=evil", "a..b", "feature/", "/main", "x.lock",
		"a b", "a;b", "$(id)", "a`b", ".hidden", "a/.b", "a//b", "main.", "@", strings.Repeat("a", 201)}
	for _, b := range ok {
		if err := ValidateBranch(b); err != nil {
			t.Errorf("%q rejected", b)
		}
	}
	for _, b := range bad {
		if err := ValidateBranch(b); err == nil {
			t.Errorf("%q accepted", b)
		}
	}
}

func TestInputValidate(t *testing.T) {
	in := Input{Name: "  My-App ", RepoURL: "https://github.com/o/r", ContainerPort: 8080}
	in.Normalize()
	if in.Name != "my-app" || in.Branch != "main" {
		t.Fatalf("normalize: %+v", in)
	}
	if err := in.Validate(); err != nil {
		t.Fatalf("valid input rejected: %v", err)
	}

	bad := Input{Name: "Bad_Name!", RepoURL: "x", Branch: "-x", ContainerPort: 70000}
	err := bad.Validate()
	if err == nil {
		t.Fatal("invalid input accepted")
	}
	for _, f := range []string{"name", "repo_url", "branch", "container_port"} {
		if !strings.Contains(err.Error(), f) {
			t.Errorf("missing field %s in %v", f, err)
		}
	}
}

func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHandlerCRUD(t *testing.T) {
	h := NewHandler(newMemStore()).Routes()
	body := `{"name":"demo","repo_url":"https://github.com/o/demo","container_port":3000}`

	rec := do(t, h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("empty list: %d %s", rec.Code, rec.Body)
	}

	rec = do(t, h, http.MethodPost, "/", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var p Project
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.ID != 1 || p.Branch != "main" || rec.Header().Get("Location") != "/projects/1" {
		t.Fatalf("created %+v, location %q", p, rec.Header().Get("Location"))
	}

	if rec = do(t, h, http.MethodPost, "/", body); rec.Code != http.StatusConflict {
		t.Fatalf("duplicate: %d", rec.Code)
	}
	if rec = do(t, h, http.MethodGet, "/1", ""); rec.Code != http.StatusOK {
		t.Fatalf("get: %d", rec.Code)
	}

	rec = do(t, h, http.MethodPut, "/1",
		`{"name":"demo","repo_url":"https://github.com/o/demo","branch":"develop","container_port":4000}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"branch":"develop"`) {
		t.Fatalf("update: %d %s", rec.Code, rec.Body)
	}

	if rec = do(t, h, http.MethodDelete, "/1", ""); rec.Code != http.StatusNoContent {
		t.Fatalf("delete: %d", rec.Code)
	}
	if rec = do(t, h, http.MethodGet, "/1", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("get after delete: %d", rec.Code)
	}
}

func TestHandlerErrors(t *testing.T) {
	h := NewHandler(newMemStore()).Routes()
	cases := []struct {
		name, method, path, body string
		want                     int
		code                     string
	}{
		{"validation", http.MethodPost, "/", `{"name":"x","repo_url":"https://evil.com/a/b","container_port":0}`, 422, "validation_failed"},
		{"unknown field", http.MethodPost, "/", `{"name":"x","id":5}`, 400, "bad_request"},
		{"bad json", http.MethodPost, "/", `{`, 400, "bad_request"},
		{"two objects", http.MethodPost, "/", `{} {}`, 400, "bad_request"},
		{"bad id", http.MethodGet, "/abc", "", 404, "not_found"},
		{"negative id", http.MethodGet, "/-1", "", 404, "not_found"},
		{"missing", http.MethodGet, "/42", "", 404, "not_found"},
		{"update missing", http.MethodPut, "/42", `{"name":"x","repo_url":"https://github.com/o/r","container_port":80}`, 404, "not_found"},
		{"delete missing", http.MethodDelete, "/42", "", 404, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := do(t, h, tc.method, tc.path, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (%s)", rec.Code, tc.want, rec.Body)
			}
			var body struct {
				Error struct{ Code string } `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Error.Code != tc.code {
				t.Fatalf("body = %s, want code %s", rec.Body, tc.code)
			}
		})
	}
}
