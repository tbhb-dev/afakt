// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	sdk "go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	madeUpRequest = "made-up-certificate-request"
	noStore       = "no-store"
	noDatabase    = "DatabaseUnavailable"
	notSigned     = "SigningFailed"
)

var errBroken = errors.New("the stand-in is broken")

// standIn is the checks of proofs, the records and the authority of the workload API.
type standIn struct {
	now, vouched time.Time

	proof, current, sign, certify, bundle error

	// What the records say about credentials, and who was asked for.
	credentials []workloads.Credential
	refusal     error
	asked       []string
	recorded    []workloads.WorkspaceStatus
}

func (s *standIn) RecordWorkspace(
	_ context.Context, _ string, _ int64, status workloads.WorkspaceStatus,
) error {
	s.recorded = append(s.recorded, status)

	return s.refusal
}

func (s *standIn) Token(
	context.Context, secrets.Bytes, identity.Audience,
) (workload.Proof, error) {
	return workload.Proof{WorkloadID: "workload_x", Instance: 1, VouchedAt: s.vouched}, s.proof
}

func (s *standIn) Current(context.Context, string, int64) (workloads.CurrentInstance, error) {
	return workloads.CurrentInstance{
		ID: instanceID, ProjectID: "project_x", LLMProfile: "claude-code:x", Stopped: false,
		Credentials: nil,
	}, s.current
}

func (*standIn) EnterRequest(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

// The stand-in has no models, because these tests ask for none.
func (*standIn) ServeModelRequest(http.ResponseWriter, *http.Request, string, string) {}

func (*standIn) RefuseModelRequest(http.ResponseWriter, int, string, string) {}

func (s *standIn) WorkloadToken(
	context.Context, identity.WorkloadToken,
) (identity.Token, error) {
	return identity.Token{Value: secrets.NewBytes([]byte(madeUp)), ID: "jti", ExpiresAt: s.now},
		s.sign
}

func (s *standIn) WorkloadCertificate(
	context.Context, string, secrets.Bytes,
) (*x509.Certificate, error) {
	certificate := new(x509.Certificate)

	return certificate, s.certify
}

func (s *standIn) TrustBundle(context.Context) ([]byte, error) { return []byte(`{}`), s.bundle }

type lines struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *lines) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	count, _ := l.text.Write(p) // A buffer never fails.

	return count, nil
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

// serve runs the server of the programs with the routes of the workload API, over
// plain HTTP, and returns its address.
func serve(t *testing.T, stand *standIn, log *lines) string {
	t.Helper()

	return listen(t, &workload.API{
		Proofs: stand, Instances: stand, Requests: stand, Models: stand, Authority: stand,
		VouchClock: func() time.Time { return stand.now },
	}, log)
}

// listen is [serve] with the parts of the workload API, and returns the server's
// address.
func listen(t *testing.T, api *workload.API, log *lines) string {
	t.Helper()

	handler, err := workload.New(workload.Deps{
		Claims: nil, Log: slog.New(slog.NewTextHandler(log, nil)), API: api,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return ""
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	server := httpserver.New(slog.New(slog.NewTextHandler(log, nil)), mux, httpserver.Options{
		Addresses: []string{"127.0.0.1:0"}, Caller: handler.Caller,
	})

	err = server.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(t.Context()) }()

	t.Cleanup(func() {
		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		if found := listening.FindStringSubmatch(log.String()); found != nil {
			return "http://" + found[1]
		}

		time.Sleep(10 * time.Millisecond)
	}

	t.Fatal("the server doesn't listen")

	return ""
}

func post(t *testing.T, address string) (int, string) {
	t.Helper()

	body := `{"audiences":["workload-api","llm"],"certificateRequest":"` + madeUpRequest + `"}`

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodPost, address, strings.NewReader(body),
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return 0, ""
	}

	request.Header.Set("Authorization", "Bearer "+madeUp+".of.caller")

	response, err := http.DefaultClient.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(raw)
}

// tokenCase is a change to a stand-in that works, and the answer to it.
type tokenCase struct {
	change func(*standIn)
	status int
	code   string
}

func tokenCases() map[string]tokenCase {
	return map[string]tokenCase{
		"all works": {func(*standIn) {}, http.StatusOK, ""},
		"a refused proof": {
			func(s *standIn) { s.proof = workload.ErrProofRefused },
			http.StatusUnauthorized, "InvalidToken",
		},
		"the keys can't be read": {
			func(s *standIn) { s.proof = errBroken },
			http.StatusServiceUnavailable, noDatabase,
		},
		"the database fails": {
			func(s *standIn) { s.current = errBroken },
			http.StatusServiceUnavailable, noDatabase,
		},
		"an old instance": {
			func(s *standIn) { s.current = workloads.ErrInstanceNotCurrent },
			http.StatusForbidden, "InstanceNotCurrent",
		},
		"24 hours ago": {
			func(s *standIn) { s.vouched = s.now.Add(-24 * time.Hour) }, http.StatusOK, "",
		},
		"more than 24 hours ago": {
			func(s *standIn) { s.vouched = s.now.Add(-24*time.Hour - time.Second) },
			http.StatusUnauthorized, "VouchTooOld",
		},
		"no time of a vouching": {
			func(s *standIn) { s.vouched = time.Time{} },
			http.StatusUnauthorized, "VouchTooOld",
		},
		"no certificate": {
			func(s *standIn) { s.certify = errBroken },
			http.StatusServiceUnavailable, notSigned,
		},
		"a refused certificate request": {
			func(s *standIn) { s.certify = identity.ErrRequest },
			http.StatusBadRequest, "InvalidRequest",
		},
		"no token": {
			func(s *standIn) { s.sign = errBroken },
			http.StatusServiceUnavailable, notSigned,
		},
		"no trust bundle": {
			func(s *standIn) { s.bundle = errBroken },
			http.StatusServiceUnavailable, notSigned,
		},
	}
}

// Each failure of the server is a 503, a refused proof is a 401, and neither the
// answer nor the log has the token or the certificate request.
func TestTokenFailures(t *testing.T) {
	t.Parallel()

	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

	for name, test := range tokenCases() {
		stand := new(standIn)
		stand.now, stand.vouched = now, now
		test.change(stand)

		log := new(lines)
		status, body := post(t, serve(t, stand, log)+"/v1/token")

		if status != test.status || !strings.Contains(body, test.code) {
			t.Errorf("%s: got %d %s, want %d %s", name, status, body, test.status, test.code)
		}

		if status != http.StatusOK && strings.Contains(body, madeUp) {
			t.Errorf("%s: the answer has a token: %s", name, body)
		}

		for _, secret := range []string{madeUp, madeUpRequest} {
			if strings.Contains(log.String(), secret) {
				t.Errorf("%s: the log has a secret: %s", name, log)
			}
		}
	}
}

// The answer prints no token, in any format of fmt or slog.
func TestTokenAnswerPrintsNoToken(t *testing.T) {
	t.Parallel()

	answer := workload.IssueWorkloadTokens200JSONResponse{
		Body: sdk.TokenAnswer{
			Certificate: nil, TrustBundle: nil,
			Tokens: []sdk.IssuedToken{{
				Audience: sdk.AudienceLlm, Token: madeUp, ExpiresInSeconds: 300,
			}},
		},
		Headers: workload.IssueWorkloadTokens200ResponseHeaders{CacheControl: noStore},
	}

	var logged bytes.Buffer

	slog.New(slog.NewTextHandler(&logged, nil)).Info("answer", "answer", answer)
	slog.New(slog.NewJSONHandler(&logged, nil)).Info("answer", "answer", answer)

	for _, got := range []string{
		fmt.Sprintf("%v %+v %#v", answer, answer, answer), logged.String(),
	} {
		if strings.Contains(got, madeUp) {
			t.Errorf("a token in %q", got)
		}
	}
}

// The workload API takes all of what it needs, or it doesn't start.
func TestNewNeedsWhatTheWorkloadAPINeeds(t *testing.T) {
	t.Parallel()

	stand := new(standIn)
	clock := time.Now

	for name, without := range map[string]func(*workload.API){
		"proofs":    func(api *workload.API) { api.Proofs = nil },
		"requests":  func(api *workload.API) { api.Requests = nil },
		"models":    func(api *workload.API) { api.Models = nil },
		"instances": func(api *workload.API) { api.Instances = nil },
		"authority": func(api *workload.API) { api.Authority = nil },
		"clock":     func(api *workload.API) { api.VouchClock = nil },
	} {
		api := &workload.API{
			Proofs: stand, Instances: stand, Requests: stand, Models: stand, Authority: stand,
			VouchClock: clock,
		}
		without(api)

		_, err := workload.New(workload.Deps{
			Claims: nil, Log: slog.New(slog.DiscardHandler), API: api,
		})
		if err == nil {
			t.Errorf("a handler without %s", name)
		}
	}
}
