// Package deployment builds GitHub repositories into Docker images and runs them.
//
// A deployment goes through these states:
//
//	queued -> building -> running -> stopped
//	   |          |
//	   +----------+-----> failed
//
// "building" covers clone, image build, container start and health check.
// A rollback skips clone and build but goes through the same states.
package deployment

import (
	"errors"
	"time"
)

// Status is the lifecycle state of a deployment.
type Status string

const (
	StatusQueued   Status = "queued"
	StatusBuilding Status = "building"
	StatusRunning  Status = "running"
	StatusFailed   Status = "failed"
	StatusStopped  Status = "stopped"
)

// Valid reports whether s is a known status.
func (s Status) Valid() bool {
	switch s {
	case StatusQueued, StatusBuilding, StatusRunning, StatusFailed, StatusStopped:
		return true
	}
	return false
}

// Terminal reports whether no more work will happen for this deployment.
func (s Status) Terminal() bool { return s == StatusFailed || s == StatusStopped }

var transitions = map[Status][]Status{
	StatusQueued:   {StatusBuilding, StatusFailed},
	StatusBuilding: {StatusRunning, StatusFailed},
	StatusRunning:  {StatusStopped, StatusFailed},
}

// CanTransition reports whether a deployment may move from one status to another.
func CanTransition(from, to Status) bool {
	for _, s := range transitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

// Errors returned by the engine and the store.
var (
	ErrNotFound          = errors.New("deployment not found")
	ErrActiveDeployment  = errors.New("this project already has a queued or building deployment")
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrNotRollbackable   = errors.New("only a deployment that ran successfully, and whose image still exists, can be rolled back to")
	ErrAlreadyRunning    = errors.New("this deployment is already the running one")
)

// Deployment is one build and run of a project.
type Deployment struct {
	ID            int64      `json:"id"`
	ProjectID     int64      `json:"project_id"`
	CommitSHA     *string    `json:"commit_sha"`
	ImageTag      *string    `json:"image_tag"`
	Status        Status     `json:"status"`
	RollbackOf    *int64     `json:"rollback_of"`
	ContainerID   *string    `json:"-"`
	ContainerName *string    `json:"container_name"`
	HostPort      *int       `json:"host_port"`
	URL           *string    `json:"url"`
	Error         *string    `json:"error"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at"`
	FinishedAt    *time.Time `json:"finished_at"`
}

// Log is one line of deployment output.
type Log struct {
	ID           int64     `json:"id"`
	DeploymentID int64     `json:"deployment_id"`
	Stream       string    `json:"stream"`
	Line         string    `json:"line"`
	CreatedAt    time.Time `json:"created_at"`
}

// Log streams.
const (
	StreamSystem = "system"
	StreamBuild  = "build"
)

func ptr[T any](v T) *T { return &v }
