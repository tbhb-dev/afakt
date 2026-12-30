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
)

var errSpec = errors.New("the stored spec of the workload has no image or size")

// preparedSpec has the only parts of a workload's spec that a preparation reads.
type preparedSpec struct {
	Resources struct {
		VCPUs  int    `json:"vcpus"`
		Memory string `json:"memory"`
	} `json:"resources"`
	Containers []struct {
		Image string `json:"image"`
	} `json:"containers"`
}

// ReadPreparation reads at one moment a start, the row of the claim's worker and
// what the start needs.
func (s *Store) ReadPreparation(
	ctx context.Context, claim workloads.Claim,
) (app.PreparationRow, error) {
	var none app.PreparationRow

	start, startErr := s.db.ID("workload_start", claim.StartID)
	holder, holderErr := s.db.ID("worker", claim.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return none, err
	}

	var (
		spec   string
		digest sql.NullString
		worker workerRowScan
	)

	// SQLite numbers the values as they appear, so the worker comes first.
	record, err := s.readStart(ctx, ", w.spec, s.image_digest, "+workerRowColumns,
		append([]any{&spec, &digest}, worker.targets()...),
		`JOIN workloads w ON w.id=s.workload_id LEFT JOIN workers k ON k.id=$1 WHERE s.id=$2`,
		holder, start)
	if err != nil {
		return none, err
	}

	row := app.PreparationRow{
		Start:  record,
		Worker: worker.row(claim.WorkerID),
		Needs: workloads.Preparation{
			WorkloadID:     "",
			Image:          "",
			ImageDigest:    "",
			VCPUs:          0,
			Memory:         "",
			WorkspaceBytes: 0,
			ScratchBytes:   0,
		},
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

	return found, nil
}
