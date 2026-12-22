// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"encoding/json/v2"
	"errors"
	"fmt"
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

type specProblems []error

func (p *specProblems) require(valid bool, field, message string) {
	if !valid {
		*p = append(*p, Error(field+": "+message))
	}
}
