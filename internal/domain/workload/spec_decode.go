// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// MaxSpecDocumentBytes is the maximum accepted JSON document size.
const MaxSpecDocumentBytes = 1 << 20

const maxSpecList = 128

// DecodeSpecDocument decodes a single caller specification.
func DecodeSpecDocument(data []byte) (SpecDocument, error) {
	var spec SpecDocument
	if len(data) > MaxSpecDocumentBytes {
		return spec, errors.New("specification exceeds byte limit")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&spec); err != nil {
		return SpecDocument{}, fmt.Errorf("decode specification: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return SpecDocument{}, errors.New("unexpected trailing data in specification")
	}
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return SpecDocument{}, errors.New("specification must be an object")
	}
	if err := spec.checkListLimits(); err != nil {
		return SpecDocument{}, err
	}

	return spec, nil
}

func (s SpecDocument) checkListLimits() error {
	for field, count := range map[string]int{
		"volumes": len(s.Volumes), "init_containers": len(s.InitContainers), "containers": len(s.Containers),
	} {
		if count > maxSpecList {
			return fmt.Errorf("%s exceeds list limit", field)
		}
	}
	for _, list := range [][]ContainerSpec{s.InitContainers, s.Containers} {
		for _, container := range list {
			if err := container.checkListLimits(); err != nil {
				return err
			}
		}
	}

	return nil
}

func (c ContainerSpec) checkListLimits() error {
	for field, count := range map[string]int{
		"command": len(c.Command), "args": len(c.Args), "env": len(c.Env),
		"mounts": len(c.Mounts), "ports": len(c.Ports),
	} {
		if count > maxSpecList {
			return fmt.Errorf("container %q: %s exceeds list limit", c.Name, field)
		}
	}
	for _, probe := range []*ProbeSpec{c.StartupProbe, c.ReadinessProbe} {
		if probe != nil && len(probe.Exec) > maxSpecList {
			return fmt.Errorf("container %q: probe.exec exceeds list limit", c.Name)
		}
	}

	return nil
}
