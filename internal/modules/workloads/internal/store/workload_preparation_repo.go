// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
)

var errSpec = errors.New("the stored spec of the workload has no image or size")

// preparedSpec has the only parts of a workload's spec that a preparation reads.
type preparedSpec struct {
	Resources struct {
		VCPUs  int                `json:"vcpus"`
		Memory string             `json:"memory"`
		Disks  workloads.JobDisks `json:"disks"`
	} `json:"resources"`
	Containers []struct {
		Image string `json:"image"`
	} `json:"containers"`
}

// ReadPreparation reads at one moment an instance, the row of the claim's worker and
// what the instance needs.
func (s *Store) ReadPreparation(
	ctx context.Context, claim workloads.Claim,
) (app.PreparationRow, error) {
	var none app.PreparationRow

	instance, instanceErr := s.db.ID("workload_instance", claim.InstanceID)
	holder, holderErr := s.db.ID("worker", claim.WorkerID)

	err := errors.Join(instanceErr, holderErr)
	if err != nil {
		return none, err
	}

	var (
		spec   string
		digest sql.NullString
		worker workerRowScan
	)

	// SQLite numbers the values as they appear, so the worker comes first.
	record, err := s.readInstance(ctx, ", w.spec, s.image_digest, "+workerRowColumns,
		append([]any{&spec, &digest}, worker.targets()...),
		`JOIN workloads w ON w.id=s.workload_id LEFT JOIN workers k ON k.id=$1 WHERE s.id=$2`,
		holder, instance)
	if err != nil {
		return none, err
	}

	var empty workloads.Preparation

	row := app.PreparationRow{
		Instance:   record,
		Worker:     worker.row(claim.WorkerID),
		Needs:      empty,
		Unreadable: nil,
	}
	row.Needs, row.Unreadable = needs(spec)
	row.Needs.ImageDigest = digest.String

	return row, nil
}

// needs reads the image and the size of a workload's spec.
func needs(spec string) (workloads.Preparation, error) {
	var (
		found  workloads.Preparation
		parsed preparedSpec
	)

	// The error of the decoder could quote the spec, which can hold private data.
	if json.Unmarshal([]byte(spec), &parsed) != nil || len(parsed.Containers) == 0 {
		return found, errSpec
	}

	found.Image = parsed.Containers[0].Image
	found.VCPUs, found.Memory = parsed.Resources.VCPUs, parsed.Resources.Memory

	workspace, workspaceErr := bytesize.ParseBytes(parsed.Resources.Disks.Workspace)

	scratch, scratchErr := bytesize.ParseBytes(parsed.Resources.Disks.Scratch)
	if errors.Join(workspaceErr, scratchErr) != nil || workspace <= 0 || scratch <= 0 {
		return found, errSpec
	}

	found.WorkspaceBytes, found.ScratchBytes = workspace, scratch

	return found, nil
}
