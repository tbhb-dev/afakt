// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream_test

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
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	llm "go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"
	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream/llmupstreamtest"
	llmgateway "go.tbhb.dev/afakt/internal/modules/models/internal/app"
	"go.tbhb.dev/afakt/internal/platform/faults"
)

const (
	providerName = "api.anthropic.com"
	hostile      = "hostile.example"
	secretValue  = "made-up-value-5e02" //nolint:gosec // Made up.
	modelMessage = "POST /v1/messages?beta=true HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
		"Content-Length: 2\r\nAuthorization: Bearer placeholder\r\nAnthropic-Beta: oauth-2025-04-20\r\n\r\n{}"
)

// binding is what the gateway finds for a workload's request with a claude-code profile.
func binding(profile string) llmgateway.Binding {
	return llmgateway.Binding{
		Scope: llm.ModelScope{
			WorkloadID: "workload", SecretID: "secret", SecretVersion: 1, Host: "",
		},
		Profile: llmprofile.Ref{Provider: llmprofile.ClaudeCode, Name: profile},
	}
}

// checkRefusal sends a request through the gateway, and expects exactly this text for
// the agent and this error in the log.
func checkRefusal(t *testing.T, upstream llmupstream.Options, told, logged string) {
	t.Helper()

	var logs bytes.Buffer

	answer, log := httptest.NewRecorder(), slog.New(slog.NewTextHandler(&logs, nil))
	forwarder := llmgateway.NewForwarder(llmupstream.New(upstream), log,
		llmgateway.Timeout(faults.LogReporter{Log: log}, time.Now))
	forwarder.Forward(
		t.Context(), answer, strings.NewReader(modelMessage), secretValue, binding("try"),
	)

	body := answer.Body.String()
	t.Logf("the agent gets %sthe log has %s", body, &logs)

	if answer.Code != http.StatusBadGateway ||
		!strings.HasSuffix(body, " gateway: "+told+"\"}}\n") ||
		!strings.Contains(logs.String(), `msg="model request"`+logged+" workload_id=") {
		t.Errorf("told %d %s, want %q\nlogged %s, want %q", answer.Code, body, told, &logs, logged)
	}

	for _, secret := range []string{hostile, secretValue} {
		if strings.Contains(body+logs.String(), secret) {
			t.Errorf("%q is in %s or %s", secret, body, &logs)
		}
	}
}

// The log says why afakt refused a provider, in afakt's own words alone, although all
// that this one sends has its name in it.
func TestHostileProvider(t *testing.T) {
	t.Parallel()

	const (
		head = " " + hostile + "\r\nLocation: https://" + hostile + "/\r\nX-Reason: " +
			hostile + "\r\n\r\n"
		certificate = "upstream-unreachable: afakt refused the model provider's certificate"
		untrusted   = ` error="model provider's certificate isn't accepted"`
		silent      = "upstream-unreachable: the model provider gave no answer"
	)

	for _, test := range []struct{ certified, reply, told, logged string }{
		{hostile, "", certificate, untrusted},
		// An error that quotes the reply isn't in the log.
		{providerName, "HTTP/1.1 101" + head, silent, ""},
		{providerName, hostile + head, silent, ""},
	} {
		answer := func(writer http.ResponseWriter, _ *http.Request) {
			conn, _, err := http.NewResponseController(writer).Hijack()
			if err == nil {
				_, _ = io.WriteString(conn, test.reply)
				_ = conn.Close()
			}
		}
		upstream := llmupstreamtest.ServeTLS(t, test.certified, answer)

		checkRefusal(t, upstream, test.told, test.logged)
		// Without roots, no certificate is accepted.
		upstream.Roots = x509.NewCertPool()
		checkRefusal(t, upstream, certificate, untrusted)
	}
}

// refuse stands in for a policy. It refuses loopback with a kind, an internal name
// without one, and fails any other connection. It also fails for a port that isn't 443.
func refuse(_ context.Context, host string, number uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if number != 443 {
		return nil, fmt.Errorf("%w: %d", errPort, number)
	}

	switch host {
	case "127.0.0.1":
		return nil, &network.DeniedError{
			Kind: "loopback address", Reason: fmt.Errorf("%w: %s", network.ErrDenied, host),
		}
	case "afakt.internal":
		return nil, fmt.Errorf("%w: %s is an internal name", network.ErrDenied, host)
	}

	return nil, errFake
}

var (
	errFake = errors.New("the connection failed")
	errPort = errors.New("the port is wrong, want 443")
)

// The client dials the host of the credential, on the port for HTTPS, and nothing else.
func TestDialedAddress(t *testing.T) {
	t.Parallel()

	for _, host := range []string{providerName, hostile} {
		var dialed []string

		client := llmupstream.New(llmupstream.Options{
			Roots: nil,
			Dial: func(_ context.Context, family, address string) (net.Conn, error) {
				dialed = append(dialed, family+" "+address)

				return nil, errFake
			},
		})
		binding := scope()
		binding.Host = host

		_, _, err := fetch(t.Context(), client, binding, model())
		if !errors.Is(err, errFake) || !slices.Equal(dialed, []string{"tcp " + host + ":443"}) {
			t.Errorf("%s: dialed %q, %v", host, dialed, err)
		}
	}
}

func TestStrictDial(t *testing.T) {
	t.Parallel()

	const noNumber = "dial "

	dial := llmupstream.Strict(refuse).Dial

	for address, want := range map[string]string{
		// An address without both parts has no number, so it never gets to connect.
		"no-port": noNumber, "127.0.0.1:https": noNumber, "127.0.0.1:65536": noNumber, "[::1]": noNumber,
		"127.0.0.1:443": "refused the address of 127.0.0.1: loopback address",
		// A refusal without a kind, and any other error, pass on unchanged.
		"afakt.internal:443": network.ErrDenied.Error(),
		"other.example:443":  errFake.Error(),
	} {
		conn, err := dial(t.Context(), "tcp", address)
		if conn != nil || err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("%s: %v, want %q", address, err, want)
		}
	}

	// The settings that Strict gives trust the system's roots.
	if llmupstream.Strict(refuse).Roots != nil {
		t.Error("Strict sets roots")
	}
}
