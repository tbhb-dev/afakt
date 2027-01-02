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
	inputTimeout  = 5 * time.Minute
	// patchTimeout lets a patch of the largest size go over a slow link.
	patchTimeout = 5 * time.Minute
)

var errUnexpectedResponse = errors.New("unexpected worker API response")

// Client sends a worker's messages through the generated API client.
type Client struct {
	wire *worker.ClientWithResponses
	// domain is the server's trust domain, which a supervisor checks its server by.
	domain string
}

var _ app.WorkerServer = Client{wire: nil, domain: ""}

// New uses the caller's transport, which verifies the server of the trust domain and
// shows the worker's certificate, as [SessionClient] does.
func New(wire *worker.ClientWithResponses, domain string) Client {
	return Client{wire: wire, domain: domain}
}

// Report sends the whole worker report. Its context gives the server time to
// hold the report for ten seconds before answering.
func (c Client) Report(ctx context.Context, report workloads.Report) (workloads.Answer, error) {
	ctx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()

	response, err := receive(c.wire.ReportWorkerWithResponse(ctx, wireReport(report)))
	if err != nil {
		return workloads.Answer{}, fmt.Errorf("report worker: %w", err)
	}

	return readReport(*response)
}

type response[T any] interface {
	StatusCode() int
	GetJSON200() *T
	GetApplicationproblemJSON400() *worker.Problem
	GetApplicationproblemJSON409() *worker.Problem
	GetApplicationproblemJSON503() *worker.Problem
	GetApplicationproblemJSONDefault() *worker.Problem
}

func receive[T any](reply response[T], err error) (*T, error) {
	if problem, ok := errors.AsType[*sdk.Error](err); ok {
		return nil, problemError(problem.Status, &problem.Problem)
	}

	if err != nil {
		return nil, err
	}

	if got := reply.GetJSON200(); got != nil {
		return got, nil
	}

	return nil, problemError(reply.StatusCode(), readProblem(reply))
}

func readProblem[T any](reply response[T]) *worker.Problem {
	switch reply.StatusCode() {
	case http.StatusBadRequest:
		return reply.GetApplicationproblemJSON400()
	case http.StatusForbidden:
		if removed, ok := reply.(interface{ GetApplicationproblemJSON403() *worker.Problem }); ok {
			return removed.GetApplicationproblemJSON403()
		}
	case http.StatusNotFound:
		if instance, ok := reply.(interface{ GetApplicationproblemJSON404() *worker.Problem }); ok {
			return instance.GetApplicationproblemJSON404()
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

type rejection struct {
	status int
	err    error
}

func problemError(status int, problem *worker.Problem) error {
	if problem != nil {
		rejections := map[string]rejection{
			"WorkerRemoved": {http.StatusForbidden, workloads.ErrRemoved},
			"RunSuperseded": {http.StatusConflict, workloads.ErrRunSuperseded},
			"InstanceEnded": {http.StatusForbidden, workloads.ErrInstanceEnded},
			"NotFound":      {http.StatusNotFound, workloads.RefusalError{Answer: "NotFound"}},
			"PreparationNotAccepted": {
				http.StatusConflict,
				workloads.RefusalError{Answer: "PreparationNotAccepted"},
			},
			"ClaimNotAccepted": {
				http.StatusConflict,
				workloads.RefusalError{Answer: "ClaimNotAccepted"},
			},
			"RefusalNotAccepted": {
				http.StatusConflict,
				workloads.RefusalError{Answer: "RefusalNotAccepted"},
			},
			"OutcomeNotAccepted": {
				http.StatusConflict,
				workloads.RefusalError{Answer: "OutcomeNotAccepted"},
			},
			"EndNotAccepted": {
				http.StatusConflict,
				workloads.RefusalError{Answer: "EndNotAccepted"},
			},
			"InputNotAccepted":      {http.StatusConflict, workloads.ErrInputRefused},
			"ContentDamaged":        {http.StatusGone, workloads.ErrContentDamaged},
			"OutputNotAccepted":     {http.StatusConflict, workloads.ErrOutputRefused},
			"OutputConflict":        {http.StatusConflict, workloads.ErrOutputConflict},
			"ImageNotResolved":      {http.StatusConflict, workloads.ErrImageNotResolved},
			"PatchNotAccepted":      {http.StatusConflict, workloads.ErrPatchRefused},
			"PatchConflict":         {http.StatusConflict, workloads.ErrPatchConflict},
			"ContentSizeMismatch":   {http.StatusBadRequest, workloads.ErrContentSize},
			"ContentDigestMismatch": {http.StatusBadRequest, workloads.ErrContentDigest},
			"ContentStoreFull": {
				http.StatusInsufficientStorage,
				workloads.ErrContentStoreFull,
			},
			"ContentStoreUnavailable": {
				http.StatusServiceUnavailable,
				workloads.ErrContentStoreUnavailable,
			},
		}

		known, ok := rejections[problem.Code]
		if ok && status == known.status {
			return known.err
		}
	}

	return fmt.Errorf("%w (HTTP %d)", errUnexpectedResponse, status)
}
