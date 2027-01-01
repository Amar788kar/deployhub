package deployment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/build"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/jsonstream"
	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// DockerSDK implements Docker with the official Docker Engine SDK.
type DockerSDK struct{ c *client.Client }

// NewDockerSDK connects using DOCKER_HOST (default: the local socket).
func NewDockerSDK(ctx context.Context) (*DockerSDK, error) {
	c, err := client.New(client.FromEnv) // API version negotiation is on by default
	if err != nil {
		return nil, err
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if _, err := c.Ping(pingCtx, client.PingOptions{}); err != nil {
		return nil, fmt.Errorf("docker daemon unreachable: %w", err)
	}
	return &DockerSDK{c: c}, nil
}

// Close releases the client.
func (d *DockerSDK) Close() error { return d.c.Close() }

func (d *DockerSDK) EnsureNetwork(ctx context.Context, name string) error {
	_, err := d.c.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
	if err == nil {
		return nil
	}
	if !cerrdefs.IsNotFound(err) {
		return err
	}
	_, err = d.c.NetworkCreate(ctx, name, client.NetworkCreateOptions{
		Driver: "bridge",
		Labels: map[string]string{LabelManaged: "true"},
	})
	if cerrdefs.IsConflict(err) {
		return nil
	}
	return err
}

func (d *DockerSDK) Build(ctx context.Context, contextTar io.Reader, tag string, lim BuildLimits, logLine func(string)) error {
	res, err := d.c.ImageBuild(ctx, contextTar, client.ImageBuildOptions{
		Tags:        []string{tag},
		Dockerfile:  "Dockerfile",
		Remove:      true,
		ForceRemove: true,
		Memory:      lim.MemoryBytes,
		MemorySwap:  lim.MemoryBytes,
		CPUQuota:    lim.CPUQuota,
		CPUPeriod:   100_000,
		Labels:      map[string]string{LabelManaged: "true"},
		Version:     build.BuilderV1,
	})
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()

	dec := json.NewDecoder(res.Body)
	for {
		var m jsonstream.Message
		if err := dec.Decode(&m); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if m.Error != nil {
			return errors.New(strings.TrimSpace(m.Error.Message))
		}
		switch {
		case m.Stream != "":
			logLine(m.Stream)
		case m.Status != "" && m.Progress == nil:
			logLine(strings.TrimSpace(m.ID + " " + m.Status))
		}
	}
}

func (d *DockerSDK) ImageExists(ctx context.Context, tag string) (bool, error) {
	_, err := d.c.ImageInspect(ctx, tag)
	if cerrdefs.IsNotFound(err) {
		return false, nil
	}
	return err == nil, err
}

// Capabilities kept for the apps; everything else is dropped. These cover
// images that start as root and then switch user or bind a low port.
var appCapabilities = []string{"CHOWN", "DAC_OVERRIDE", "FOWNER", "SETGID", "SETUID", "NET_BIND_SERVICE"}

func (d *DockerSDK) Run(ctx context.Context, s RunSpec) (RunResult, error) {
	port, err := network.ParsePort(strconv.Itoa(s.ContainerPort) + "/tcp")
	if err != nil {
		return RunResult{}, err
	}
	bindIP, err := netip.ParseAddr(s.BindIP)
	if err != nil {
		return RunResult{}, fmt.Errorf("bind ip: %w", err)
	}
	initProc := true
	pids := s.PidsLimit
	created, err := d.c.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name: s.Name,
		Config: &container.Config{
			Image:        s.Image,
			ExposedPorts: network.PortSet{port: {}},
			Labels:       s.Labels,
		},
		HostConfig: &container.HostConfig{
			NetworkMode:   container.NetworkMode(s.Network),
			PortBindings:  network.PortMap{port: {{HostIP: bindIP, HostPort: ""}}}, // "" = Docker picks a free port
			RestartPolicy: container.RestartPolicy{Name: container.RestartPolicyUnlessStopped},
			Privileged:    false,
			CapDrop:       []string{"ALL"},
			CapAdd:        appCapabilities,
			SecurityOpt:   []string{"no-new-privileges:true"},
			Init:          &initProc,
			Resources: container.Resources{
				Memory:     s.MemoryBytes,
				MemorySwap: s.MemoryBytes,
				NanoCPUs:   s.NanoCPUs,
				PidsLimit:  &pids,
			},
		},
	})
	if err != nil {
		return RunResult{}, err
	}
	if _, err := d.c.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		_ = d.Remove(context.WithoutCancel(ctx), created.ID)
		return RunResult{}, err
	}

	// The published port is known once the container has started.
	for i := 0; i < 20; i++ {
		st, err := d.state(ctx, created.ID, port)
		if err != nil {
			_ = d.Remove(context.WithoutCancel(ctx), created.ID)
			return RunResult{}, err
		}
		if st.HostPort != 0 {
			return RunResult{ID: created.ID, HostPort: st.HostPort}, nil
		}
		if !st.Running {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = d.Remove(context.WithoutCancel(ctx), created.ID)
	return RunResult{}, errors.New("container exited before a host port was assigned")
}

func (d *DockerSDK) State(ctx context.Context, id string) (ContainerState, error) {
	return d.state(ctx, id, network.Port{})
}

func (d *DockerSDK) state(ctx context.Context, id string, port network.Port) (ContainerState, error) {
	res, err := d.c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if cerrdefs.IsNotFound(err) {
		return ContainerState{}, nil
	}
	if err != nil {
		return ContainerState{}, err
	}
	c := res.Container
	st := ContainerState{Exists: true}
	if c.State != nil {
		st.Running, st.ExitCode = c.State.Running, c.State.ExitCode
	}
	if c.NetworkSettings != nil {
		for p, bindings := range c.NetworkSettings.Ports {
			if port != (network.Port{}) && p != port {
				continue
			}
			for _, b := range bindings {
				if n, err := strconv.Atoi(b.HostPort); err == nil && n > 0 {
					st.HostPort = n
					return st, nil
				}
			}
		}
	}
	return st, nil
}

func (d *DockerSDK) Remove(ctx context.Context, id string) error {
	timeout := 10
	if _, err := d.c.ContainerStop(ctx, id, client.ContainerStopOptions{Timeout: &timeout}); err != nil && !cerrdefs.IsNotFound(err) {
		return err
	}
	if _, err := d.c.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true}); err != nil && !cerrdefs.IsNotFound(err) {
		return err
	}
	return nil
}

func (d *DockerSDK) ListManaged(ctx context.Context) ([]ManagedContainer, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{
		All:     true,
		Filters: make(client.Filters).Add("label", LabelManaged+"=true"),
	})
	if err != nil {
		return nil, err
	}
	out := make([]ManagedContainer, 0, len(res.Items))
	for _, c := range res.Items {
		dep, _ := strconv.ParseInt(c.Labels[LabelDeployment], 10, 64)
		proj, _ := strconv.ParseInt(c.Labels[LabelProject], 10, 64)
		out = append(out, ManagedContainer{
			ID: c.ID, DeploymentID: dep, ProjectID: proj,
			Running: c.State == container.StateRunning,
		})
	}
	return out, nil
}
