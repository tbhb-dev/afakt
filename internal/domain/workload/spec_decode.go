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

// MaxSpecDocumentBytes is the maximum accepted JSON document size.
const MaxSpecDocumentBytes = 1 << 20

const maxSpecList = 128

// DecodeSpecDocument decodes a single caller specification.
func DecodeSpecDocument(data []byte) (SpecDocument, error) {
	var spec *SpecDocument

	if len(data) > MaxSpecDocumentBytes {
		return SpecDocument{}, Error("specification exceeds byte limit")
	}

	err := json.Unmarshal(data, &spec, json.RejectUnknownMembers(true))
	if err != nil {
		return SpecDocument{}, fmt.Errorf("decode specification: %w", err)
	}

	if spec == nil {
		return SpecDocument{}, Error("specification must be an object")
	}

	err = spec.checkListLimits()
	if err != nil {
		return SpecDocument{}, err
	}

	return *spec, nil
}

func (s SpecDocument) checkListLimits() error {
	problems := specProblems{}
	problems.listLimit(len(s.Volumes), "volumes")

	for _, group := range []struct {
		field string
		list  []ContainerSpec
	}{{"init_containers", s.InitContainers}, {"containers", s.Containers}} {
		problems.listLimit(len(group.list), group.field)

		for i, container := range group.list {
			base := fmt.Sprintf("%s[%d]", group.field, i)
			problems.listLimit(len(container.Command), base+".command")
			problems.listLimit(len(container.Args), base+".args")
			problems.listLimit(len(container.Env), base+".env")
			problems.listLimit(len(container.Mounts), base+".mounts")
			problems.listLimit(len(container.Ports), base+".ports")

			if container.StartupProbe != nil {
				problems.listLimit(len(container.StartupProbe.Exec), base+".startup_probe.exec")
			}

			if container.ReadinessProbe != nil {
				problems.listLimit(len(container.ReadinessProbe.Exec), base+".readiness_probe.exec")
			}
		}
	}

	return errors.Join(problems...)
}

func (p *specProblems) listLimit(count int, field string) {
	p.require(count <= maxSpecList, field, "exceeds list limit")
}

const (
	maxSpecVCPUs    = 1024
	maxSpecMemory   = 1 << 40
	maxSpecDuration = 365 * 24 * time.Hour
)

var (
	dnsLabel   = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
	memorySize = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(B|KiB|MiB|GiB|TiB)$`)
)

type specProblems []error

func (p *specProblems) require(valid bool, field, message string) {
	if !valid {
		*p = append(*p, Error(field+": "+message))
	}
}

// Validate reports all semantic problems in a resolved specification.
func (s SpecDocument) Validate() error {
	problems := specProblems{}

	holding := s.holding()
	_, known := defaultRestartPolicies[s.Type]
	problems.require(known, "type", "unknown type")
	problems.require(len(s.Containers) > 0, "containers", "requires a main container")
	single := holding || s.Type == "worker"
	problems.require(!single || len(s.Containers) == 1, "containers", "requires one main container")
	problems.policy(s.RestartPolicy, "restart_policy")
	problems.duration(s.TerminationGrace, "termination_grace")
	problems.duration(s.ActiveDeadline, "active_deadline")

	if s.Lease != nil {
		problems.duration(s.Lease.TTL, "lease.ttl")
		problems.duration(s.Lease.IdleTimeout, "lease.idle_timeout")
	}

	if s.Resources != nil {
		problems.resources(s.Resources.VCPUs, s.Resources.Memory, "resources")
		knownArch := slices.Contains([]string{"", "arm64", "amd64"}, s.Resources.Arch)
		problems.require(knownArch, "resources.arch", "unknown architecture")
	}

	volumes := problems.volumes(s.Volumes)
	names := make(map[string]bool)
	problems.containers(s.Containers, "containers", holding, volumes, names)
	problems.require(names[s.DefaultContainer], "default_container", "unknown main container")
	problems.containers(s.InitContainers, "init_containers", false, volumes, names)

	return errors.Join(s.checkListLimits(), errors.Join(problems...))
}

func (p *specProblems) duration(value, field string) {
	d, err := time.ParseDuration(value)
	valid := value == "" || (err == nil && d > 0 && d <= maxSpecDuration)
	p.require(valid, field, "must be in (0, 365 days]")
}

func (p *specProblems) resources(cpus *int, memory, field string) {
	p.require(cpus == nil || (*cpus > 0 && *cpus <= maxSpecVCPUs), field+".vcpus", "must be in [1, 1024]")

	p.require(memory == "" || validMemory(memory), field+".memory", "must be in [1 B, 1 TiB]")
}

func validMemory(value string) bool {
	parts := memorySize.FindStringSubmatch(value)
	if parts == nil {
		return false
	}

	amount, err := strconv.ParseFloat(parts[1], 64)
	// Each successive binary unit is 2^10 times the previous one.
	unit := strings.IndexByte("BKMGT", parts[2][0])
	bytes := math.Ldexp(amount, unit*10) //nolint:mnd // Binary unit exponent.

	return err == nil && bytes >= 1 && bytes <= maxSpecMemory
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
		field := fmt.Sprintf("volumes[%d]", i)
		p.name(names, volume.Name, field+".name")

		sources := []bool{
			volume.Workspace != nil, volume.RunFiles != nil, volume.Home != nil,
			volume.Scratch != nil, volume.Image != nil,
		}
		first := slices.Index(sources, true)
		p.require(
			first >= 0 && !slices.Contains(sources[first+1:], true),
			field,
			"requires one source",
		)
		p.require(volume.Image == nil || volume.Image.Ref != "", field+".image.ref", "required")
	}

	return names
}

func (p *specProblems) containers(
	list []ContainerSpec,
	field string,
	hold bool,
	vols, seen map[string]bool,
) {
	for i, c := range list {
		base := fmt.Sprintf("%s[%d]", field, i)
		p.name(seen, c.Name, base+".name")
		p.require(c.Hold == hold, base+".hold", "invalid hold for workload type")
		p.container(c, base, vols)
	}
}

func (p *specProblems) container(container ContainerSpec, field string, volumes map[string]bool) {
	p.policy(container.RestartPolicy, field+".restart_policy")
	validUser := slices.Contains([]string{"", "image", "run", "root"}, container.User)
	p.require(validUser, field+".user", "unknown user")

	validDir := container.WorkingDir == "" || validSpecPath(container.WorkingDir)
	p.require(validDir, field+".working_dir", "invalid path")

	if container.Resources != nil {
		p.resources(container.Resources.VCPUs, container.Resources.Memory, field+".resources")
	}

	for i, port := range container.Ports {
		p.require(validPort(port), fmt.Sprintf("%s.ports[%d]", field, i), "invalid port")
	}

	p.probe(container.StartupProbe, field+".startup_probe")
	p.probe(container.ReadinessProbe, field+".readiness_probe")
	p.mounts(container.Mounts, field+".mounts", volumes)
}

func validSpecPath(value string) bool {
	return (path.IsAbs(value) || strings.HasPrefix(value, "~/")) &&
		!strings.ContainsRune(value, 0) && !strings.Contains("/"+value+"/", "/../")
}

func (p *specProblems) mounts(list []MountSpec, field string, volumes map[string]bool) {
	paths := make(map[string]bool)

	for i, m := range list {
		base := fmt.Sprintf("%s[%d]", field, i)
		p.require(volumes[m.Volume], base+".volume", "unknown volume")
		p.require(validSpecPath(m.Path), base+".path", "invalid path")
		clean := path.Clean(m.Path)
		p.require(!paths[clean], base+".path", "duplicate mount path")
		paths[clean] = true
	}
}

func validPort(port int) bool { return port > 0 && port <= 65535 }

func (p *specProblems) probe(probe *ProbeSpec, field string) {
	if probe != nil {
		p.require((probe.Exec != nil) != (probe.TCP != nil), field, "requires exec or tcp")
		p.require(probe.Exec == nil || len(probe.Exec) > 0, field+".exec", "empty command")
		p.require(probe.TCP == nil || validPort(*probe.TCP), field+".tcp", "invalid port")
	}
}
