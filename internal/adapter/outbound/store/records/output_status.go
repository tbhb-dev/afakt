// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"database/sql"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/dialect"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// startOutputColumns are the start's own mark of missing output, then what the
// joins of its streams have, in the order of targets.
const startOutputColumns = `is_output_missing,
	o.complete_size, o.expected_size, o.is_missing, o.sealed_at,
	e.complete_size, e.expected_size, e.is_missing, e.sealed_at`

// streamStatus reads one stream. All of it is NULL for a stream without a row.
type streamStatus struct {
	size, expected sql.NullInt64
	missing        sql.NullBool
	sealed         dialect.Time
}

func (s *streamStatus) targets() []any {
	return []any{&s.size, &s.expected, &s.missing, &s.sealed}
}

func (s *streamStatus) output() workload.Output {
	output := workload.Output{
		Size: s.size.Int64, Expected: nil,
		Missing: s.missing.Bool, Sealed: !s.sealed.IsZero(),
	}
	if s.expected.Valid {
		output.Expected = &s.expected.Int64
	}

	return output
}
