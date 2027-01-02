// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
	"go.tbhb.dev/afakt/internal/domain/worker"
)

// LabelWorker changes the labels that people set on the worker with this ID, if its
// ETag is still tag, and returns it as it is then.
func (c *Client) LabelWorker(
	ctx context.Context, identifier, tag string, changes []worker.LabelChange,
) (serverv1.Worker, error) {
	patch := make(serverv1.UpdateWorkerRequest, 0, len(changes))

	for _, change := range changes {
		operation := serverv1.WorkerPatch{
			Op: serverv1.WorkerPatchOp(change.Op), Path: "/labels/" + change.Key, Value: nil,
		}
		if change.Op != worker.LabelRemove {
			operation.Value = &change.Value
		}

		patch = append(patch, operation)
	}

	body, err := json.Marshal(patch)
	if err != nil {
		return serverv1.Worker{}, fmt.Errorf("encode the patch: %w", err)
	}

	return c.changeWorker(ctx, http.MethodPatch, workerPath(identifier), tag, body)
}

// CordonWorker closes the worker with this ID to new workloads, or opens it, if its
// ETag is still tag, and returns it as it is then.
func (c *Client) CordonWorker(
	ctx context.Context, identifier, tag string, unschedulable bool,
) (serverv1.Worker, error) {
	action := "/uncordon"
	if unschedulable {
		action = "/cordon"
	}

	return c.changeWorker(ctx, http.MethodPost, workerPath(identifier)+action, tag, nil)
}

// changeWorker sends one change of a worker, and returns the worker of the answer.
func (c *Client) changeWorker(
	ctx context.Context, method, path, tag string, body []byte,
) (serverv1.Worker, error) {
	var changed serverv1.Worker

	ask := call{method, path, body, shortLimit, maxAnswer, true}
	_, err := c.exchange(ctx, ask, tag, &changed)

	return changed, err
}
