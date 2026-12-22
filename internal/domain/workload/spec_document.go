// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

// SpecDocument describes a workload as submitted by a caller.
type SpecDocument struct {
	Type             string          `json:"type"`
	Resources        *SpecResources  `json:"resources,omitempty"`
	Lease            *SpecLease      `json:"lease,omitempty"`
	RestartPolicy    RestartPolicy   `json:"restart_policy,omitempty"`
	TerminationGrace string          `json:"termination_grace,omitempty"`
	ActiveDeadline   string          `json:"active_deadline,omitempty"`
	DefaultContainer string          `json:"default_container,omitempty"`
	Volumes          []VolumeSpec    `json:"volumes,omitempty"`
	InitContainers   []ContainerSpec `json:"init_containers,omitempty"`
	Containers       []ContainerSpec `json:"containers,omitempty"`
}

// SpecResources selects the VM capacity.
type SpecResources struct {
	VCPUs  *int   `json:"vcpus,omitempty"`
	Memory string `json:"memory,omitempty"`
	Arch   string `json:"arch,omitempty"`
}

// SpecLease sets workload lifetime limits.
type SpecLease struct {
	TTL         string `json:"ttl,omitempty"`
	IdleTimeout string `json:"idle_timeout,omitempty"`
}

// RestartPolicy controls process restarts.
type RestartPolicy string

const (
	RestartNever     RestartPolicy = "never"
	RestartOnFailure RestartPolicy = "on-failure"
	RestartAlways    RestartPolicy = "always"
)

// ContainerSpec describes a process and its container.
type ContainerSpec struct {
	Name           string           `json:"name"`
	Image          string           `json:"image,omitempty"`
	Command        []string         `json:"command,omitempty"`
	Args           []string         `json:"args,omitempty"`
	Hold           bool             `json:"hold,omitempty"`
	Env            []string         `json:"env,omitempty"`
	WorkingDir     string           `json:"working_dir,omitempty"`
	TTY            bool             `json:"tty,omitempty"`
	Stdin          bool             `json:"stdin,omitempty"`
	User           string           `json:"user,omitempty"`
	Mounts         []MountSpec      `json:"mounts,omitempty"`
	Ports          []int            `json:"ports,omitempty"`
	RestartPolicy  RestartPolicy    `json:"restart_policy,omitempty"`
	StartupProbe   *ProbeSpec       `json:"startup_probe,omitempty"`
	ReadinessProbe *ProbeSpec       `json:"readiness_probe,omitempty"`
	Resources      *ContainerLimits `json:"resources,omitempty"`
}

// IsSidecar identifies an init container that runs alongside main containers.
func (c ContainerSpec) IsSidecar() bool { return c.RestartPolicy == RestartAlways }

// ContainerLimits sets optional limits inside the guest.
type ContainerLimits struct {
	VCPUs  *int   `json:"vcpus,omitempty"`
	Memory string `json:"memory,omitempty"`
}

// VolumeSpec selects exactly one volume source.
type VolumeSpec struct {
	Name      string       `json:"name"`
	Workspace *struct{}    `json:"workspace,omitempty"`
	RunFiles  *struct{}    `json:"run_files,omitempty"`
	Home      *struct{}    `json:"home,omitempty"`
	Scratch   *struct{}    `json:"scratch,omitempty"`
	Image     *ImageVolume `json:"image,omitempty"`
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
	Exec []string `json:"exec,omitempty"`
	TCP  *int     `json:"tcp,omitempty"`
}

// Resolve fills in missing type-specific defaults without modifying the input.
func (s SpecDocument) Resolve() SpecDocument {
	switch s.Type {
	case "empty", "agent":
		s.Containers = append([]ContainerSpec(nil), s.Containers...)
		if len(s.Containers) == 0 {
			s.Containers = []ContainerSpec{{Name: "main"}}
		}
		if len(s.Containers) == 1 {
			s.Containers[0].Hold = true
		}
	case "job":
		if s.RestartPolicy == "" {
			s.RestartPolicy = RestartNever
		}
	case "app", "worker":
		if s.RestartPolicy == "" {
			s.RestartPolicy = RestartAlways
		}
	}
	if s.TerminationGrace == "" {
		s.TerminationGrace = "10s"
	}
	if s.DefaultContainer == "" && len(s.Containers) > 0 {
		s.DefaultContainer = s.Containers[0].Name
	}

	return s
}
