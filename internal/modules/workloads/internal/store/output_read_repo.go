// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// OutputParts returns a stream of an instance in the project, with the parts that
// have bytes of the query's range, in order. One statement reads them, so they
// never mix two moments.
func (s *Store) OutputParts(
	ctx context.Context, query workloads.OutputQuery,
) (workloads.Output, []workloads.StoredPart, error) {
	const read = `SELECT o.complete_size, o.expected_size, o.is_missing, o.sealed_at,
		p.part_offset, p.size, p.digest, c.object_name, c.object_nuid
		FROM workload_instances s
		LEFT JOIN workload_outputs o ON o.instance_id=s.id AND o.stream=$4
		LEFT JOIN workload_output_parts p ON p.instance_id=s.id AND p.stream=$4
			AND p.part_offset<$5 AND p.part_offset+p.size>$6
		LEFT JOIN workload_content c ON c.id=p.content_id
		WHERE s.project_id=$1 AND s.workload_id=$2 AND s.id=$3
		ORDER BY p.part_offset`

	var output workloads.Output

	project, projectErr := s.db.ID("project", query.ProjectID)
	parent, parentErr := s.db.ID("workload", query.WorkloadID)
	instance, instanceErr := s.db.ID("workload_instance", query.InstanceID)

	err := errors.Join(projectErr, parentErr, instanceErr)
	if err != nil {
		return output, nil, err
	}

	var (
		parts []workloads.StoredPart
		found bool
	)

	err = s.each(ctx, func(rows *sql.Rows) error {
		var (
			stream             streamStatus
			offset, size       sql.NullInt64
			digest, name, nuid sql.NullString
		)

		err := rows.Scan(append(stream.targets(), &offset, &size, &digest, &name, &nuid)...)
		if err != nil {
			return fmt.Errorf("read output: %w", err)
		}

		output, found = stream.output(), true

		if offset.Valid {
			parts = append(parts, workloads.StoredPart{
				Offset: offset.Int64, Size: size.Int64, Digest: digest.String,
				ObjectName: name.String, ObjectNUID: nuid.String,
			})
		}

		return nil
	}, read, project, parent, instance, string(query.Stream), query.Offset+query.Size, query.Offset)
	if err == nil && !found {
		err = workloads.ErrWorkloadNotFound
	}

	return output, parts, err
}
