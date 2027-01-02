// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// unlisted is a store that can't read the workers, and counts what it records.
type unlisted struct {
	*memory

	created *int
}

func (unlisted) ListWorkers(context.Context) ([]workloads.WorkerRecord, error) {
	return nil, io.ErrClosedPipe
}

func (u unlisted) CreateWorkload(
	context.Context, workloads.WorkloadRecord, workloads.Instance, string,
) (workloads.CreatedWorkload, error) {
	*u.created++

	return workloads.CreatedWorkload{WorkloadID: "", InstanceID: "", WeakerIsolation: ""}, nil
}

// Safety: a create that can't tell whether a worker has weaker isolation records
// nothing, so that no workload runs without the warning.
func TestCreateWithoutWorkersRecordsNothing(t *testing.T) {
	t.Parallel()

	var request workloads.CreateWorkloadRequest

	request.TTL, request.RequestKey = time.Hour, "key"
	request.Spec.Type = jobType
	request.Spec.Resources.VCPUs, request.Spec.Resources.Memory = 1, "1GiB"
	request.Spec.Containers = []workloads.JobContainer{{
		Name: "main", Command: nil,
		Image: "example.test/job@sha256:" +
			"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
		Stdin:        false,
		StdinContent: nil,
	}}

	created := 0

	_, err := reportService(unlisted{newMemory(), &created}).CreateWorkload(t.Context(), request)
	if !errors.Is(err, io.ErrClosedPipe) || created != 0 {
		t.Errorf("CreateWorkload() = %v, recorded %d", err, created)
	}
}
