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

const (
	cacheNoStore   = "no-store"
	testSecretKind = "module-token"
)

type workloadCredentialsServer struct {
	testValue workload.Token
	empty     bool
	refuse    bool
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
		req, ok := request.(workloadhttp.GetInstanceCredentialsRequestObject)
		if !ok {
			return nil, errWrongRequest
		}

		if req.Id != instanceID || req.Params.Id != testWorkerID || req.Params.Run != 3 ||
			req.Params.Reservation != 2 {
			return nil, errWrongRequest
		}

		if s.refuse {
			var problem workloadhttp.GetInstanceCredentials409ApplicationProblemPlusJSONResponse

			problem.Code = "CredentialsNotAccepted"
			problem.Status = http.StatusConflict
			problem.Detail = "instance claim is not active"

			return problem, nil
		}

		creds := workload.CredentialList{}
		if !s.empty {
			creds = workload.CredentialList{{
				Name:        "github",
				Kind:        testSecretKind,
				Token:       s.testValue,
				Placeholder: nil,
			}}
		}

		return workloadhttp.GetInstanceCredentials200JSONResponse{
			Body: workload.Credentials{Credentials: creds},
			Headers: workloadhttp.GetInstanceCredentials200ResponseHeaders{
				CacheControl: cacheNoStore,
			},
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

	handlers := &workloadCredentialsServer{
		testValue: workload.Token(t.Name()),
		empty:     false,
		refuse:    false,
	}
	client := workloadCredentialsClient(t, handlers)
	params := &workload.GetInstanceCredentialsParams{
		Id:          testWorkerID,
		Run:         3,
		Reservation: 2,
	}

	resp := mustGetCredentials(t, client, params)
	assertTokenRedacted(t, resp)

	handlers.empty = true
	emptyResp, err := client.GetInstanceCredentialsWithResponse(t.Context(), instanceID, params)

	if err != nil || emptyResp == nil || emptyResp.JSON200 == nil ||
		len(emptyResp.JSON200.Credentials) != 0 {
		t.Fatalf("get empty credentials: resp=%v err=%v", emptyResp, err)
	}

	handlers.empty = false
	handlers.refuse = true
	_, err = client.GetInstanceCredentialsWithResponse(t.Context(), instanceID, params)

	refused, ok := errors.AsType[*sdk.Error](err)
	if !ok || refused.Status != http.StatusConflict ||
		refused.Problem.Code != "CredentialsNotAccepted" {
		t.Errorf("expected CredentialsNotAccepted refusal, got %v", err)
	}
}

func mustGetCredentials(
	t *testing.T,
	client *workload.ClientWithResponses,
	params *workload.GetInstanceCredentialsParams,
) *workload.GetInstanceCredentialsResponse {
	t.Helper()

	resp, err := client.GetInstanceCredentialsWithResponse(t.Context(), instanceID, params)
	if err != nil || resp == nil || resp.JSON200 == nil || len(resp.JSON200.Credentials) != 1 ||
		resp.HTTPResponse == nil ||
		resp.HTTPResponse.Header.Get("Cache-Control") != cacheNoStore ||
		resp.JSON200.Credentials[0].Kind != testSecretKind ||
		string(resp.JSON200.Credentials[0].Token) != t.Name() {
		panic(fmt.Sprintf("get credentials: resp=%v err=%v", resp, err))
	}

	return resp
}

func assertTokenRedacted(t *testing.T, resp *workload.GetInstanceCredentialsResponse) {
	t.Helper()

	creds := *resp.JSON200
	cred := creds.Credentials[0]
	serverResp := workloadhttp.GetInstanceCredentials200JSONResponse{
		Body:    creds,
		Headers: workloadhttp.GetInstanceCredentials200ResponseHeaders{CacheControl: cacheNoStore},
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
	if err != nil || !strings.Contains(string(raw), t.Name()) {
		t.Errorf("json marshal should preserve token: err=%v len=%d", err, len(raw))
	}
}

func assertValueRedacted(t *testing.T, name string, value any) {
	t.Helper()

	for _, verb := range []string{"%s", "%v", "%+v", "%#v"} {
		formatted := fmt.Sprintf(verb, value)
		if strings.Contains(formatted, t.Name()) {
			t.Errorf("%s formatted with %s leaked token: %s", name, verb, formatted)
		}
	}

	var textLog, jsonLog bytes.Buffer

	slog.New(slog.NewTextHandler(&textLog, nil)).Info("got", "value", value)
	slog.New(slog.NewJSONHandler(&jsonLog, nil)).Info("got", "value", value)

	if strings.Contains(textLog.String(), t.Name()) {
		t.Errorf("%s text log leaked token: %s", name, textLog.String())
	}

	if strings.Contains(jsonLog.String(), t.Name()) {
		t.Errorf("%s json log leaked token: %s", name, jsonLog.String())
	}
}
