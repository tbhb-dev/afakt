// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"database/sql"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/database"
)

// instanceOutputColumns are the instance's own mark of missing output, then what the
// joins of its streams have, in the order of targets.
const instanceOutputColumns = `s.is_output_missing,
	o.complete_size, o.expected_size, o.is_missing, o.sealed_at,
	e.complete_size, e.expected_size, e.is_missing, e.sealed_at`

// streamStatus reads one stream. All of it is NULL for a stream without a row.
type streamStatus struct {
	size, expected sql.NullInt64
	missing        sql.NullBool
	sealed         database.Time
}

func (s *streamStatus) targets() []any {
	return []any{&s.size, &s.expected, &s.missing, &s.sealed}
}

func (s *streamStatus) output() workloads.Output {
	output := workloads.Output{
		Size: s.size.Int64, Expected: nil,
		Missing: s.missing.Bool, Sealed: !s.sealed.IsZero(),
	}
	if s.expected.Valid {
		output.Expected = &s.expected.Int64
	}

	return output
}
