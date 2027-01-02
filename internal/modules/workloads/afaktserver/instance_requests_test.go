// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// The end of an instance that the module stores cuts a request that entered
// through the module.
func TestInstanceRequestCutThroughModule(t *testing.T) {
	t.Parallel()

	module, _ := run(
		t, slog.New(slog.DiscardHandler),
		secretstest.NewWorkloadGrants(), t.TempDir(), noSignatures(), nil,
	)

	record, _, err := module.CreateWorkload(t.Context(), workloads.CreateWorkloadRequest{
		ProjectID: "", Name: "demo", RequestKey: "key", TTL: time.Hour,
		Spec: workloads.JobSpec{
			Type: jobType, Resources: workloads.JobResources{VCPUs: 2, Memory: "8GiB"},
			Containers: []workloads.JobContainer{{
				Name: mainContainer, Image: image, Command: []string{"true"},
				Stdin: false, StdinContent: nil,
			}},
			LLMProfile: "", Credentials: nil, Workspace: nil,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, done := module.EnterRequest(t.Context(), record.FirstInstanceID)
	defer done()

	err = module.StopInstance(t.Context(), record.ID, record.FirstInstanceID, time.Second)
	if err != nil {
		t.Fatal(err)
	}

	cause := context.Cause(ctx)
	if !errors.Is(cause, workloads.ErrInstanceEnded) {
		t.Errorf("the request outlives its instance, with the cause %v", cause)
	}
}
