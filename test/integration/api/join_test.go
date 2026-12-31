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

const (
	csr     = "a certificate request"
	tokenID = "a-token"
)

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
			return workershttp.CreateWorkerToken201JSONResponse{
				Id: tokenID, Token: "pasted", CreatedAt: "", ExpiresAt: "",
			}, nil
		case workershttp.ListWorkerTokensRequestObject:
			return workershttp.ListWorkerTokens200JSONResponse{
				Tokens: []workers.WorkerToken{
					{Id: tokenID, CreatedAt: "", ExpiresAt: "", UsedBy: nil},
				},
			}, nil
		case workershttp.DeleteWorkerTokenRequestObject:
			if request.Id != tokenID {
				return nil, errWrongRequest
			}

			return workershttp.DeleteWorkerToken204Response{}, nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

// bothGroups serves the two groups with answerJoin in place of their methods.
func bothGroups(t *testing.T) *httptest.Server {
	t.Helper()

	mux := http.NewServeMux()
	workerhttp.HandlerFromMux(workerhttp.NewStrictHandler(
		nil, []workerhttp.StrictMiddlewareFunc{answerJoin},
	), mux)
	workershttp.HandlerFromMux(workershttp.NewStrictHandler(
		nil, []workershttp.StrictMiddlewareFunc{answerJoin},
	), mux)

	server := httptest.NewTLSServer(mux)
	t.Cleanup(server.Close)

	return server
}

// eachCall runs each call, which says whether its answer is the right one.
func eachCall(t *testing.T, calls map[string]func() (bool, error)) {
	t.Helper()

	for name, call := range calls {
		right, err := call()
		if err != nil || !right {
			t.Errorf("%s: wrong answer, error %v", name, err)
		}
	}
}

func TestJoinThroughTheGeneratedCode(t *testing.T) {
	t.Parallel()

	server := bothGroups(t)

	client, err := worker.NewClientWithResponses(server.URL, worker.WithHTTPClient(server.Client()))
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	ctx := t.Context()

	eachCall(t, map[string]func() (bool, error){
		"join": func() (bool, error) {
			var body worker.JoinRequest

			body.CertificateRequest, body.Name = csr, name
			got, err := client.JoinWorkerWithResponse(ctx, body)

			return got != nil && got.JSON201 != nil && got.JSON201.Certificate == csr &&
				got.JSON201.Worker.Id == workerID, err
		},
		"renewal": func() (bool, error) {
			got, err := client.RenewWorkerCertificateWithResponse(ctx,
				worker.RenewalRequest{CertificateRequest: csr})

			return got != nil && got.JSON200 != nil && got.JSON200.Certificate == csr, err
		},
		"whoami": func() (bool, error) {
			got, err := client.GetWhoamiWithResponse(ctx)

			return got != nil && got.JSON200 != nil && got.JSON200.Id == workerID, err
		},
	})
}

func TestWorkerTokensThroughTheGeneratedCode(t *testing.T) {
	t.Parallel()

	server := bothGroups(t)

	client, err := workers.NewClientWithResponses(
		server.URL,
		workers.WithHTTPClient(server.Client()),
	)
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	ctx := t.Context()

	eachCall(t, map[string]func() (bool, error){
		"create": func() (bool, error) {
			got, err := client.CreateWorkerTokenWithResponse(ctx)

			return got != nil && got.JSON201 != nil && got.JSON201.Token == "pasted", err
		},
		"list": func() (bool, error) {
			got, err := client.ListWorkerTokensWithResponse(ctx)

			return got != nil && got.JSON200 != nil && len(got.JSON200.Tokens) == 1, err
		},
		"delete": func() (bool, error) {
			got, err := client.DeleteWorkerTokenWithResponse(ctx, tokenID)

			return got != nil && got.StatusCode() == http.StatusNoContent, err
		},
	})
}
