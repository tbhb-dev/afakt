// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/remove"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

// server asks the server's API of workers what the commands ask. Its failures have the
// codes that a command compares.
type server struct{ api *workers.ClientWithResponses }

func connect(client func() (*sdk.Client, error)) (server, error) {
	through, err := client()
	if err != nil {
		return server{api: nil}, errors.Join(err)
	}

	api, err := workers.NewClientWithResponses(through.URL(), workers.WithHTTPClient(through))
	if err != nil {
		return server{api: nil}, fmt.Errorf("make the client of workers: %w", err)
	}

	return server{api: api}, nil
}

// Workers returns the workers that nobody has removed, by name.
func (s server) Workers(ctx context.Context) ([]workers.Worker, error) {
	answer, err := s.api.ListWorkersWithResponse(ctx)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if answer.JSON200 == nil {
		return nil, serverfailure.AnswerError()
	}

	return answer.JSON200.Workers, nil
}

// Worker returns the worker with this name or ID, and its ETag. It refuses an answer
// whose tag is missing, weak, or belongs to another ID, so that no change goes out with
// such a tag.
func (s server) Worker(ctx context.Context, ref string) (workers.Worker, string, error) {
	answer, err := s.api.GetWorkerWithResponse(ctx, ref)
	if err != nil {
		return workers.Worker{}, "", serverfailure.ServerError(err)
	}

	found := answer.JSON200
	if found == nil {
		return workers.Worker{}, "", serverfailure.AnswerError()
	}

	tag := answer.HTTPResponse.Header.Get("ETag")
	if !tagOf(tag, found.Id) {
		return workers.Worker{}, "", cli.NewCodeError("server-error", "The afakt server answered "+
			"without a usable ETag for the worker, so nothing was changed.")
	}

	return *found, tag, nil
}

// DeleteWorker removes the worker with this ID if its ETag is still tag. With force,
// the server marks its workloads as lost, which the answer lists.
func (s server) DeleteWorker(
	ctx context.Context, identifier, tag string, force bool,
) (workers.WorkerRemoval, error) {
	params := &workers.RemoveWorkerParams{Force: nil, IfMatch: tag}
	if force {
		params.Force = &force
	}

	answer, err := s.api.RemoveWorkerWithResponse(ctx, identifier, params)
	if err != nil {
		return workers.WorkerRemoval{}, refusedRemoval(err)
	}

	removed := answer.JSON200
	if removed == nil {
		return workers.WorkerRemoval{}, serverfailure.AnswerError()
	}

	if removed.Id != identifier {
		return *removed, cli.NewCodeError("server-error", "The afakt server's answer to the "+
			"removal is about another worker. Check with: afakt worker list")
	}

	return *removed, nil
}

// refusedRemoval is the failure of a removal, with the workloads that a refusing server
// has on the worker.
func refusedRemoval(err error) error {
	failure := serverfailure.ServerError(err)

	refused, answered := errors.AsType[*sdk.Error](err)
	if !answered || refused.Problem.Code != "WorkerHasWorkloads" {
		return failure
	}

	var problem struct {
		Workloads *workers.WorkerWorkloads `json:"workloads"`
	}

	if json.Unmarshal(refused.Body, &problem) != nil || problem.Workloads == nil {
		return failure
	}

	return fmt.Errorf("%w: %w", failure,
		&workloads.HasWorkloadsError{Held: remove.Held(*problem.Workloads)})
}

// LabelWorker changes the labels that people set on the worker with this ID, if its
// ETag is still tag, and returns it as it is then.
func (s server) LabelWorker(
	ctx context.Context, identifier, tag string, changes []workloads.LabelChange,
) (workers.Worker, error) {
	patch := make(workers.UpdateWorkerRequest, 0, len(changes))

	for _, change := range changes {
		operation := workers.WorkerPatch{
			Op: workers.WorkerPatchOp(change.Op), Path: "/labels/" + change.Key, Value: nil,
		}
		if change.Op != workloads.LabelRemove {
			operation.Value = &change.Value
		}

		patch = append(patch, operation)
	}

	answer, err := s.api.UpdateWorkerWithApplicationJSONPatchPlusJSONBodyWithResponse(
		ctx, identifier, &workers.UpdateWorkerParams{IfMatch: tag}, patch,
	)
	if err != nil {
		return workers.Worker{}, serverfailure.ServerError(err)
	}

	return changed(answer.JSON200)
}

// CordonWorker closes the worker with this ID to new workloads, or opens it, if its
// ETag is still tag, and returns it as it is then.
func (s server) CordonWorker(
	ctx context.Context, identifier, tag string, unschedulable bool,
) (workers.Worker, error) {
	if unschedulable {
		answer, err := s.api.CordonWorkerWithResponse(
			ctx, identifier, &workers.CordonWorkerParams{IfMatch: tag},
		)
		if err != nil {
			return workers.Worker{}, serverfailure.ServerError(err)
		}

		return changed(answer.JSON200)
	}

	answer, err := s.api.UncordonWorkerWithResponse(
		ctx, identifier, &workers.UncordonWorkerParams{IfMatch: tag},
	)
	if err != nil {
		return workers.Worker{}, serverfailure.ServerError(err)
	}

	return changed(answer.JSON200)
}

// changed is the worker of the answer to a change.
func changed(answer *workers.Worker) (workers.Worker, error) {
	if answer == nil {
		return workers.Worker{}, serverfailure.AnswerError()
	}

	return *answer, nil
}

// tagOf reports whether tag is a strong tag of the ID identifier, as the server writes it.
func tagOf(tag, identifier string) bool {
	text, quoted := strings.CutPrefix(tag, `"`)
	text, closed := strings.CutSuffix(text, `"`)
	given, revision, _ := strings.Cut(text, ":")
	_, err := strconv.ParseUint(revision, 10, 64)

	return quoted && closed && identifier != "" && given == identifier && err == nil
}
