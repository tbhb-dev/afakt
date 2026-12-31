// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var errUnreadableSpec = errors.New("the stored spec of the workload is invalid")

// ReadCurrentInstance reads the instance with this number if its tokens still
// count. It's one statement, which finds the instance by the key of its workload
// and number.
func (s *Store) ReadCurrentInstance(
	ctx context.Context, workloadID string, number int64,
) (workloads.CurrentInstance, error) {
	var (
		none               workloads.CurrentInstance
		key, project, spec string
		asked              workloads.JobSpec
		stopped            bool
		profile            sql.NullString
	)

	parent, err := s.db.ID("workload", workloadID)
	if err != nil {
		return none, workloads.ErrInstanceNotCurrent
	}

	err = s.scan(ctx, []any{&key, &project, &spec, &stopped, &profile}, `SELECT s.id, s.project_id,
		w.spec, s.stop_requested_at IS NOT NULL, s.llm_profile
		FROM workload_instances s JOIN workers k ON k.id=s.worker_id
		JOIN workloads w ON w.id=s.workload_id
		WHERE s.workload_id=$1 AND s.number=$2 AND s.state='claimed' AND k.removed_at IS NULL
		AND NOT EXISTS (SELECT 1 FROM workload_instances n
			WHERE n.workload_id=s.workload_id AND n.number>s.number)`, parent, number)
	if errors.Is(err, sql.ErrNoRows) {
		return none, workloads.ErrInstanceNotCurrent
	}

	if err != nil {
		return none, fmt.Errorf("read the current instance: %w", err)
	}

	// The spec holds private commands, so no error here quotes it.
	if json.Unmarshal([]byte(spec), &asked) != nil {
		return none, errUnreadableSpec
	}

	instanceID, instanceErr := s.db.PublicID("workload_instance", key)
	projectID, projectErr := s.db.PublicID("project", project)

	return workloads.CurrentInstance{
		ID: instanceID, ProjectID: projectID, LLMProfile: profile.String,
		Stopped: stopped, Credentials: asked.Credentials,
	}, errors.Join(instanceErr, projectErr)
}
