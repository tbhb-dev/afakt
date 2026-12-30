// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workerapi connects the workload loop to the worker HTTP API.
package workerapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

const (
	callTimeout   = 10 * time.Second
	reportTimeout = 20 * time.Second
)

// Client sends a worker's messages through the generated API client.
type Client struct{ wire *worker.ClientWithResponses }

var _ app.WorkerServer = Client{wire: nil}

// New uses the caller's transport, which verifies the server on its Unix socket.
func New(wire *worker.ClientWithResponses) Client { return Client{wire: wire} }

// Report sends the whole worker report. Its context gives the server time to
// hold the report for ten seconds before answering.
func (c Client) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()

	response, err := receive(c.wire.ReportWorkerWithResponse(ctx, wireReport(report)))
	if err != nil {
		return workloads.Answer{}, fmt.Errorf("report worker: %w", err)
	}

	return readReport(response)
}

type response[T any] interface {
	StatusCode() int
	GetJSON200() *T
	GetApplicationproblemJSON400() *worker.Problem
	GetApplicationproblemJSON409() *worker.Problem
	GetApplicationproblemJSON503() *worker.Problem
	GetApplicationproblemJSONDefault() *worker.Problem
}

func receive[T any](reply response[T], err error) (T, error) {
	var none T

	if problem, ok := errors.AsType[*sdk.Error](err); ok {
		return none, problemError(problem.Status, &problem.Problem)
	}
	if err != nil {
		return none, err
	}

	if got := reply.GetJSON200(); got != nil {
		return *got, nil
	}

	return none, problemError(reply.StatusCode(), readProblem(reply))
}

func readProblem[T any](reply response[T]) *worker.Problem {
	switch reply.StatusCode() {
	case http.StatusBadRequest:
		return reply.GetApplicationproblemJSON400()
	case http.StatusNotFound:
		if start, ok := reply.(interface{ GetApplicationproblemJSON404() *worker.Problem }); ok {
			return start.GetApplicationproblemJSON404()
		}
	case http.StatusConflict:
		return reply.GetApplicationproblemJSON409()
	case http.StatusServiceUnavailable:
		return reply.GetApplicationproblemJSON503()
	case http.StatusInsufficientStorage:
		if output, ok := reply.(interface{ GetApplicationproblemJSON507() *worker.Problem }); ok {
			return output.GetApplicationproblemJSON507()
		}
	}

	return reply.GetApplicationproblemJSONDefault()
}

func problemError(status int, problem *worker.Problem) error {
	if problem != nil {
		switch problem.Code {
		case "NameInUse":
			return workloads.ErrNameInUse
		case "NotFound", "PreparationNotAccepted", "ClaimNotAccepted", "RefusalNotAccepted",
			"OutcomeNotAccepted", "EndNotAccepted":
			return workloads.RefusalError{Answer: problem.Code}
		case "OutputNotAccepted":
			return workloads.ErrOutputRefused
		case "OutputConflict":
			return workloads.ErrOutputConflict
		case "ImageNotResolved":
			return workloads.ErrImageNotResolved
		case "ContentSizeMismatch":
			return workloads.ErrContentSize
		case "ContentDigestMismatch":
			return workloads.ErrContentDigest
		case "ContentStoreFull":
			return workloads.ErrContentStoreFull
		case "ContentStoreUnavailable":
			return workloads.ErrContentStoreUnavailable
		}
	}

	return fmt.Errorf("unexpected worker API response (HTTP %d)", status)
}
