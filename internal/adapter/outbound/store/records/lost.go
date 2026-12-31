// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/worker"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// absentStart is a claimed start that a report leaves out.
type absentStart struct{ key, parent string }

// lose ends a start that its worker no longer has. An outcome that's already
// known stays, and nobody learns whether the command ran. What a stream still
// waited for is missing. No file is deleted.
// The reason, if there is one, counts only with a new outcome.
func (s Store) lose(
	ctx context.Context, transaction *sql.Tx, start absentStart, reason string,
) error {
	err := s.lockWorkload(ctx, transaction, start.parent)
	if err != nil {
		return err
	}

	locked, _, _, err := s.lockStart(ctx, transaction, start.key)
	if err != nil || locked.state != workload.StartClaimed {
		return err
	}

	for _, stream := range []workload.Stream{workload.Stdout, workload.Stderr} {
		err = s.breakStream(ctx, transaction, start.key, stream)
		if err != nil {
			return err
		}
	}

	_, err = transaction.ExecContext(ctx, `UPDATE workload_starts SET state='ended',
		outcome=coalesce(outcome, $2), reason=CASE WHEN outcome IS NULL THEN $4 ELSE reason END,
		ended_at=$3, revision=revision+1 WHERE id=$1`,
		start.key, worker.Lost, s.database.TimeValue(time.Now()), dialect.Optional(reason))
	if err != nil {
		return fmt.Errorf("end the lost start: %w", err)
	}

	return nil
}

// breakStream seals a stream that's still open, as one that misses something.
func (s Store) breakStream(
	ctx context.Context, transaction *sql.Tx, start string, stream workload.Stream,
) error {
	result, err := transaction.ExecContext(ctx, `INSERT INTO workload_outputs
		(start_id, stream, complete_size, is_missing, sealed_at) VALUES ($1, $2, 0, true, $3)
		ON CONFLICT (start_id, stream) DO UPDATE SET is_missing=true,
		sealed_at=excluded.sealed_at WHERE workload_outputs.sealed_at IS NULL`,
		start, string(stream), s.database.TimeValue(time.Now()))
	if err != nil {
		return fmt.Errorf("close a lost stream: %w", err)
	}

	changed, err := result.RowsAffected()
	if err != nil || changed == 0 {
		return errors.Join(err)
	}

	return markMissing(ctx, transaction, start, stream)
}
