// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	workloadhttp "go.tbhb.dev/afakt/internal/httpapi/workload"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

//nolint:gosec // Synthetic test value used to verify token redaction.
const testFakeToken = "afakt_fake_token_do_not_log_1234567890"

type workloadCredentialsServer struct {
	empty  bool
	refuse bool
}

func (s *workloadCredentialsServer) answer(
	_ workloadhttp.StrictHandlerFunc,
	_ string,
) workloadhttp.StrictHandlerFunc {
	return func(
		_ context.Context,
		_ http.ResponseWriter,
		_ *http.Request,
		request any,
	) (any, error) {
		req, ok := request.(workloadhttp.GetStartCredentialsRequestObject)
		if !ok {
			return nil, errWrongRequest
		}

		if req.Id != startID || req.Params.Id != testWorkerID || req.Params.Run != 3 ||
			req.Params.Reservation != 2 {
			return nil, errWrongRequest
		}

		if s.refuse {
			var problem workloadhttp.GetStartCredentials409ApplicationProblemPlusJSONResponse

			problem.Code = "CredentialsNotAccepted"
			problem.Status = http.StatusConflict
			problem.Detail = "start claim is not active"

			return problem, nil
		}

		creds := []workload.WorkloadCredential{}
		if !s.empty {
			creds = []workload.WorkloadCredential{{
				Name:  "github",
				Kind:  workload.WorkloadCredentialKindGithubToken,
				Token: workload.Token(testFakeToken),
			}}
		}

		return workloadhttp.GetStartCredentials200JSONResponse{
			Body:    workload.WorkloadCredentials{Credentials: creds},
			Headers: workloadhttp.GetStartCredentials200ResponseHeaders{CacheControl: cacheNoStore},
		}, nil
	}
}

func workloadCredentialsClient(
	t *testing.T,
	handlers *workloadCredentialsServer,
) *workload.ClientWithResponses {
	t.Helper()

	folder, err := shortFolder()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(folder) })

	socket := filepath.Join(folder, "s")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	if err != nil {
		t.Fatal(err)
	}

	handler := workloadhttp.HandlerFromMux(
		workloadhttp.NewStrictHandler(nil, []workloadhttp.StrictMiddlewareFunc{handlers.answer}),
		http.NewServeMux(),
	)
	server := httptest.NewUnstartedServer(handler)
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	client, err := workload.NewFromConfig(sdk.Config{
		Address:   "",
		Socket:    socket,
		CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout:   0,
		MaxAnswer: 0,
	})
	if err != nil {
		panic(err)
	}

	return client
}

func TestWorkloadCredentialsOperations(t *testing.T) {
	t.Parallel()

	handlers := &workloadCredentialsServer{empty: false, refuse: false}
	client := workloadCredentialsClient(t, handlers)
	params := &workload.GetStartCredentialsParams{
		Id:          testWorkerID,
		Run:         3,
		Reservation: 2,
	}

	resp := mustGetCredentials(t, client, params)
	assertTokenRedacted(t, resp)

	handlers.empty = true
	emptyResp, err := client.GetStartCredentialsWithResponse(t.Context(), startID, params)

	if err != nil || emptyResp == nil || emptyResp.JSON200 == nil ||
		len(emptyResp.JSON200.Credentials) != 0 {
		t.Fatalf("get empty credentials: resp=%v err=%v", emptyResp, err)
	}

	handlers.empty = false
	handlers.refuse = true
	_, err = client.GetStartCredentialsWithResponse(t.Context(), startID, params)

	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok || refused.Status != http.StatusConflict ||
		refused.Problem.Code != "CredentialsNotAccepted" {
		t.Errorf("expected CredentialsNotAccepted refusal, got %v", err)
	}
}

func mustGetCredentials(
	t *testing.T,
	client *workload.ClientWithResponses,
	params *workload.GetStartCredentialsParams,
) *workload.GetStartCredentialsResponse {
	t.Helper()

	resp, err := client.GetStartCredentialsWithResponse(t.Context(), startID, params)
	if err != nil || resp == nil || resp.JSON200 == nil || len(resp.JSON200.Credentials) != 1 ||
		resp.HTTPResponse == nil ||
		resp.HTTPResponse.Header.Get("Cache-Control") != cacheNoStore ||
		resp.JSON200.Credentials[0].Kind != workload.WorkloadCredentialKindGithubToken ||
		string(resp.JSON200.Credentials[0].Token) != testFakeToken {
		panic(fmt.Sprintf("get credentials: resp=%v err=%v", resp, err))
	}

	return resp
}

func assertTokenRedacted(t *testing.T, resp *workload.GetStartCredentialsResponse) {
	t.Helper()

	creds := *resp.JSON200
	cred := creds.Credentials[0]
	serverResp := workloadhttp.GetStartCredentials200JSONResponse{
		Body:    creds,
		Headers: workloadhttp.GetStartCredentials200ResponseHeaders{CacheControl: cacheNoStore},
	}

	for name, value := range map[string]any{
		"response":        resp,
		"responseValue":   *resp,
		"credentials":     resp.JSON200,
		"credentialsVal":  creds,
		"credential":      cred,
		"token":           cred.Token,
		"serverResponse":  serverResp,
		"serverRespPtr":   &serverResp,
		"credentialsList": creds.Credentials,
	} {
		assertValueRedacted(t, name, value)
	}

	// JSON encoding still carries the token for the supervisor to send over the wire.
	raw, err := json.Marshal(creds)
	if err != nil || !strings.Contains(string(raw), testFakeToken) {
		t.Errorf("json marshal should preserve token: err=%v len=%d", err, len(raw))
	}
}

func assertValueRedacted(t *testing.T, name string, value any) {
	t.Helper()

	for _, verb := range []string{"%s", "%v", "%+v", "%#v"} {
		formatted := fmt.Sprintf(verb, value)
		if strings.Contains(formatted, testFakeToken) {
			t.Errorf("%s formatted with %s leaked token: %s", name, verb, formatted)
		}
	}

	var textLog, jsonLog bytes.Buffer

	slog.New(slog.NewTextHandler(&textLog, nil)).Info("got", "value", value)
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("got", "value", value)

	if strings.Contains(textLog.String(), testFakeToken) {
		t.Errorf("%s text log leaked token: %s", name, textLog.String())
	}

	if strings.Contains(jsonLog.String(), testFakeToken) {
		t.Errorf("%s json log leaked token: %s", name, jsonLog.String())
	}
}
