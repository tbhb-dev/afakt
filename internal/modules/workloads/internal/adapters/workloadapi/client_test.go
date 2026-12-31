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
)

const (
	instanceID = "workload_instance_01kc000000e008000000000002"
	answered   = `{"credentials":[]}`
	// The one route that the client asks.
	credentialsPath = "/v1/workload-instances/" + instanceID + "/credentials"
	testLimit       = 30 * time.Second
)

// counted is a handler that notes what reached it.
type counted struct {
	requests atomic.Int32
	serve    func(http.ResponseWriter, *http.Request, int32)
}

// serving is a handler that notes what reached it, and answers with serve.
func serving(serve func(http.ResponseWriter, *http.Request, int32)) *counted {
	handler := new(counted)
	handler.serve = serve

	return handler
}

func (c *counted) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	number := c.requests.Add(1)

	if c.serve == nil {
		answer(writer, http.StatusOK)

		return
	}

	c.serve(writer, request, number)
}

func answer(writer http.ResponseWriter, status int) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = io.WriteString(writer, answered)
}

// ask asks for the credentials once, and returns the body of the answer.
func ask(ctx context.Context, t *testing.T, access handover.Access) (string, error) {
	t.Helper()

	client, err := workloadapi.New(access)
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
	if err != nil {
		t.Fatal(err)
	}

	return string(body), nil
}

// saysNothingSecret fails if the error quotes the token, the answer or the address.
func saysNothingSecret(t *testing.T, access handover.Access, err error) {
	t.Helper()

	said := err.Error()
	for _, secret := range []string{
		workloadapitest.Token, answered, "quoted-by-the-server",
		strings.TrimPrefix(access.Origin, "https://"),
	} {
		if strings.Contains(said, secret) {
			t.Errorf("the error quotes %q: %s", secret, said)
		}
	}
}

// The request has the token, goes over HTTP/2 and TLS, and shows no certificate.
func TestCredentials(t *testing.T) {
	t.Parallel()

	handler := serving(func(writer http.ResponseWriter, request *http.Request, _ int32) {
		if request.ProtoMajor != 2 || request.TLS == nil ||
			request.TLS.Version != tls.VersionTLS13 || len(request.TLS.PeerCertificates) != 0 ||
			request.Method != http.MethodGet ||
			request.URL.String() != credentialsPath ||
			request.Header.Get("Authorization") != "Bearer "+workloadapitest.Token {
			answer(writer, http.StatusBadRequest)

			return
		}

		answer(writer, http.StatusOK)
	})
	server := workloadapitest.Serve(t, handler)

	body, err := ask(t.Context(), t, server.Access)
	if err != nil || body != answered {
		t.Fatalf("got %q, %v", body, err)
	}
}

// Never: a token to a wrong server. One whose certificate is from another authority,
// has another ID, or has run out gets no request at all.
func TestNoTokenForAWrongServer(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)

	worker, err := spiffe.WorkerID(authority.Domain, "01kd2y8m3zf5s9q7v4x6n0t1ab")
	if err != nil {
		t.Fatal(err)
	}

	for name, certificate := range map[string]*tls.Certificate{
		"another authority": spiffetest.NewAuthority(t, workloadapitest.Domain).Server(t),
		"another domain":    spiffetest.NewAuthority(t, "other.example.com").Server(t),
		"a worker's":        authority.Issue(t, []string{worker.String()}),
		"a workload's": authority.Issue(t, []string{
			"spiffe://" + workloadapitest.Domain + "/workload/01kd2y9a7wq3e5r8t2y6u4i0pb",
		}),
		"run out": authority.Issue(t,
			[]string{spiffe.ServerID(authority.Domain).String()},
			spiffetest.Ends(time.Now().Add(-time.Minute))),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handler := new(counted)
			listener := loopback(t, "127.0.0.1:0")
			origin := workloadapitest.Listen(t, listener, certificate, handler)
			access := workloadapitest.AccessTo(t, authority, origin)
			started := time.Now()

			_, err := ask(t.Context(), t, access)
			if !errors.Is(err, workloadapi.ErrWrongServer) || handler.requests.Load() != 0 {
				t.Fatalf("got %v after %d requests", err, handler.requests.Load())
			}

			// Another try can't get past it.
			if took := time.Since(started); took > testLimit/2 {
				t.Errorf("gave up after %s", took)
			}

			saysNothingSecret(t, access, err)
		})
	}
}

// Never: a token after a redirect, also to a server that could be trusted.
func TestNoRedirect(t *testing.T) {
	t.Parallel()

	for _, status := range []int{
		http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			elsewhere := new(counted)
			other := workloadapitest.Serve(t, elsewhere)
			handler := serving(func(writer http.ResponseWriter, request *http.Request, _ int32) {
				http.Redirect(writer, request, other.Access.Origin+credentialsPath, status)
			})
			server := workloadapitest.Serve(t, handler)

			_, err := ask(t.Context(), t, server.Access)
			if !errors.Is(err, workloadapi.ErrRefused) || elsewhere.requests.Load() != 0 ||
				handler.requests.Load() != 1 {
				t.Fatalf("got %v, and %d requests elsewhere", err, elsewhere.requests.Load())
			}

			saysNothingSecret(t, server.Access, err)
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

// refusingOnce answers the first request with status, and the next ones with the
// credentials.
func refusingOnce(status int) *counted {
	return serving(func(writer http.ResponseWriter, _ *http.Request, number int32) {
		if number > 1 {
			answer(writer, http.StatusOK)

			return
		}

		writer.Header().Set("Content-Type", "application/problem+json")
		writer.WriteHeader(status)
		_, _ = io.WriteString(writer, `{"code":"Refused","detail":"quoted-by-the-server"}`)
	})
}

// Another try gets past a server that's away or not ready, and past nothing else.
func TestCredentialsAsksAgain(t *testing.T) {
	t.Parallel()

	for status, again := range map[int]bool{
		http.StatusServiceUnavailable:  true,
		http.StatusBadGateway:          true,
		http.StatusUnauthorized:        false,
		http.StatusForbidden:           false,
		http.StatusNotFound:            false,
		http.StatusConflict:            false,
		http.StatusInternalServerError: false,
	} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			handler := refusingOnce(status)
			server := workloadapitest.Serve(t, handler)

			body, err := ask(t.Context(), t, server.Access)
			if again {
				if err != nil || body != answered || handler.requests.Load() != 2 {
					t.Fatalf("got %q, %v after %d requests", body, err, handler.requests.Load())
				}

				return
			}

			if !errors.Is(err, workloadapi.ErrRefused) || handler.requests.Load() != 1 {
				t.Fatalf("got %v after %d requests", err, handler.requests.Load())
			}

			saysNothingSecret(t, server.Access, err)
		})
	}
}

// Never: a workload that ends because the server was away for a moment. A server that
// comes back at the same address, with a certificate of the same authority, answers.
func TestCredentialsWaitsForAServerThatsAway(t *testing.T) {
	t.Parallel()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return
	}

	address := listener.Addr().String()

	err = listener.Close()
	if err != nil {
		t.Fatal(err)
	}

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)
	access := workloadapitest.AccessTo(t, authority, "https://"+address)
	result := make(chan error, 1)
	certificate := authority.Server(t)

	go func() {
		_, err := ask(t.Context(), t, access)
		result <- err
	}()

	select {
	case err := <-result:
		t.Fatalf("gave up on a server that's away: %v", err)
	case <-time.After(5 * time.Second):
	}

	workloadapitest.Listen(t, loopback(t, address), certificate, new(counted))

	select {
	case err = <-result:
	case <-time.After(testLimit):
		t.Fatal("no answer from the server that came back")
	}

	if err != nil {
		t.Fatal(err)
	}
}

// The request ends with its context, with the error in our own words.
func TestCredentialsEndsWithItsContext(t *testing.T) {
	t.Parallel()

	handler := serving(func(writer http.ResponseWriter, _ *http.Request, _ int32) {
		answer(writer, http.StatusServiceUnavailable)
	})
	server := workloadapitest.Serve(t, handler)

	ctx, cancel := context.WithTimeout(t.Context(), 700*time.Millisecond)
	defer cancel()

	_, err := ask(ctx, t, server.Access)
	if !errors.Is(err, workloadapi.ErrRefused) || !errors.Is(err, context.DeadlineExceeded) ||
		handler.requests.Load() < 2 {
		t.Fatalf("got %v after %d requests", err, handler.requests.Load())
	}

	saysNothingSecret(t, server.Access, err)
}

func TestNewRefusesWhatItCannotCheck(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)
	right := workloadapitest.AccessTo(t, authority, "https://127.0.0.1:1")

	for name, change := range map[string]func(*handover.Access){
		"nothing": func(a *handover.Access) {
			var none handover.Access

			*a = none
		},
		"no trust domain": func(a *handover.Access) { a.TrustDomain = "" },
		"no bundle":       func(a *handover.Access) { a.TrustBundle = nil },
		"a broken bundle": func(a *handover.Access) { a.TrustBundle = []byte(`{"keys":1}`) },
		"no encryption":   func(a *handover.Access) { a.Origin = "http://127.0.0.1:1" },
		"no address":      func(a *handover.Access) { a.Origin = "" },
	} {
		access := right
		change(&access)

		_, err := workloadapi.New(access)
		if err == nil {
			t.Errorf("%s: took %v", name, access)
		}
	}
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
