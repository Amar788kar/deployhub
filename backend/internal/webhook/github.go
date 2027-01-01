// Package webhook receives GitHub push events and queues deployments for the
// projects that track the pushed branch.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/Amar788kar/deployhub/backend/internal/deployment"
	"github.com/Amar788kar/deployhub/backend/internal/httpx"
	"github.com/Amar788kar/deployhub/backend/internal/project"
)

// MaxBodyBytes caps the payload. GitHub caps deliveries at 25 MB; a push
// event with a few thousand commits stays far below this.
const MaxBodyBytes = 5 << 20

// Projects lists the projects a push may concern.
type Projects interface {
	List(ctx context.Context) ([]project.Project, error)
}

// Deployer queues a deployment. deployment.Engine implements it.
type Deployer interface {
	Deploy(ctx context.Context, projectID int64) (deployment.Deployment, error)
}

// Deliveries remembers handled delivery ids.
type Deliveries interface {
	// Claim records id and reports false if it was already recorded.
	Claim(ctx context.Context, id, event string) (bool, error)
	// Release forgets id, so GitHub can redeliver after a server error.
	Release(ctx context.Context, id string) error
}

// Handler serves POST /webhooks/github.
type Handler struct {
	secret     []byte
	projects   Projects
	deployer   Deployer
	deliveries Deliveries
}

// NewHandler returns a handler that verifies payloads with secret.
func NewHandler(secret []byte, projects Projects, deployer Deployer, deliveries Deliveries) *Handler {
	return &Handler{secret: secret, projects: projects, deployer: deployer, deliveries: deliveries}
}

// GitHub delivery ids are GUIDs; this also bounds what reaches the database.
var deliveryRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,128}$`)

// Result is the JSON response, useful in GitHub's "Recent Deliveries" view.
type Result struct {
	Status      string    `json:"status"`
	Reason      string    `json:"reason,omitempty"`
	Deployments []int64   `json:"deployments,omitempty"`
	Skipped     []Skipped `json:"skipped,omitempty"`
}

// Skipped is a matching project that did not get a new deployment.
type Skipped struct {
	ProjectID int64  `json:"project_id"`
	Reason    string `json:"reason"`
}

type pushEvent struct {
	Ref        string `json:"ref"`
	After      string `json:"after"`
	Deleted    bool   `json:"deleted"`
	Repository struct {
		HTMLURL  string `json:"html_url"`
		CloneURL string `json:"clone_url"`
		FullName string `json:"full_name"`
	} `json:"repository"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if len(h.secret) == 0 {
		// Not configured: behave as if the route did not exist.
		httpx.NotFound(w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, "payload_too_large", "payload too large")
			return
		}
		httpx.Error(w, http.StatusBadRequest, "bad_request", "could not read the body")
		return
	}
	// Authenticate before looking at anything else in the request.
	if !ValidSignature(h.secret, body, r.Header.Get("X-Hub-Signature-256")) {
		httpx.Error(w, http.StatusUnauthorized, "invalid_signature", "invalid or missing X-Hub-Signature-256")
		return
	}

	event := r.Header.Get("X-GitHub-Event")
	delivery := r.Header.Get("X-GitHub-Delivery")
	log := slog.With("delivery", delivery, "event", event)

	switch event {
	case "ping":
		httpx.JSON(w, http.StatusOK, Result{Status: "pong"})
		return
	case "push":
	default:
		httpx.JSON(w, http.StatusAccepted, Result{Status: "ignored", Reason: "only push events are handled"})
		return
	}
	if !deliveryRe.MatchString(delivery) {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "missing or invalid X-GitHub-Delivery")
		return
	}

	var ev pushEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "invalid JSON payload")
		return
	}
	branch, ok := strings.CutPrefix(ev.Ref, "refs/heads/")
	if !ok || branch == "" {
		httpx.JSON(w, http.StatusAccepted, Result{Status: "ignored", Reason: "not a branch push"})
		return
	}
	if ev.Deleted {
		httpx.JSON(w, http.StatusAccepted, Result{Status: "ignored", Reason: "branch deleted"})
		return
	}

	fresh, err := h.deliveries.Claim(r.Context(), delivery, event)
	if err != nil {
		httpx.Internal(w, r, err)
		return
	}
	if !fresh {
		log.Info("duplicate webhook delivery ignored")
		httpx.JSON(w, http.StatusOK, Result{Status: "duplicate", Reason: "delivery already handled"})
		return
	}

	res, err := h.deploy(r.Context(), ev, branch)
	if err != nil {
		// Let GitHub's redelivery try again.
		if rerr := h.deliveries.Release(context.WithoutCancel(r.Context()), delivery); rerr != nil {
			log.Error("release webhook delivery", "err", rerr)
		}
		httpx.Internal(w, r, err)
		return
	}
	log.Info("webhook push handled", "repo", ev.Repository.FullName, "branch", branch,
		"after", ev.After, "deployments", res.Deployments, "skipped", len(res.Skipped))
	httpx.JSON(w, http.StatusAccepted, res)
}

// deploy queues one deployment per project tracking repo and branch.
func (h *Handler) deploy(ctx context.Context, ev pushEvent, branch string) (Result, error) {
	all, err := h.projects.List(ctx)
	if err != nil {
		return Result{}, err
	}
	repos := []string{normalizeRepo(ev.Repository.HTMLURL), normalizeRepo(ev.Repository.CloneURL)}
	res := Result{Status: "ignored", Reason: "no project tracks this repository and branch"}
	for _, p := range all {
		if p.Branch != branch || !contains(repos, normalizeRepo(p.RepoURL)) {
			continue
		}
		d, err := h.deployer.Deploy(ctx, p.ID)
		switch {
		case err == nil:
			res.Deployments = append(res.Deployments, d.ID)
		case errors.Is(err, deployment.ErrActiveDeployment):
			// The queued or building deployment clones the branch head when it starts.
			res.Skipped = append(res.Skipped, Skipped{ProjectID: p.ID, Reason: "a deployment is already in progress"})
		case errors.Is(err, project.ErrNotFound):
			// Deleted between List and Deploy.
		default:
			return Result{}, err
		}
	}
	if len(res.Deployments) > 0 {
		res.Status, res.Reason = "queued", ""
	} else if len(res.Skipped) > 0 {
		res.Status, res.Reason = "skipped", ""
	}
	return res, nil
}

// ValidSignature checks a "sha256=<hex>" X-Hub-Signature-256 value against
// the HMAC-SHA256 of body, in constant time.
func ValidSignature(secret, body []byte, header string) bool {
	hexSig, ok := strings.CutPrefix(header, "sha256=")
	if !ok || len(hexSig) != sha256.Size*2 {
		return false
	}
	got, err := hex.DecodeString(hexSig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(got, mac.Sum(nil))
}

// Sign returns the X-Hub-Signature-256 value for body. Used by tests and tools.
func Sign(secret, body []byte) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// normalizeRepo maps GitHub URL spellings to "owner/repo" in lower case.
func normalizeRepo(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimPrefix(u, "https://github.com/")
	u = strings.TrimSuffix(u, "/")
	u = strings.TrimSuffix(u, ".git")
	if u == "" || strings.Contains(u, "://") {
		return ""
	}
	return u
}

func contains(list []string, v string) bool {
	if v == "" {
		return false
	}
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
