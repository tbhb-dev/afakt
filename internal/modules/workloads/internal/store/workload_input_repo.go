// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
)

// ReadInput reads at one moment a start, the row of the request's worker and the
// start's input.
func (s *Store) ReadInput(
	ctx context.Context, request workloads.InputRequest,
) (app.InputRow, error) {
	var none app.InputRow

	start, startErr := s.db.ID("workload_start", request.StartID)
	holder, holderErr := s.db.ID("worker", request.WorkerID)

	err := errors.Join(startErr, holderErr)
	if err != nil {
		return none, err
	}

	var (
		name, nuid, digest sql.NullString
		size               sql.NullInt64
		worker             workerRowScan
	)

	// SQLite numbers the values as they appear, so the worker comes first.
	record, err := s.readStart(ctx,
		", c.object_name, c.object_nuid, c.size, c.digest, "+workerRowColumns,
		append([]any{&name, &nuid, &size, &digest}, worker.targets()...),
		`LEFT JOIN workload_content c ON c.id=s.input_content_id
		LEFT JOIN workers k ON k.id=$1 WHERE s.id=$2`, holder, start)
	if err != nil {
		return none, err
	}

	row := app.InputRow{Start: record, Worker: worker.row(request.WorkerID), Input: nil}
	if name.Valid {
		row.Input = &workloads.StoredPart{
			Offset: 0, Size: size.Int64, Digest: digest.String,
			ObjectName: name.String, ObjectNUID: nuid.String,
		}
	}

	return row, nil
}
