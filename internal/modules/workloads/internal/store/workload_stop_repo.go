// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"fmt"
)

// NextControl hands out the next control number of a locked worker. Claims and
// stops share one sequence.
func (s *Store) NextControl(ctx context.Context, workerID string) (int64, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return 0, err
	}

	var number int64

	err = s.scan(ctx, []any{&number},
		"UPDATE workers SET control_no=control_no+1 WHERE id=$1 RETURNING control_no", key)
	if err != nil {
		return 0, fmt.Errorf("number the worker's next instruction: %w", err)
	}

	return number, nil
}
