package deployment

import (
	"context"
	"io"

	"github.com/Amar788kar/deployhub/backend/internal/project"
)

// Store persists deployments and their logs.
type Store interface {
	// Create inserts a queued deployment. It returns ErrActiveDeployment when the
	// project already has a queued or building one.
	Create(ctx context.Context, d Deployment) (Deployment, error)
	Get(ctx context.Context, id int64) (Deployment, error)
	ListByProject(ctx context.Context, projectID int64, limit int) ([]Deployment, error)
	// ClaimNext moves the oldest queued deployment to building and returns it.
	// ok is false when nothing is queued.
	ClaimNext(ctx context.Context) (d Deployment, ok bool, err error)
	// Update saves the mutable fields of d. When status changes, it only succeeds
	// if the stored status is still from, otherwise ErrInvalidTransition.
	Update(ctx context.Context, d Deployment, from Status) error
	// Promote marks next as running and prev (if any) as stopped, atomically.
	Promote(ctx context.Context, next Deployment, prev *Deployment) error
	Running(ctx context.Context, projectID int64) (*Deployment, error)
	ListByStatus(ctx context.Context, statuses ...Status) ([]Deployment, error)
	AppendLog(ctx context.Context, l Log) (Log, error)
	ListLogs(ctx context.Context, deploymentID, afterID int64, limit int) ([]Log, error)
}

// Projects gives the engine read access to projects.
type Projects interface {
	Get(ctx context.Context, id int64) (project.Project, error)
}

// Docker is the subset of the Docker Engine the deployment engine uses.
// The real implementation wraps the official SDK; tests use a fake.
type Docker interface {
	EnsureNetwork(ctx context.Context, name string) error
	// Build builds contextTar (a tar of the repository) into tag.
	// Every output line is passed to logLine.
	Build(ctx context.Context, contextTar io.Reader, tag string, limits BuildLimits, logLine func(string)) error
	ImageExists(ctx context.Context, tag string) (bool, error)
	// Run creates and starts a container and returns its ID and the host port
	// Docker assigned to containerPort.
	Run(ctx context.Context, spec RunSpec) (RunResult, error)
	// State reports whether the container exists and is running.
	State(ctx context.Context, containerID string) (ContainerState, error)
	// Remove stops and deletes a container. A missing container is not an error.
	Remove(ctx context.Context, containerID string) error
	// ListManaged lists every container created by DeployHub, running or not.
	ListManaged(ctx context.Context) ([]ManagedContainer, error)
}

// BuildLimits bounds the resources of an image build.
type BuildLimits struct {
	MemoryBytes int64
	CPUQuota    int64 // microseconds per 100ms period
}

// RunSpec describes the container to start.
type RunSpec struct {
	Name          string
	Image         string
	ContainerPort int
	BindIP        string
	Network       string
	MemoryBytes   int64
	NanoCPUs      int64
	PidsLimit     int64
	Labels        map[string]string
}

// RunResult is what Docker returned for a started container.
type RunResult struct {
	ID       string
	HostPort int
}

// ContainerState is the observed state of a container.
type ContainerState struct {
	Exists   bool
	Running  bool
	ExitCode int
	HostPort int
}

// ManagedContainer is a container carrying DeployHub labels.
type ManagedContainer struct {
	ID           string
	DeploymentID int64
	ProjectID    int64
	Running      bool
}

// Cloner fetches a branch of a repository into dir and returns the commit SHA.
type Cloner interface {
	Clone(ctx context.Context, repoURL, branch, dir string) (sha string, err error)
}

// Prober checks that a started application answers.
type Prober interface {
	Probe(ctx context.Context, url string) error
}

// Container labels.
const (
	LabelManaged    = "io.deployhub.managed"
	LabelProject    = "io.deployhub.project"
	LabelDeployment = "io.deployhub.deployment"
)
