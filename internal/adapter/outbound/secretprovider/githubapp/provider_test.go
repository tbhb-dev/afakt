// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubapp_test

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubapp"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	vendorMessage = "vendor-message-canary"
	validApp      = `{"client_id":"` + testClientID + `","name":"Test App","id":123}`
)

var errVendor = errors.New(vendorMessage)

type keyPerson struct {
	port.SecretPerson

	value    port.SecretValue
	err      error
	question port.SecretQuestion
}

func (p *keyPerson) Ask(_ context.Context, question port.SecretQuestion) (port.SecretValue, error) {
	p.question = question

	return p.value, p.err
}

//nolint:paralleltest // Captures the default logger for leak assertions.
func TestCreate(t *testing.T) {
	logs := captureLogs(t)

	key := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(genRSA(t, 2048)))
	person := new(keyPerson)
	person.value = port.NewSecretValue(key)

	provider := githubapp.New(nil, nil)
	options := port.SecretOptions{ClientID: testClientID, Browser: false}

	result, err := provider.Create(t.Context(), "", person, options)
	if err != nil || !person.question.Hidden || !person.question.File {
		t.Fatalf("create: %v, question: %+v", err, person.question)
	}

	if !result.Expires.IsZero() || !result.AccessExpires.IsZero() {
		t.Fatal("unexpected created value")
	}

	var noID port.SecretOptions

	_, err = provider.Create(t.Context(), "", person, noID)
	assertInvalid(t, err, string(key))

	person.value = port.NewSecretValue([]byte(vendorMessage))
	_, err = provider.Create(t.Context(), "", person, options)
	assertInvalid(t, err, vendorMessage)

	person.err = errVendor
	_, err = provider.Create(t.Context(), "", person, options)
	assertCode(t, err, port.SecretInternal)
	noLeak(t, fmt.Sprint(err, logs.String()), string(key), "PRIVATE KEY", vendorMessage)
}

// loopbackClient routes the fixed GitHub hostname to a TLS test server.
func loopbackClient(t *testing.T, server *httptest.Server) *http.Client {
	t.Helper()

	client := server.Client()

	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatal("expected HTTP transport")
	}

	transport.TLSClientConfig.ServerName = "example.com"
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		var dialer net.Dialer

		return dialer.DialContext(ctx, network, server.Listener.Addr().String())
	}

	return client
}

func assertCode(t *testing.T, err error, code port.SecretCode) {
	t.Helper()

	if code == "" && err == nil {
		return
	}

	got, ok := errors.AsType[*port.SecretError](err)
	if !ok || got.Code != code || got.Granted {
		t.Errorf("expected code %q, got an unexpected error", code)
	}
}

type responseCase struct {
	status     int
	body, date string
	code       port.SecretCode
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	var logs bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	return &logs
}

func responseServer(t *testing.T, response responseCase) (*httptest.Server, chan string) {
	t.Helper()

	requests := make(chan string, 12)
	handler := func(out http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet || req.URL.Path != "/app" || req.Host != "api.github.com" {
			t.Error("unexpected request destination")
		}

		auth := req.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			t.Error("expected bearer authentication")
		}

		requests <- strings.TrimPrefix(auth, "Bearer ")

		out.Header()["Date"] = nil

		if response.date != "" {
			out.Header().Set("Date", response.date)
		}

		out.Header().Set("Location", "/redirected")
		out.WriteHeader(response.status)
		_, _ = io.WriteString(out, response.body)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server, requests
}

func responseCases(now time.Time) map[string]responseCase {
	date := now.Format(http.TimeFormat)
	oldDate := now.Add(-2 * time.Minute).Format(http.TimeFormat)
	newDate := now.Add(2 * time.Minute).Format(http.TimeFormat)
	large := validApp + strings.Repeat(" ", 256<<10)

	return map[string]responseCase{
		"accepted": {200, validApp, date, ""},
		"wrong App": {
			200, `{"client_id":"other","name":"Test App"}`, date, port.SecretValueInvalid,
		},
		"missing client": {200, `{"name":"Test App"}`, date, port.SecretCheckFailed},
		"missing name": {
			200, `{"client_id":"` + testClientID + `"}`, date, port.SecretCheckFailed,
		},
		"malformed":      {200, vendorMessage, date, port.SecretCheckFailed},
		"trailing data":  {200, validApp + vendorMessage, date, port.SecretCheckFailed},
		"oversized":      {200, large, date, port.SecretCheckFailed},
		"refused":        {401, vendorMessage, date, port.SecretValueRefused},
		"clock ahead":    {401, vendorMessage, oldDate, port.SecretCheckFailed},
		"clock behind":   {401, vendorMessage, newDate, port.SecretCheckFailed},
		"missing Date":   {401, vendorMessage, "", port.SecretCheckFailed},
		"invalid Date":   {401, vendorMessage, vendorMessage, port.SecretCheckFailed},
		"not found":      {404, vendorMessage, date, port.SecretValueRefused},
		"forbidden":      {403, vendorMessage, date, port.SecretCheckFailed},
		"rate limit":     {429, vendorMessage, date, port.SecretCheckFailed},
		"server failure": {500, vendorMessage, date, port.SecretCheckFailed},
		"redirect":       {302, vendorMessage, date, port.SecretCheckFailed},
	}
}

//nolint:paralleltest // Captures the default logger for leak assertions.
func TestCheckResponses(t *testing.T) {
	now := time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC)
	key := genRSA(t, 2048)
	raw := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(key))
	person := new(keyPerson)
	person.value = port.NewSecretValue(raw)

	options := port.SecretOptions{ClientID: testClientID, Browser: false}

	result, err := githubapp.New(nil, nil).Create(t.Context(), "", person, options)
	if err != nil {
		t.Fatal(err)
	}

	logs := captureLogs(t)

	for name, response := range responseCases(now) {
		t.Run(name, func(t *testing.T) {
			server, requests := responseServer(t, response)

			provider := githubapp.New(loopbackClient(t, server), func() time.Time { return now })
			account, err := provider.Check(t.Context(), "", result.Value)
			assertCode(t, err, response.code)

			var expected port.SecretAccount

			if response.code == "" {
				expected = port.SecretAccount{ClientID: testClientID, Name: "Test App"}
			}

			if account != expected {
				t.Fatal("unexpected account")
			}

			t.Logf("App: %s", account.Name)

			if len(requests) != 1 {
				t.Fatal("expected one request")
			}

			token := <-requests
			verifyJWT(t, token, &key.PublicKey, now)
			noLeak(t, fmt.Sprintf("%v %+v %#v %s", err, err, err, logs.String()),
				string(bytes.TrimSpace(raw)), "PRIVATE KEY", token, vendorMessage)
		})
	}
}

//nolint:paralleltest // Captures the default logger for leak assertions.
func TestCheckUnavailable(t *testing.T) {
	logs := captureLogs(t)
	raw := makePEM(pkcs1Type, nil, x509.MarshalPKCS1PrivateKey(genRSA(t, 2048)))

	value, err := githubapp.Encode(testClientID, port.NewSecretValue(raw))
	if err != nil {
		t.Fatal(err)
	}

	received := make(chan string, 2)
	server := httptest.NewTLSServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		received <- strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")

		<-r.Context().Done()
	}))

	defer server.Close()

	client := loopbackClient(t, server)
	client.Timeout = time.Second
	provider := githubapp.New(client, time.Now)
	_, err = provider.Check(t.Context(), "", port.NewSecretValue([]byte(vendorMessage)))
	assertCode(t, err, port.SecretValueInvalid)
	noLeak(t, fmt.Sprint(err), vendorMessage)

	_, err = provider.Check(t.Context(), "", value)
	assertCode(t, err, port.SecretCheckFailed)

	select {
	case token := <-received:
		noLeak(t, fmt.Sprint(err, logs.String()), string(raw), token, vendorMessage)
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach server")
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)

	go func() {
		_, err := provider.Check(ctx, "", value)
		done <- err
	}()

	select {
	case token := <-received:
		cancel()

		err = <-done
		assertCode(t, err, port.SecretCancelled)
		noLeak(t, fmt.Sprint(err, logs.String()), string(raw), token, vendorMessage)
	case <-time.After(3 * time.Second):
		t.Fatal("request did not reach server")
	}

	server.Close()

	_, err = provider.Check(t.Context(), "", value)
	assertCode(t, err, port.SecretCheckFailed)
	noLeak(t, fmt.Sprint(err, logs.String()), string(raw), vendorMessage)
}
