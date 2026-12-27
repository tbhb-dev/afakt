// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmupstream_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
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

// refuse stands in for a policy. It refuses loopback with a kind, an internal name
// without one, and fails any other connection. It also fails for a port that isn't 443.
func refuse(_ context.Context, host string, number uint16) (interface {
	net.Conn
	CloseWrite() error
}, error,
) {
	if number != 443 {
		return nil, fmt.Errorf("%w on port %d", errFake, number)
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

var errFake = errors.New("the connection failed")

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
