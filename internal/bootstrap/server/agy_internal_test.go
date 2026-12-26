// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/app/llmprofiles"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	agyAPIHost  = "daily-cloudcode-pa.googleapis.com"
	agyInfoHost = "www.googleapis.com"
	agyRefresh  = "made-up-refresh-token"
	agySignIn   = `{"token":{"access_token":"` + routeValue +
		`","refresh_token":"` + agyRefresh + `","expiry":"2099-01-01T00:00:00Z"},"unified":true}`
	agyHead = " HTTP/1.1\r\nHost: " + llmproxy.Name + "\r\nAuthorization: Bearer placeholder\r\n"
)

func createAgyProfile(t *testing.T, folder string, values port.SecretValueStore) {
	t.Helper()

	store, err := openStore(t.Context(), folder)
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

func recordAgy(t *testing.T, seen, replies chan string) (llmupstream.Dial, *x509.CertPool) {
	t.Helper()

	cfg, roots := certify(t, agyAPIHost, agyInfoHost)

	return func(_ context.Context, _, addr string) (net.Conn, error) {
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
	}, roots
}

func TestAgyReachesGoogle(t *testing.T) {
	t.Parallel()

	recorded, err := os.ReadFile("testdata/agy.http")
	requireOK(t, err)

	request := strings.ReplaceAll(strings.TrimSuffix(string(recorded), "\n"), "\n", "\r\n")

	seen, replies := make(chan string, 1), make(chan string, 1)
	dial, roots := recordAgy(t, seen, replies)
	ask := harness(t, serveModels(t, dial, roots, new(httpapi.Requests)), "agy:try")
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
			"Host: "+llmproxy.Name, "Host: "+item.host,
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
	dial, roots := serveTLS(t, agyAPIHost, events(next))
	ask := harness(t, serveModels(t, dial, roots, new(httpapi.Requests)), "agy:try")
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
