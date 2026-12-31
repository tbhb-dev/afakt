// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	server "go.tbhb.dev/afakt/internal/httpapi/admin"
	"go.tbhb.dev/afakt/sdk/go/admin"
)

// adminFake is a worker's program with a server. It notes what each operation got.
type adminFake struct {
	server.StrictServerInterface // Nil, because answer replaces each of its methods.

	got []string
}

// answer takes the place of the methods, after the generated server has decoded the request into its object.
func (f *adminFake) answer(server.StrictHandlerFunc, string) server.StrictHandlerFunc {
	found := admin.WorkerServer{
		Address: "https://worker-api.example.com", TrustDomain: "prod", WorkerID: nil,
	}

	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.GetWorkerServerRequestObject:
			f.got = append(f.got, "server")

			return server.GetWorkerServer200JSONResponse{Server: &found}, nil
		case server.JoinServerRequestObject:
			f.got = append(f.got, "join", request.Body.JoinString, request.Body.Name)

			return server.JoinServer200JSONResponse(found), nil
		case server.LeaveServerRequestObject:
			f.got = append(f.got, fmt.Sprintf("leave %t", request.Body.NewKey))

			return server.LeaveServer204Response{}, nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func TestAdmin(t *testing.T) {
	t.Parallel()

	fake := new(adminFake)
	transport := serveUnix(t, server.HandlerFromMux(server.NewStrictHandler(
		fake, []server.StrictMiddlewareFunc{fake.answer},
	), http.NewServeMux()))

	client, err := admin.NewClientWithResponses(
		transport.URL(), admin.WithHTTPClient(transport),
	)
	if err != nil || client == nil {
		t.Fatal(err)

		return
	}

	callAdmin(t, client)

	want := []string{"server", "join", "afakt_wt_x", "studio", "leave true"}
	if !slices.Equal(fake.got, want) {
		t.Errorf("got %q", fake.got)
	}
}

// callAdmin calls each operation of the worker's API once.
func callAdmin(t *testing.T, client *admin.ClientWithResponses) {
	t.Helper()

	has, err := client.GetWorkerServerWithResponse(t.Context())
	if err != nil || has.JSON200 == nil || has.JSON200.Server == nil {
		t.Fatalf("get: %v", err)
	}

	joined, err := client.JoinServerWithResponse(t.Context(),
		admin.JoinRequest{JoinString: "afakt_wt_x", Name: "studio"})
	if err != nil || joined.JSON200 == nil || joined.JSON200.TrustDomain != "prod" {
		t.Fatalf("join: %v", err)
	}

	left, err := client.LeaveServerWithResponse(t.Context(), admin.LeaveRequest{NewKey: true})
	if err != nil || left.StatusCode() != http.StatusNoContent {
		t.Fatalf("leave: %v", err)
	}
}
