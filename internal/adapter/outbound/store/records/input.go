// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ClaimedInput returns where the input of a start is, for the worker that has
// claimed it with this reservation in its current run. It returns
// [workload.ErrNoInput] for a start without one. Before the claim, for every
// other sender, and after a stop or the end, it returns
// [workload.ErrInputRefused].
func (s Store) ClaimedInput(
	ctx context.Context, request workload.InputRequest,
) (workload.StoredPart, error) {
	var none workload.StoredPart

	start, startErr := s.database.ID("workload_start", request.StartID)
	holder, holderErr := s.database.ID("worker", request.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return none, err
	}

	var (
		name, nuid, digest sql.NullString
		size               sql.NullInt64
	)

	// One statement checks and reads at one moment.
	err = s.database.DB.QueryRowContext(ctx, `SELECT c.object_name, c.object_nuid, c.size, c.digest
		FROM workload_starts s JOIN workers k ON k.id=s.worker_id
		LEFT JOIN workload_content c ON c.id=s.input_content_id
		WHERE s.id=$1 AND k.id=$2 AND k.removed_at IS NULL AND k.report_run=$3
		AND s.reservation_no=$4 AND s.state='claimed' AND s.stop_requested_at IS NULL`,
		start, holder, request.Run, request.Reservation).Scan(&name, &nuid, &size, &digest)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return none, s.absentOr(ctx, start, workload.ErrInputRefused)
	case err != nil:
		return none, fmt.Errorf("find the input: %w", err)
	case !name.Valid:
		return none, workload.ErrNoInput
	}

	return workload.StoredPart{
		Offset: 0, Size: size.Int64, Digest: digest.String,
		ObjectName: name.String, ObjectNUID: nuid.String,
	}, nil
}
