// Package deployment holds the deployment model. The engine comes on day 2.
package deployment

import "time"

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

// Deployment is one build and run of a project.
type Deployment struct {
	ID         int64      `json:"id"`
	ProjectID  int64      `json:"project_id"`
	CommitSHA  *string    `json:"commit_sha"`
	ImageTag   *string    `json:"image_tag"`
	Status     Status     `json:"status"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

// Log is one line of deployment output.
type Log struct {
	ID           int64     `json:"id"`
	DeploymentID int64     `json:"deployment_id"`
	Stream       string    `json:"stream"`
	Line         string    `json:"line"`
	CreatedAt    time.Time `json:"created_at"`
}
