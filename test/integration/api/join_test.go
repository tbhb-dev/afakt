// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The routes to join a worker and for worker tokens: the generated server and
// client of each group, together.
package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	workerhttp "go.tbhb.dev/afakt/internal/httpapi/worker"
	workershttp "go.tbhb.dev/afakt/internal/httpapi/workers"
	"go.tbhb.dev/afakt/sdk/go/worker"
	"go.tbhb.dev/afakt/sdk/go/workers"
)

const csr = "a certificate request"

// answerJoin takes the place of the methods of both groups.
func answerJoin(
	_ func(context.Context, http.ResponseWriter, *http.Request, any) (any, error), _ string,
) func(context.Context, http.ResponseWriter, *http.Request, any) (any, error) {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case workerhttp.JoinWorkerRequestObject:
			return workerhttp.JoinWorker201JSONResponse{
				Worker: studio(false), Certificate: request.Body.CertificateRequest,
				TrustBundle: []byte(`{"keys":[]}`),
			}, nil
		case workerhttp.RenewWorkerCertificateRequestObject:
			return workerhttp.RenewWorkerCertificate200JSONResponse{
				Certificate: request.Body.CertificateRequest, TrustBundle: []byte(`{"keys":[]}`),
			}, nil
		case workerhttp.GetWhoamiRequestObject:
			return workerhttp.GetWhoami200JSONResponse(studio(true)), nil
		case workershttp.CreateWorkerTokenRequestObject:
			return workershttp.CreateWorkerToken201JSONResponse{Id: "a-token", Token: "pasted"}, nil
		case workershttp.ListWorkerTokensRequestObject:
			return workershttp.ListWorkerTokens200JSONResponse{
				Tokens: []workers.WorkerToken{{Id: "a-token"}},
			}, nil
		case workershttp.DeleteWorkerTokenRequestObject:
			if request.Id != "a-token" {
				return nil, errWrongRequest
			}

			return workershttp.DeleteWorkerToken204Response{}, nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func TestJoinThroughTheGeneratedCode(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	workerhttp.HandlerFromMux(workerhttp.NewStrictHandler(
		nil, []workerhttp.StrictMiddlewareFunc{answerJoin}), mux)
	workershttp.HandlerFromMux(workershttp.NewStrictHandler(
		nil, []workershttp.StrictMiddlewareFunc{answerJoin}), mux)

	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)

	forWorker, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(server.Client()))
	if err != nil || forWorker == nil {
		t.Fatal(err)

		return
	}

	forPeople, err := workers.NewClientWithResponses(server.URL, workers.WithHTTPClient(server.Client()))
	if err != nil || forPeople == nil {
		t.Fatal(err)

		return
	}

	ctx := t.Context()

	joined, err := forWorker.JoinWorkerWithResponse(ctx, worker.JoinRequest{
		CertificateRequest: csr, Name: name,
	})
	if err != nil || joined == nil || joined.JSON201 == nil {
		t.Fatal(joined, err)

		return
	}

	renewed, err := forWorker.RenewWorkerCertificateWithResponse(ctx,
		worker.RenewalRequest{CertificateRequest: csr})
	if err != nil || renewed == nil || renewed.JSON200 == nil {
		t.Fatal(renewed, err)

		return
	}

	self, err := forWorker.GetWhoamiWithResponse(ctx)
	if err != nil || self == nil || self.JSON200 == nil {
		t.Fatal(self, err)

		return
	}

	if joined.JSON201.Certificate != csr || joined.JSON201.Worker.Id != workerID ||
		renewed.JSON200.Certificate != csr || self.JSON200.Id != workerID {
		t.Errorf("the worker API answered %+v, %+v and %+v", joined.JSON201, renewed.JSON200, self.JSON200)
	}

	created, err := forPeople.CreateWorkerTokenWithResponse(ctx)
	if err != nil || created == nil || created.JSON201 == nil || created.JSON201.Token != "pasted" {
		t.Fatal(created, err)

		return
	}

	listed, err := forPeople.ListWorkerTokensWithResponse(ctx)
	if err != nil || listed == nil || listed.JSON200 == nil || len(listed.JSON200.Tokens) != 1 {
		t.Fatal(listed, err)

		return
	}

	deleted, err := forPeople.DeleteWorkerTokenWithResponse(ctx, "a-token")
	if err != nil || deleted == nil || deleted.StatusCode() != http.StatusNoContent {
		t.Error(deleted, err)
	}

}
