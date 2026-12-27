// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream/llmupstreamtest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/sqlite"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	agyAPIHost  = "daily-cloudcode-pa.googleapis.com"
	agyInfoHost = "www.googleapis.com"
	agyRefresh  = "made-up-refresh-token"
	agySignIn   = `{"token":{"access_token":"` + routeValue +
		`","refresh_token":"` + agyRefresh + `","expiry":"2099-01-01T00:00:00Z"},"unified":true}`
	agyHead    = " HTTP/1.1\r\nHost: " + network.ModelName + "\r\nAuthorization: Bearer placeholder\r\n"
	agyRequest = "POST /v1internal:streamGenerateContent?alt=sse" + agyHead +
		"Content-Length: 2\r\n\r\n{}"
)

func createAgyProfile(t *testing.T, folder string, values secrets.ValueStore) {
	t.Helper()

	store, _, err := sqlite.Folder{State: folder, Log: nil}.Open(t.Context())
	requireOK(t, err)

	svc := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deploymentOf(t, store))

	var rec secret.Secret

	rec.ProjectID, rec.Type = defaultProject, secret.AgyLogin
	rec.Name, rec.Expiry = "agy", secret.ExpiryUnknown
	created, err := svc.Create(t.Context(), "tester", rec, []byte(agySignIn))
	requireOK(t, err)

	profiles := llmprofiles.New(store, store, svc)
	_, err = profiles.Create(t.Context(), defaultProject, "agy", "try", created.ID)
	requireOK(t, errors.Join(err, store.Close()))
}

func recordAgy(t *testing.T, seen, replies chan string) llmupstream.Options {
	t.Helper()

	cfg, roots := llmupstreamtest.Certify(t, agyAPIHost, agyInfoHost)

	return llmupstream.Options{
		Roots: roots,
		Dial: func(_ context.Context, _, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			near, far := net.Pipe()

			go func() {
				conn := tls.Server(far, cfg)
				for raw := readRequest(conn); raw != ""; raw = readRequest(conn) {
					seen <- host + "\n" + raw

					_, _ = io.WriteString(conn, <-replies)
				}

				_ = far.Close()
			}()

			return near, nil
		},
	}
}

func TestAgyReachesGoogle(t *testing.T) {
	t.Parallel()

	recorded, err := os.ReadFile("testdata/agy.http")
	requireOK(t, err)

	request := strings.ReplaceAll(strings.TrimSuffix(string(recorded), "\n"), "\n", "\r\n")

	seen, replies := make(chan string, 1), make(chan string, 1)
	upstream := recordAgy(t, seen, replies)
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "agy:try")
	infoReply := "HTTP/1.1 200 OK\r\nContent-Type: application/json\r\n" +
		"Content-Length: 19\r\n\r\n{\"email\":\"u@e.dev\"}"

	for _, item := range []struct{ req, host, reply string }{
		{request, agyAPIHost, "HTTP/1.1 200 OK\r\nContent-Length: 6\r\n\r\ntheirs"},
		{"GET /oauth2/v2/userinfo?alt=json" + agyHead + "\r\n", agyInfoHost, infoReply},
	} {
		replies <- item.reply

		got := text(t, ask(item.req)) //nolint:bodyclose // text closes it.
		want := item.host + "\n" + strings.NewReplacer(
			"Bearer placeholder", "Bearer "+routeValue,
			"Host: "+network.ModelName, "Host: "+item.host,
		).Replace(item.req)

		if sent := <-seen; sent != want || strings.Contains(got, agyRefresh) ||
			strings.Contains(got, routeValue) {
			t.Errorf("sent=%q want=%q got=%q", sent, want, got)
		}
	}
}

func TestAgyStream(t *testing.T) {
	t.Parallel()

	next := make(chan bool)
	upstream := llmupstreamtest.ServeTLS(t, agyAPIHost, events(next))
	ask := harness(t, serveModels(t, upstream, new(httpapi.Requests)), "agy:try")
	req := "POST /v1internal:streamGenerateContent?alt=sse" + agyHead +
		"Content-Length: 2\r\n\r\n{}"
	ans := ask(req)
	first := make([]byte, len("data: one\n\n"))
	_, err := io.ReadFull(ans.Body, first)

	if err != nil || string(first) != "data: one\n\n" {
		t.Fatalf("got %q, %v", first, err)
	}

	next <- false

	rest, readErr := io.ReadAll(ans.Body)
	requireOK(t, errors.Join(readErr, ans.Body.Close()))

	if string(rest) != "data: two\n\n" {
		t.Errorf("rest %q", rest)
	}
}

type fakeAgyRefresher struct {
	next    string
	calls   atomic.Int64
	started chan struct{}
	once    sync.Once
	release chan struct{}
}

func (*fakeAgyRefresher) Create(
	context.Context, string, secrets.Person, port.SecretOptions,
) (port.SecretResult, error) {
	return port.SecretResult{}, secret.ErrSecretStoreUnavailable
}

func (*fakeAgyRefresher) Check(
	context.Context, string, port.SecretValue,
) (port.SecretAccount, error) {
	return port.SecretAccount{Name: "", Expires: time.Time{}}, nil
}

func (f *fakeAgyRefresher) Refresh(
	ctx context.Context, _ string, _ port.SecretValue,
) (port.SecretResult, error) {
	f.calls.Add(1)
	f.once.Do(func() { close(f.started) })

	select {
	case <-f.release:
	case <-ctx.Done():
		return port.SecretResult{}, fmt.Errorf("wait for renewal release: %w", ctx.Err())
	}

	var result port.SecretResult

	result.Value = port.NewSecretValue([]byte(f.next))

	return result, nil
}

func unifiedAgyJSON(access, refresh string, expiry time.Time) string {
	return fmt.Sprintf(
		`{"token":{"access_token":%q,"token_type":"Bearer","refresh_token":%q,"expiry":%q},`+
			`"auth_method":"consumer","unified":true}`,
		access, refresh, expiry.UTC().Format(time.RFC3339),
	)
}

func createUnifiedAgy(
	t *testing.T, state string, values secrets.ValueStore, value string,
) (string, string) {
	t.Helper()

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	deployment := deploymentOf(t, store)
	svc := secrets.New(store, values, store, &fakeLock{nil}, slog.Default(), deployment)

	var rec secret.Secret

	rec.ProjectID, rec.Type = defaultProject, secret.AgyLogin
	rec.Name, rec.Expiry = "agy", secret.ExpiryUnknown
	created, err := svc.Create(t.Context(), "tester", rec, []byte(value))
	requireOK(t, err)

	_, err = llmprofiles.New(store, store, svc).Create(
		t.Context(), defaultProject, "agy", "try", created.ID,
	)
	requireOK(t, errors.Join(err, store.Close()))

	return deployment, created.ID
}

func startAgyServer(
	t *testing.T, logs *bytes.Buffer, state string, values secrets.ValueStore,
	agy secrets.Provider, upstream llmupstream.Options,
) (func(target, body string) (int, string), func() error) {
	t.Helper()

	cfg := listenerConfig("127.0.0.1", filepath.Join(socketFolder(t), "s"))
	cfg.Folders.Store, cfg.Folders.Link = state, filepath.Join(state, "link.sock")

	addresses, done := make(chan string, 2), make(chan error, 1)
	log := slog.New(listenerLog{slog.NewTextHandler(logs, nil), addresses})
	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	providers := secretProviders()
	providers[secret.AgyLogin] = agy

	go func() { done <- run(ctx, log, cfg, values, providers, upstream, nil) }()

	for range 2 {
		select {
		case <-addresses:
		case err := <-done:
			t.Fatal(err)
		}
	}

	return caller(t, unixNetwork, cfg.Server.Socket), func() error {
		cancel()

		return <-done
	}
}

type agyReply struct {
	status     int
	full, body string
}

func agyProxy(t *testing.T, socket string) func(host, message string) agyReply {
	t.Helper()

	authority, err := llmproxy.NewCA(network.AgyOAuthHost)
	if authority == nil {
		t.Fatal(err)

		return nil
	}

	proxy, err := llmproxy.New(authority, llmlink.New(func(ctx context.Context) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, unixNetwork, socket)
	}, "workload", "agy:try", func(context.Context) {}), network.AgyOAuthHost)
	requireOK(t, err)

	done := make(chan struct{})

	go func() {
		defer close(done)

		proxy.Run(t.Context())
	}()

	t.Cleanup(func() { <-done })

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(authority.CertificatePEM())

	return func(host, message string) agyReply {
		t.Helper()

		var cfg tls.Config

		cfg.ServerName, cfg.RootCAs = host, roots

		tunnel, err := proxy.Dial(t.Context(), host, 443)
		requireOK(t, err)

		conn := tls.Client(tunnel, &cfg)
		_, err = io.WriteString(conn, message)
		requireOK(t, err)

		ans := readAnswer(t, conn, message)
		body, readErr := io.ReadAll(ans.Body)
		closeErr := ans.Body.Close()

		var whole strings.Builder

		ans.Body = io.NopCloser(bytes.NewReader(body))
		writeErr := ans.Write(&whole)
		requireOK(t, errors.Join(readErr, closeErr, writeErr))

		return agyReply{status: ans.StatusCode, full: whole.String(), body: string(body)}
	}
}

// TestAgyUnifiedMarkedTokenAndRenewal proves that POST /token returns only the
// placeholder, two concurrent model requests trigger one renewal that saves the
// new version, and neither marker leaves the server in replies or logs.
func TestAgyUnifiedMarkedTokenAndRenewal(t *testing.T) {
	t.Parallel()

	const (
		oldAccess  = "marker-agy-access-v1"
		oldRefresh = "marker-agy-refresh-v1"
		newAccess  = "marker-agy-access-v2"
		newRefresh = "marker-agy-refresh-v2"
		wantToken  = `{"access_token":"placeholder","expires_in":3600,"token_type":"Bearer"}`
		tokenReq   = "POST /token HTTP/1.1\r\nHost: " + network.AgyOAuthHost + "\r\n" +
			"Content-Type: application/x-www-form-urlencoded\r\nContent-Length: 43\r\n\r\n" +
			"grant_type=refresh_token&refresh_token=fake"
	)

	var (
		logs          bytes.Buffer
		upstreamCalls atomic.Int64
	)

	oldFile := unifiedAgyJSON(oldAccess, oldRefresh, time.Now().Add(2*time.Minute))
	newFile := unifiedAgyJSON(newAccess, newRefresh, time.Now().Add(time.Hour))
	state, values := stateFolder(t), secretstoretest.NewFake(0)
	deployment, secretID := createUnifiedAgy(t, state, values, oldFile)
	refresher := &fakeAgyRefresher{
		next: newFile, calls: atomic.Int64{}, started: make(chan struct{}),
		once: sync.Once{}, release: make(chan struct{}),
	}
	upstream := llmupstreamtest.ServeTLS(
		t,
		agyAPIHost,
		func(writer http.ResponseWriter, req *http.Request) {
			upstreamCalls.Add(1)

			if got := req.Header.Get("Authorization"); got != "Bearer "+newAccess {
				t.Errorf("upstream Authorization = %q, want renewed token", got)
			}

			_, _ = io.WriteString(writer, "ok")
		},
	)

	send, stop := startAgyServer(t, &logs, state, values, refresher, upstream)
	ask := agyProxy(t, filepath.Join(state, "link.sock"))

	tok := ask(network.AgyOAuthHost, tokenReq)
	if tok.status != http.StatusOK || tok.body != wantToken || upstreamCalls.Load() != 0 {
		t.Fatalf("token: %d %q upstream=%d", tok.status, tok.body, upstreamCalls.Load())
	}

	answers := sendTwoModelRequests(ask, agyRequest, send, refresher)

	requireOK(t, stop())

	checkAgyRenewalState(t, state, values, deployment, secretID, newFile, refresher.calls.Load(),
		upstreamCalls.Load())
	checkAgyReplies(t, tok, answers, logs.String(),
		oldAccess, oldRefresh, newAccess, newRefresh)
}

func sendTwoModelRequests(
	ask func(host, message string) agyReply, modelReq string,
	send func(target, body string) (int, string), refresher *fakeAgyRefresher,
) [2]agyReply {
	var (
		answers [2]agyReply
		wait    sync.WaitGroup
	)

	for i := range answers {
		wait.Go(func() { answers[i] = ask(network.ModelName, modelReq) })
	}

	<-refresher.started

	for status := ""; !strings.Contains(status, `"requests":2,`); {
		_, status = send("GET /api/v1/server", "")
	}

	<-time.After(50 * time.Millisecond)
	close(refresher.release)
	wait.Wait()

	return answers
}

func checkAgyReplies(
	t *testing.T, tok agyReply, answers [2]agyReply, logged string, markers ...string,
) {
	t.Helper()

	combined := tok.full + answers[0].full + answers[1].full + logged
	for i, ans := range answers {
		if ans.status != http.StatusOK || ans.body != "ok" {
			t.Errorf("answer %d = %d %q", i, ans.status, ans.body)
		}
	}

	for _, marker := range markers {
		if strings.Contains(combined, marker) {
			t.Errorf("marker %q appeared in guest reply or log", marker)
		}
	}
}

func checkAgyRenewalState(
	t *testing.T, state string, values secrets.ValueStore,
	deployment, secretID, wantFile string, refreshes, upstream int64,
) {
	t.Helper()

	if refreshes != 1 || upstream != 2 {
		t.Errorf("refreshes=%d upstream=%d, want 1 and 2", refreshes, upstream)
	}

	saved, err := values.Get(t.Context(), secret.Key(deployment, secretID, 2))
	if err != nil || string(saved) != wantFile {
		t.Errorf("saved version 2 = %q, %v", saved, err)
	}

	store, _, err := sqlite.Folder{State: state, Log: nil}.Open(t.Context())
	requireOK(t, err)

	rec, readErr := store.ReadSecret(t.Context(), secretID)
	requireOK(t, errors.Join(readErr, store.Close()))

	if rec.Version != 2 {
		t.Errorf("secret version = %d, want 2", rec.Version)
	}
}
