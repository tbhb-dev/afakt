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

// OutputParts returns a stream of a start in the project, with the parts that
// have bytes of the query's range, in order. One statement reads them, so they
// never mix two moments.
func (s Store) OutputParts(
	ctx context.Context, query workload.OutputQuery,
) (workload.Output, []workload.StoredPart, error) {
	const read = `SELECT o.complete_size, o.expected_size, o.is_missing, o.sealed_at,
		p.part_offset, p.size, p.digest, c.object_name, c.object_nuid
		FROM workload_starts s
		LEFT JOIN workload_outputs o ON o.start_id=s.id AND o.stream=$4
		LEFT JOIN workload_output_parts p ON p.start_id=s.id AND p.stream=$4
			AND p.part_offset<$5 AND p.part_offset+p.size>$6
		LEFT JOIN workload_content c ON c.id=p.content_id
		WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3
		ORDER BY p.part_offset`

	var output workload.Output

	project, projectErr := s.database.ID("project", query.ProjectID)
	parent, parentErr := s.database.ID("workload", query.WorkloadID)
	start, startErr := s.database.ID("workload_start", query.StartID)

	err := errors.Join(projectErr, parentErr, startErr)
	if err != nil {
		return output, nil, err
	}

	rows, err := s.database.DB.QueryContext(ctx, read, project, parent, start, string(query.Stream),
		query.Offset+query.Size, query.Offset)
	if err != nil {
		return output, nil, fmt.Errorf("read output: %w", err)
	}

	defer func() { _ = rows.Close() }()

	return scanOutput(rows)
}

// scanOutput reads the rows of OutputParts: the stream, each with one part or none.
func scanOutput(rows *sql.Rows) (workload.Output, []workload.StoredPart, error) {
	var (
		output workload.Output
		parts  []workload.StoredPart
		found  bool
	)

	for rows.Next() {
		var (
			stream             streamStatus
			offset, size       sql.NullInt64
			digest, name, nuid sql.NullString
		)

		err := rows.Scan(append(stream.targets(), &offset, &size, &digest, &name, &nuid)...)
		if err != nil {
			return output, nil, fmt.Errorf("read output: %w", err)
		}

		output, found = stream.output(), true

		if offset.Valid {
			parts = append(parts, workload.StoredPart{
				Offset: offset.Int64, Size: size.Int64, Digest: digest.String,
				ObjectName: name.String, ObjectNUID: nuid.String,
			})
		}
	}

	err := rows.Err()
	if err == nil && !found {
		err = workload.ErrNotFound
	}

	return output, parts, errors.Join(err)
}
