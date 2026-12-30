// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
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

// Preparation returns what a worker needs to prepare the start that it holds with
// this reservation, reserved or claimed. Every other sender, and a start with a
// stop, gets [worker.ErrClaimRefused] before anything of the workload is looked
// at.
func (s Store) Preparation(ctx context.Context, claim worker.Claim) (worker.Preparation, error) {
	var none worker.Preparation

	start, startErr := s.database.ID("workload_start", claim.StartID)
	holder, holderErr := s.database.ID("worker", claim.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return none, err
	}

	var (
		spec, parent string
		digest       sql.NullString
	)

	// One statement checks and reads at one moment.
	err = s.database.DB.QueryRowContext(ctx, `SELECT w.id, w.spec, s.image_digest FROM workload_starts s
		JOIN workloads w ON w.id=s.workload_id JOIN workers k ON k.id=s.worker_id
		WHERE s.id=$1 AND k.id=$2 AND k.removed_at IS NULL AND k.report_run=$3
		AND s.reservation_no=$4 AND s.state IN ('reserved','claimed')
		AND s.stop_requested_at IS NULL`, start, holder, claim.Run, claim.Reservation).
		Scan(&parent, &spec, &digest)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, s.absentOr(ctx, start, worker.ErrClaimRefused)
	case err != nil:
		return none, fmt.Errorf("read what the start needs: %w", err)
	case !digest.Valid:
		return none, worker.ErrImageNotResolved
	}

	var parsed preparedSpec

	// The error of the decoder could quote the spec, which can hold private data.
	if json.Unmarshal([]byte(spec), &parsed) != nil || len(parsed.Containers) == 0 {
		return none, errSpec
	}

	workloadID, err := s.database.PublicID("workload", parent)

	return worker.Preparation{
		WorkloadID: workloadID,
		Image:      parsed.Containers[0].Image, ImageDigest: digest.String,
		VCPUs: parsed.Resources.VCPUs, Memory: parsed.Resources.Memory,
		WorkspaceBytes: 0, ScratchBytes: 0,
	}, errors.Join(err)
}

// absentOr returns [workload.ErrNotFound] for a start that doesn't exist, and
// otherwise the given error.
func (s Store) absentOr(ctx context.Context, start string, otherwise error) error {
	_, err := startWorkload(ctx, s.database.DB, start)
	if errors.Is(err, workload.ErrNotFound) {
		return err
	}

	return errors.Join(err, otherwise)
}
