// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:tagliatelle // The workload specification uses snake case JSON fields.
package workload

import "cmp"

// SpecDocument describes a workload as submitted by a caller.
type SpecDocument struct {
	Type             string          `json:"type"`
	Resources        *SpecResources  `json:"resources,omitzero"`
	Lease            *SpecLease      `json:"lease,omitzero"`
	RestartPolicy    RestartPolicy   `json:"restart_policy,omitempty"`
	TerminationGrace string          `json:"termination_grace,omitempty"`
	ActiveDeadline   string          `json:"active_deadline,omitempty"`
	DefaultContainer string          `json:"default_container,omitempty"`
	Volumes          []VolumeSpec    `json:"volumes,omitzero"`
	InitContainers   []ContainerSpec `json:"init_containers,omitzero"`
	Containers       []ContainerSpec `json:"containers,omitzero"`
}

// SpecResources selects the VM capacity.
type SpecResources struct {
	ContainerLimits

	Arch string `json:"arch,omitempty"`
}

// SpecLease sets workload lifetime limits.
type SpecLease struct {
	TTL         string `json:"ttl,omitempty"`
	IdleTimeout string `json:"idle_timeout,omitempty"`
}

// RestartPolicy controls process restarts.
type RestartPolicy string

// Supported process restart policies.
const (
	RestartNever     RestartPolicy = "never"
	RestartOnFailure RestartPolicy = "on-failure"
	RestartAlways    RestartPolicy = "always"
)

// ContainerSpec describes a process and its container.
type ContainerSpec struct {
	Name           string           `json:"name"`
	Image          string           `json:"image,omitempty"`
	Command        []string         `json:"command,omitzero"`
	Args           []string         `json:"args,omitzero"`
	Hold           bool             `json:"hold,omitempty"`
	Env            []string         `json:"env,omitzero"`
	WorkingDir     string           `json:"working_dir,omitempty"`
	TTY            bool             `json:"tty,omitempty"`
	Stdin          bool             `json:"stdin,omitempty"`
	User           string           `json:"user,omitempty"`
	Mounts         []MountSpec      `json:"mounts,omitzero"`
	Ports          []int            `json:"ports,omitzero"`
	RestartPolicy  RestartPolicy    `json:"restart_policy,omitempty"`
	StartupProbe   *ProbeSpec       `json:"startup_probe,omitzero"`
	ReadinessProbe *ProbeSpec       `json:"readiness_probe,omitzero"`
	Resources      *ContainerLimits `json:"resources,omitzero"`
}

// IsSidecar identifies an init container that runs alongside main containers.
func (c ContainerSpec) IsSidecar() bool { return c.RestartPolicy == RestartAlways }

// ContainerLimits sets optional limits inside the guest.
type ContainerLimits struct {
	VCPUs  *int   `json:"vcpus,omitzero"`
	Memory string `json:"memory,omitempty"`
}

// VolumeSpec selects exactly one volume source.
type VolumeSpec struct {
	Name      string       `json:"name"`
	Workspace *struct{}    `json:"workspace,omitzero"`
	RunFiles  *struct{}    `json:"run_files,omitzero"`
	Home      *struct{}    `json:"home,omitzero"`
	Scratch   *struct{}    `json:"scratch,omitzero"`
	Image     *ImageVolume `json:"image,omitzero"`
}

// ImageVolume identifies an image-backed volume.
type ImageVolume struct {
	Ref    string `json:"ref"`
	Digest string `json:"digest"`
}

// MountSpec attaches a named volume at a container path.
type MountSpec struct {
	Volume   string `json:"volume"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"read_only,omitempty"`
}

// ProbeSpec selects one process or TCP health check.
type ProbeSpec struct {
	Exec []string `json:"exec,omitzero"`
	TCP  *int     `json:"tcp,omitzero"`
}

const typeWorker = "worker"

//nolint:gochecknoglobals // The fixed table defines the workload types and their defaults.
var defaultRestartPolicies = map[string]RestartPolicy{
	"empty": "", "agent": "", "job": RestartNever, "app": RestartAlways, typeWorker: RestartAlways,
}

// resolve fills in missing type-specific defaults without modifying the input.
func (s SpecDocument) resolve() SpecDocument {
	if s.holding() && len(s.Containers) <= 1 {
		var main ContainerSpec

		main.Name = "main"
		if len(s.Containers) == 1 {
			main = s.Containers[0]
		}

		main.Hold = true
		s.Containers = []ContainerSpec{main}
	}

	s.RestartPolicy = cmp.Or(s.RestartPolicy, defaultRestartPolicies[s.Type])
	s.TerminationGrace = cmp.Or(s.TerminationGrace, "10s")

	if s.DefaultContainer == "" && len(s.Containers) > 0 {
		s.DefaultContainer = s.Containers[0].Name
	}

	return s
}

func (s SpecDocument) holding() bool { return s.Type == "empty" || s.Type == "agent" }
