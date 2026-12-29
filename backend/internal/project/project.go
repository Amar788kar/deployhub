// Package project implements the CRUD of the projects to deploy.
package project

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Amar788kar/deployhub/backend/internal/httpx"
)

// Errors returned by Store implementations.
var (
	ErrNotFound = errors.New("project not found")
	ErrConflict = errors.New("a project with this name already exists")
)

// Project is a GitHub repository that DeployHub can build and run.
type Project struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	RepoURL       string    `json:"repo_url"`
	Branch        string    `json:"branch"`
	ContainerPort int       `json:"container_port"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// Input is the writable part of a project.
type Input struct {
	Name          string `json:"name"`
	RepoURL       string `json:"repo_url"`
	Branch        string `json:"branch"`
	ContainerPort int    `json:"container_port"`
}

// Store persists projects.
type Store interface {
	List(ctx context.Context) ([]Project, error)
	Get(ctx context.Context, id int64) (Project, error)
	Create(ctx context.Context, in Input) (Project, error)
	Update(ctx context.Context, id int64, in Input) (Project, error)
	Delete(ctx context.Context, id int64) error
}

var (
	// nameRe: lower-case DNS-like label, also usable in container names.
	nameRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	// ownerRe and repoRe follow GitHub's rules for account and repository names.
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,38})$`)
	repoRe  = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	// branchRe is a strict subset of git-check-ref-format.
	branchRe = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,200}$`)
)

// Normalize trims the input and applies defaults.
func (in *Input) Normalize() {
	in.Name = strings.ToLower(strings.TrimSpace(in.Name))
	in.RepoURL = strings.TrimSpace(in.RepoURL)
	in.Branch = strings.TrimSpace(in.Branch)
	if in.Branch == "" {
		in.Branch = "main"
	}
}

// Validate checks every field and returns a ValidationError listing the bad ones.
func (in Input) Validate() error {
	f := map[string]string{}
	if !nameRe.MatchString(in.Name) {
		f["name"] = "1-63 lower-case letters, digits or '-', starting and ending with a letter or digit"
	}
	if err := ValidateRepoURL(in.RepoURL); err != nil {
		f["repo_url"] = err.Error()
	}
	if err := ValidateBranch(in.Branch); err != nil {
		f["branch"] = err.Error()
	}
	if in.ContainerPort < 1 || in.ContainerPort > 65535 {
		f["container_port"] = "must be between 1 and 65535"
	}
	if len(f) > 0 {
		return &httpx.ValidationError{Fields: f}
	}
	return nil
}

// ValidateRepoURL accepts only https://github.com/<owner>/<repo>[.git].
func ValidateRepoURL(raw string) error {
	bad := errors.New("must be https://github.com/<owner>/<repo>")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return bad
	}
	parts := strings.Split(strings.TrimSuffix(strings.TrimSuffix(u.Path, "/"), ".git"), "/")
	if len(parts) != 3 || parts[0] != "" || !ownerRe.MatchString(parts[1]) ||
		!repoRe.MatchString(parts[2]) || parts[2] == "." || parts[2] == ".." {
		return bad
	}
	return nil
}

// ValidateBranch rejects names git would refuse or that could be read as options.
func ValidateBranch(b string) error {
	bad := errors.New("invalid branch name")
	if !branchRe.MatchString(b) || strings.HasPrefix(b, "-") || strings.HasPrefix(b, "/") ||
		strings.HasSuffix(b, "/") || strings.HasSuffix(b, ".") || strings.HasSuffix(b, ".lock") ||
		strings.Contains(b, "..") || strings.Contains(b, "//") || strings.Contains(b, "/.") ||
		strings.HasPrefix(b, ".") || b == "@" {
		return bad
	}
	return nil
}
