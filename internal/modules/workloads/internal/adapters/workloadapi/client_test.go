// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadapi_test

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	instanceID = "workload_instance_01kc000000e008000000000002"
	answered   = `{"credentials":[]}`
	// The one route that the client asks.
	credentialsPath = "/v1/workload-instances/" + instanceID + "/credentials"
	testLimit       = 30 * time.Second
	workerID        = "spiffe://" + workloadapitest.Domain + "/worker/01kd2y8m3zf5s9q7v4x6n0t1ab"
	workloadID      = "spiffe://" + workloadapitest.Domain + "/workload/01kd2y9a7wq3e5r8t2y6u4i0pb"
)

// counted is a handler that notes what reached it, and answers with serve.
type counted struct {
	requests atomic.Int32 //exhaustruct:optional
	serve    http.HandlerFunc
}

func (c *counted) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	c.requests.Add(1)

	if c.serve == nil {
		answer(writer, http.StatusOK)

		return
	}

	c.serve(writer, request)
}

func answer(writer http.ResponseWriter, status int) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, answered)
}

// ask asks for the credentials once, and returns the body of the answer.
func ask(ctx context.Context, t *testing.T, access handover.Access) (string, error) {
	t.Helper()

	client, err := workloadapi.New(access, nil)
	if err != nil || client == nil {
		t.Fatal(err)

		return "", nil // For the nil analyzer.
	}

	defer client.Close()

	ctx, cancel := context.WithTimeout(ctx, testLimit)
	defer cancel()

	response, err := client.Credentials(ctx, instanceID)
	if err != nil || response == nil {
		return "", err
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)

	return string(body), err
}

// saysNothingSecret fails if the error quotes the token, the answer or the address.
func saysNothingSecret(t *testing.T, access handover.Access, err error) {
	t.Helper()

	for _, secret := range []string{
		workloadapitest.Token, answered, "quoted-by-the-server",
		"BEGIN CERTIFICATE", // The request, or a certificate of an answer.
		strings.TrimPrefix(access.Origin, "https://"),
	} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("the error quotes %q: %s", secret, err)
		}
	}
}

// The request has the token, goes over HTTP/2 and TLS, and shows no certificate. The
// body is read after Credentials has returned.
func TestCredentials(t *testing.T) {
	t.Parallel()

	handler := &counted{serve: func(writer http.ResponseWriter, request *http.Request) {
		if request.ProtoMajor != 2 || request.TLS == nil ||
			request.TLS.Version != tls.VersionTLS13 || len(request.TLS.PeerCertificates) != 0 ||
			request.Method != http.MethodGet ||
			request.URL.String() != credentialsPath ||
			request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
			answer(writer, http.StatusBadRequest)

			return
		}

		answer(writer, http.StatusOK)
	}}

	body, err := ask(t.Context(), t, workloadapitest.Serve(t, handler))
	if err != nil || body != answered {
		t.Fatalf("got %q, %v", body, err)
	}
}

// Never: a token to a wrong server. One whose certificate is from another authority,
// has another ID, or has run out gets no request at all.
func TestNoTokenForAWrongServer(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)

	for name, certificate := range map[string]*tls.Certificate{
		"another authority": spiffetest.NewAuthority(t, workloadapitest.Domain).Server(t),
		"another domain":    spiffetest.NewAuthority(t, "other.example.com").Server(t),
		"a worker's":        authority.Issue(t, []string{workerID}),
		"a workload's":      authority.Issue(t, []string{workloadID}),
		"run out": authority.Issue(t,
			[]string{spiffe.ServerID(authority.Domain).String()},
			spiffetest.Ends(time.Now().Add(-time.Minute))),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := new(counted)
			origin := workloadapitest.Listen(t, loopback(t, "127.0.0.1:0"), certificate, handler)
			access := workloadapitest.AccessTo(t, authority, origin)

			_, err := ask(t.Context(), t, access)
			// Another try can't get past it, so the end of the test's time isn't why.
			if !errors.Is(err, workloadapi.ErrWrongServer) || handler.requests.Load() != 0 ||
				errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("got %v after %d requests", err, handler.requests.Load())
			}

			saysNothingSecret(t, access, err)
		})
	}
}

// Never: a proxy from the environment, which would learn where the server is.
func TestNoProxyFromTheEnvironment(t *testing.T) {
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	var reached atomic.Bool

	go func() {
		conn, err := listener.Accept()
		if err == nil {
			reached.Store(true)

			_ = conn.Close()
		}
	}()

	t.Cleanup(func() { _ = listener.Close() })

	proxy := "http://" + listener.Addr().String()
	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "ALL_PROXY"} {
		t.Setenv(name, proxy)
	}

	t.Setenv("NO_PROXY", "")

	// A name that no computer has, and not this computer's own address, for which no
	// client would ask a proxy.
	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)
	access := workloadapitest.AccessTo(t, authority, "https://workload-api.invalid:8444")

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	_, err = ask(ctx, t, access)
	if !errors.Is(err, workloadapi.ErrAway) || reached.Load() {
		t.Fatalf("got %v, and the proxy was reached: %t", err, reached.Load())
	}
}

// Another try gets past a server that isn't ready, until the caller's deadline, and
// past no other refusal. Never: a token after a redirect, also to a server that could
// be trusted.
func TestCredentialsAsksAgain(t *testing.T) {
	t.Parallel()

	elsewhere := new(counted)
	other := workloadapitest.Serve(t, elsewhere)

	for _, status := range []int{
		http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout,
		http.StatusInternalServerError, http.StatusUnauthorized, http.StatusMovedPermanently,
		http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect,
	} {
		again := status >= http.StatusBadGateway
		handler := &counted{serve: func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Location", other.Origin+credentialsPath)
			writer.Header().Set("Content-Type", "application/problem+json")
			writer.WriteHeader(status)
			_, _ = io.WriteString(writer, `{"code":"Refused","detail":"quoted-by-the-server"}`)
		}}
		access := workloadapitest.Serve(t, handler)
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		_, err := ask(ctx, t, access)

		cancel()

		if !errors.Is(err, workloadapi.ErrRefused) || (handler.requests.Load() > 1) != again ||
			errors.Is(err, context.DeadlineExceeded) != again {
			t.Fatalf("%d: got %v after %d requests", status, err, handler.requests.Load())
		}

		saysNothingSecret(t, access, err)
	}

	if elsewhere.requests.Load() != 0 {
		t.Errorf("%d requests elsewhere", elsewhere.requests.Load())
	}
}

// Never: a workload that ends because the server was away for a moment. A server that
// comes back at the same address, with a certificate of the same authority, answers.
func TestCredentialsWaitsForAServerThatsAway(t *testing.T) {
	t.Parallel()

	listener := loopback(t, "127.0.0.1:0")
	address := listener.Addr().String()
	_ = listener.Close()

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)
	access := workloadapitest.AccessTo(t, authority, "https://"+address)
	result := make(chan error, 1)

	go func() {
		_, err := ask(t.Context(), t, access)
		result <- err
	}()

	<-time.After(time.Second)
	workloadapitest.Listen(t, loopback(t, address), authority.Server(t), new(counted))

	err := <-result
	if err != nil {
		t.Fatal(err)
	}
}

// What no later try could get past is refused at once.
func TestNewRefuses(t *testing.T) {
	t.Parallel()

	right := workloadapitest.Serve(t, new(counted))
	noToken, plain, noHost := right, right, right
	noToken.Token = handover.NewToken("")
	plain.Origin = "http://127.0.0.1:1"
	noHost.Origin = "https://:1"

	for _, access := range []handover.Access{noToken, plain, noHost} {
		_, err := workloadapi.New(access, nil)
		if err == nil {
			t.Errorf("took %v", access)
		}
	}
}

// A request for a token for models has one try, also while the server isn't ready.
func TestModelTokenTriesOnce(t *testing.T) {
	t.Parallel()

	handler := &counted{serve: func(writer http.ResponseWriter, _ *http.Request) {
		answer(writer, http.StatusServiceUnavailable)
	}}
	access := workloadapitest.Serve(t, handler)

	client, err := workloadapi.New(access, nil)
	if err != nil || client == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer client.Close()

	status, body, err := client.ModelToken(t.Context())
	if !errors.Is(err, workloadapi.ErrRefused) || status != http.StatusServiceUnavailable ||
		string(body) != answered || handler.requests.Load() != 1 {
		t.Fatalf("got %d %q, %v after %d requests", status, body, err, handler.requests.Load())
	}

	saysNothingSecret(t, access, err)
}

func workspaceServer(t *testing.T, bodies chan<- string, calls *atomic.Int32) handover.Access {
	t.Helper()

	codes := [...]int{http.StatusServiceUnavailable, http.StatusNoContent, http.StatusUnauthorized}
	serve := func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		bodies <- string(body)

		status := codes[min(int(calls.Add(1))-1, len(codes)-1)]

		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(status)

		if status != http.StatusNoContent {
			_, _ = io.WriteString(writer, `{"code":"Refused","detail":"quoted-by-the-server"}`)
		}
	}

	return workloadapitest.Serve(t, http.HandlerFunc(serve))
}

// RecordWorkspace asks again after 503 with the same body, and a refusal holds neither
// the server's text nor the token.
func TestRecordWorkspaceAsksAgain(t *testing.T) {
	t.Parallel()

	branch := "agent/fix"
	want := workload.InstanceWorkspace{Commit: strings.Repeat("a", 40), Branch: &branch}
	wantBody := `{"branch":"agent/fix","commit":"` + want.Commit + `"}`
	bodies := make(chan string, 3)

	var calls atomic.Int32

	access := workspaceServer(t, bodies, &calls)

	client, err := workloadapi.New(access, nil)
	if err != nil || client == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer client.Close()

	err = client.RecordWorkspace(t.Context(), instanceID, want)
	if err != nil {
		t.Fatal(err)
	}

	got := [2]string{<-bodies, <-bodies}
	if calls.Load() != 2 || got != [2]string{wantBody, wantBody} {
		t.Fatalf("got %d requests: %q", calls.Load(), got)
	}

	err = client.RecordWorkspace(t.Context(), instanceID, want)
	if err == nil || !errors.Is(err, workloadapi.ErrRefused) || calls.Load() != 3 {
		t.Fatalf("got %v after %d requests", err, calls.Load())
	}

	saysNothingSecret(t, access, err)
}

// loopback listens at address for a server, which closes it.
func loopback(t *testing.T, address string) net.Listener {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", address)
	if err != nil || listener == nil {
		t.Fatal(err)

		return new(net.TCPListener) // For the nil analyzer.
	}

	return listener
}
