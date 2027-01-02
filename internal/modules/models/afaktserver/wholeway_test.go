// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktserver_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/models/afaktworkloadproxy"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/modules/models/internal/store"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/egress"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	project    = "project_01kc000000e008000000000001"
	githubHost = "api.github.com"

	claudeSignIn = "made-up-claude-token"
	account      = "acct-made-up-for-this-test"
	codexAccess  = "e30.eyJleHAiOjI1MzQwMjMwMDc5OX0.made-up"
	codexFile    = `{"auth_mode":"chatgpt","tokens":{"access_token":"` + codexAccess +
		`","account_id":"` + account + `","refresh_token":"made-up-refresh","id_token":"made-up-id"}}`
)

var errNoRenewal = errors.New("no sign-in here is due")

// secretFake is one secret, as the module of secrets would tell of it.
type secretFake struct {
	record secrets.Secret
	value  string
}

func (f secretFake) ReadSecret(context.Context, string) (secrets.Secret, error) {
	return f.record, nil
}

func (f secretFake) GetSecretsByIDs(
	_ context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	found := make(map[string]secrets.Secret, len(ids))
	for _, id := range ids {
		if id == f.record.ID {
			found[id] = f.record
		}
	}

	return found, nil
}

func (f secretFake) GrantForProfile(context.Context, string) (secrets.Grant, error) {
	return secrets.NewGrant("grant", f.record.ID, f.record.Version, []byte(f.value)), nil
}

func (secretFake) Refresh(context.Context, string, uint64) error { return errNoRenewal }

// serverFor runs a server with one profile of the provider until the test ends. It returns what the model proxy sends
// its requests through.
func serverFor(
	t *testing.T, provider models.Provider, value string, upstream llmupstream.Options,
) *toServer {
	t.Helper()

	var secret secretFake

	secret.value = value
	secret.record.ID = secrets.NewID(time.Now(), idbytes.New())
	secret.record.ProjectID, secret.record.Type = project, provider.SecretType()
	secret.record.Version, secret.record.State = 1, secrets.Ready

	handle := sqlitetest.Open(t, afaktserver.Migrations()).For("models")

	var profile models.Profile

	profile.ID, profile.ProjectID = models.NewID(time.Now(), idbytes.New()), project
	profile.Ref, profile.SecretID = models.Ref{Provider: provider, Name: "try"}, secret.record.ID

	err := store.New(handle).InsertLLMProfile(t.Context(), profile)
	if err != nil {
		t.Fatal(err)
	}

	module, err := afaktserver.New(afaktserver.Deps{
		DB: handle, Secrets: secret, ProjectID: project, Log: slog.New(slog.DiscardHandler),
		Provider: &upstream,
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return serve(t, module, string(provider)+":try")
}

// serve puts the module's model requests on a server, as the workload API does once it has checked who asks.
func serve(t *testing.T, module *afaktserver.Module, profile string) *toServer {
	t.Helper()

	server := httptest.NewUnstartedServer(http.HandlerFunc(
		func(writer http.ResponseWriter, request *http.Request) {
			module.ServeModelRequest(writer, request, "workload-1", profile)
		},
	))
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)

	return &toServer{server}
}

// toServer sends each request to the server, as the proxy's link does.
type toServer struct{ server *httptest.Server }

func (s toServer) RoundTrip(request *http.Request) (*http.Response, error) {
	sent := request.Clone(request.Context())
	sent.URL.Host = s.server.Listener.Addr().String()

	response, err := s.server.Client().Transport.RoundTrip(sent)
	if err != nil {
		return nil, fmt.Errorf("send to the server: %w", err)
	}

	return response, nil
}

// workloadClient runs the model proxy of a workload, and returns a client in that
// workload: it trusts the proxy's authority alone, and every connection goes to the proxy.
func workloadClient(
	t *testing.T, profile string, server http.RoundTripper,
) *http.Client {
	t.Helper()

	proxy, err := afaktworkloadproxy.New(afaktworkloadproxy.Deps{
		Log:     slog.New(slog.DiscardHandler),
		Profile: profile,
		Server:  server,
		Hosts: map[string]http.Handler{
			githubHost: http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(writer, "the caller's handler")
			}),
		},
	})
	if err != nil || proxy == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)

	go func() { done <- proxy.Run(ctx) }()

	t.Cleanup(func() {
		cancel()

		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	return clientThrough(t, proxy)
}

// clientThrough returns a client that trusts the proxy's authority alone, and whose
// every connection goes to the proxy.
func clientThrough(t *testing.T, proxy *afaktworkloadproxy.Module) *http.Client {
	t.Helper()

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(proxy.CertificatePEM()) {
		t.Fatal("no certificate to trust")
	}

	var transport http.Transport

	transport.DialTLSContext = func(ctx context.Context, _, address string) (net.Conn, error) {
		name, _, err := net.SplitHostPort(address)
		if err != nil {
			return nil, errors.Join(err)
		}

		conn, err := proxy.Dial(ctx, name, 443)
		if err != nil {
			return nil, errors.Join(err)
		}

		var config tls.Config

		config.MinVersion, config.RootCAs, config.ServerName = tls.VersionTLS13, roots, name

		return tls.Client(conn, &config), nil
	}
	t.Cleanup(transport.CloseIdleConnections)

	var client http.Client

	client.Transport, client.Timeout = &transport, time.Minute

	return &client
}

// fetch returns the status and the body of the answer to request.
func fetch(t *testing.T, client *http.Client, request *http.Request) (int, string) {
	t.Helper()

	response, err := client.Do(request)
	if err != nil || response == nil {
		t.Fatal(err)

		return 0, "" // For the nil analyzer.
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}

	return response.StatusCode, string(body)
}

// way is one provider's way from a workload to its API.
type way struct {
	provider                  models.Provider
	value, host, path         string
	authorization, gotAccount string
}

// A model request of a Claude Code workload reaches the provider with the sign-in in
// place of the placeholder, and the answer comes back.
func TestWholeWayClaudeCode(t *testing.T) {
	t.Parallel()

	wholeWay(t, way{
		models.ClaudeCode, claudeSignIn, "api.anthropic.com", "/v1/messages",
		"Bearer " + claudeSignIn, "",
	})
}

// A Codex request also gets the account of its sign-in.
func TestWholeWayCodex(t *testing.T) {
	t.Parallel()

	wholeWay(t, way{
		models.Codex, codexFile, "chatgpt.com", "/backend-api/codex/responses",
		"Bearer " + codexAccess, account,
	})
}

// A lost answer after the provider gets the request must not cause a second call.
func TestModelRequestIsNotReplayedAfterDisconnect(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var calls atomic.Int64

	arrived := make(chan struct{})
	upstream := llmupstreamtest.ServeTLS(t, "api.anthropic.com",
		func(_ http.ResponseWriter, _ *http.Request) {
			if calls.Add(1) == 1 {
				close(arrived)
				<-ctx.Done()
			}
		})
	server := serverFor(t, models.ClaudeCode, claudeSignIn, upstream)
	client := workloadClient(t, "claude-code:try", server)

	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		"https://"+egress.ModelName+"/v1/messages", strings.NewReader(`{"stream":true}`))
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	request.Header.Set("Authorization", "Bearer "+models.ModelPlaceholder)

	go func() {
		select {
		case <-arrived:
			server.server.CloseClientConnections()
		case <-ctx.Done():
		}
	}()

	response, err := client.Do(request)
	if response != nil {
		_ = response.Body.Close()
	}

	if err == nil || ctx.Err() != nil || calls.Load() != 1 {
		t.Fatalf("after disconnect: response=%v, error=%v, provider calls=%d",
			response, err, calls.Load())
	}
}

func wholeWay(t *testing.T, test way) {
	t.Helper()

	const sent = `{"stream":true}`

	arrived := make(chan string, 1)
	upstream := llmupstreamtest.ServeTLS(t, test.host,
		func(writer http.ResponseWriter, request *http.Request) {
			body, _ := io.ReadAll(request.Body)
			arrived <- strings.Join([]string{
				request.Host, request.URL.Path, request.Header.Get("Authorization"),
				request.Header.Get("Chatgpt-Account-Id"), string(body),
			}, " | ")

			_, _ = io.WriteString(writer, "data: OK")
		})

	client := workloadClient(t, string(test.provider)+":try",
		serverFor(t, test.provider, test.value, upstream))

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
		"https://"+egress.ModelName+test.path, strings.NewReader(sent))
	if err != nil || request == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	request.Header.Set("Authorization", "Bearer "+models.ModelPlaceholder)

	status, answer := fetch(t, client, request)
	if status != http.StatusOK || answer != "data: OK" {
		t.Fatalf("got %d %q", status, answer)
	}

	want := strings.Join([]string{
		test.host, test.path, test.authorization, test.gotAccount, sent,
	}, " | ")
	if got := <-arrived; got != want {
		t.Errorf("the provider got %q, want %q", got, want)
	}

	checkExtraHost(t, client)
}

// checkExtraHost expects the same client to trust the authority for the caller's
// extra host, and the caller's handler to answer it.
func checkExtraHost(t *testing.T, client *http.Client) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet,
		"https://"+githubHost+"/user", nil)
	if err != nil {
		t.Fatal(err)
	}

	status, answer := fetch(t, client, request)
	if status != http.StatusOK || answer != "the caller's handler" {
		t.Errorf("%s: got %d %q", githubHost, status, answer)
	}
}
