// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// ResolvedSpec is a checked specification with its defaults filled in. Only
// [ResolveSpecDocument] makes one that holds a specification.
type ResolvedSpec struct{ data string }

// ResolveSpecDocument decodes a caller specification, fills in its defaults and
// checks what it means. A document that doesn't decode returns that error
// alone. Otherwise the error names every problem by the path of its field.
func ResolveSpecDocument(data []byte) (ResolvedSpec, error) {
	spec, err := DecodeSpecDocument(data)
	if err != nil {
		return ResolvedSpec{}, err
	}

	spec = spec.resolve()

	err = spec.check()
	if err != nil {
		return ResolvedSpec{}, err
	}

	encoded, err := json.Marshal(spec)
	if err != nil {
		return ResolvedSpec{}, fmt.Errorf("encode specification: %w", err)
	}

	// Defaults add to the document, and the result must still decode.
	_, err = DecodeSpecDocument(encoded)
	if err != nil {
		return ResolvedSpec{}, fmt.Errorf("resolved specification: %w", err)
	}

	return ResolvedSpec{data: string(encoded)}, nil
}

// Document returns a copy of the specification. It's empty for the zero value.
func (r ResolvedSpec) Document() SpecDocument {
	spec, _ := DecodeSpecDocument([]byte(r.data))

	return spec
}

// MarshalJSON encodes the specification.
func (r ResolvedSpec) MarshalJSON() ([]byte, error) { return []byte(r.data), nil }

const (
	maxSpecVCPUs    = 1024
	maxSpecMemory   = 1 << 40
	maxSpecDuration = 365 * 24 * time.Hour
	maxSpecPort     = 65535
)

var (
	dnsLabel   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	memorySize = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(B|KiB|MiB|GiB|TiB)$`)
)

// check reports the semantic problems in a specification with its defaults.
func (s SpecDocument) check() error {
	problems := specProblems{}

	_, known := defaultRestartPolicies[s.Type]
	problems.require(known, "/type", "unknown type")
	problems.require(len(s.Containers) > 0, "/containers", "requires a main container")
	single := s.holding() || s.Type == "worker"
	problems.require(
		!single || len(s.Containers) <= 1,
		"/containers",
		"requires one main container",
	)
	problems.policy(s.RestartPolicy, "/restart_policy")
	problems.duration(s.TerminationGrace, "/termination_grace")
	problems.duration(s.ActiveDeadline, "/active_deadline")

	if s.Lease != nil {
		problems.duration(s.Lease.TTL, "/lease/ttl")
		problems.duration(s.Lease.IdleTimeout, "/lease/idle_timeout")
	}

	if s.Resources != nil {
		problems.limits(s.Resources.ContainerLimits, "/resources")
		knownArch := slices.Contains([]string{"", "arm64", "amd64"}, s.Resources.Arch)
		problems.require(knownArch, "/resources/arch", "unknown architecture")
	}

	volumes := problems.volumes(s.Volumes)
	names := make(map[string]bool)
	problems.containers(s.Containers, "/containers", s.holding(), volumes, names)
	isMain := s.DefaultContainer == "" || names[s.DefaultContainer]
	problems.require(isMain, "/default_container", "unknown main container")
	problems.containers(s.InitContainers, "/init_containers", false, volumes, names)

	return errors.Join(problems...)
}

func (p *specProblems) duration(value, field string) {
	d, err := time.ParseDuration(value)
	valid := value == "" || (err == nil && d > 0 && d <= maxSpecDuration)
	p.require(valid, field, "must be a duration of more than 0 and at most 365 days")
}

func (p *specProblems) limits(limits ContainerLimits, field string) {
	validCPU := limits.VCPUs == nil || (*limits.VCPUs > 0 && *limits.VCPUs <= maxSpecVCPUs)
	p.require(validCPU, field+"/vcpus", "must be from 1 to 1024")

	validSize := limits.Memory == "" || validMemory(limits.Memory)
	p.require(validSize, field+"/memory", "must be a size from 1B to 1TiB")
}

func validMemory(value string) bool {
	parts := memorySize.FindStringSubmatch(value)
	if parts == nil {
		return false
	}

	amount, err := strconv.ParseFloat(parts[1], 64)
	// Each successive binary unit is 2^10 times the previous one.
	unit := strings.IndexByte("BKMGT", parts[2][0])
	size := math.Ldexp(amount, unit*10) //nolint:mnd // Binary unit exponent.

	return err == nil && size >= 1 && size <= maxSpecMemory
}

func (p *specProblems) policy(policy RestartPolicy, field string) {
	allowed := []RestartPolicy{"", RestartNever, RestartOnFailure, RestartAlways}
	p.require(slices.Contains(allowed, policy), field, "unknown policy")
}

func (p *specProblems) name(names map[string]bool, name, field string) {
	p.require(dnsLabel.MatchString(name), field, "must be a DNS label")
	p.require(!names[name], field, "duplicate name")
	names[name] = true
}

func (p *specProblems) volumes(list []VolumeSpec) map[string]bool {
	names := make(map[string]bool)

	for i, volume := range list {
		field := fmt.Sprintf("/volumes/%d", i)
		p.name(names, volume.Name, field+"/name")

		sources := 0

		for _, set := range []bool{
			volume.Workspace != nil, volume.RunFiles != nil, volume.Home != nil,
			volume.Scratch != nil, volume.Image != nil,
		} {
			if set {
				sources++
			}
		}

		p.require(sources == 1, field, "requires one source")
	}

	return names
}

func (p *specProblems) containers(
	list []ContainerSpec,
	field string,
	mayHold bool,
	volumes, names map[string]bool,
) {
	for i, spec := range list {
		base := fmt.Sprintf("%s/%d", field, i)
		p.name(names, spec.Name, base+"/name")
		p.require(
			mayHold || !spec.Hold,
			base+"/hold",
			"only for the main container of an empty or agent workload",
		)
		p.container(spec, base, volumes)
	}
}

func (p *specProblems) container(container ContainerSpec, field string, volumes map[string]bool) {
	p.policy(container.RestartPolicy, field+"/restart_policy")
	validUser := slices.Contains([]string{"", "image", "run", "root"}, container.User)
	p.require(validUser, field+"/user", "unknown user")

	validDir := container.WorkingDir == "" || validSpecPath(container.WorkingDir)
	p.require(validDir, field+"/working_dir", "invalid path")

	if container.Resources != nil {
		p.limits(*container.Resources, field+"/resources")
	}

	for i, port := range container.Ports {
		p.require(validPort(port), fmt.Sprintf("%s/ports/%d", field, i), "invalid port")
	}

	p.probe(container.StartupProbe, field+"/startup_probe")
	p.probe(container.ReadinessProbe, field+"/readiness_probe")
	p.mounts(container.Mounts, field+"/mounts", volumes)
}

func validSpecPath(value string) bool {
	return (path.IsAbs(value) || strings.HasPrefix(value, "~/")) &&
		!strings.ContainsRune(value, 0) && !slices.Contains(strings.Split(value, "/"), "..")
}

func (p *specProblems) mounts(list []MountSpec, field string, volumes map[string]bool) {
	paths := make(map[string]bool)

	for i, m := range list {
		base := fmt.Sprintf("%s/%d", field, i)
		p.require(volumes[m.Volume], base+"/volume", "unknown volume")
		p.require(validSpecPath(m.Path), base+"/path", "invalid path")
		clean := path.Clean(m.Path)
		p.require(!paths[clean], base+"/path", "duplicate mount path")
		paths[clean] = true
	}
}

func validPort(port int) bool { return port > 0 && port <= maxSpecPort }

func (p *specProblems) probe(probe *ProbeSpec, field string) {
	if probe != nil {
		p.require(
			(probe.Exec != nil) != (probe.TCP != nil),
			field,
			"requires exactly one of exec and tcp",
		)
		p.require(probe.Exec == nil || len(probe.Exec) > 0, field+"/exec", "empty command")
		p.require(probe.TCP == nil || validPort(*probe.TCP), field+"/tcp", "invalid port")
	}
}
