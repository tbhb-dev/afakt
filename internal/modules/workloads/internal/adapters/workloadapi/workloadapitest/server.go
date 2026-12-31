// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workloadapitest serves a test's own routes as a server's workload API: over
// TLS on loopback, with an authority that it makes.
package workloadapitest

import (
	"crypto/tls"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Domain is the trust domain of the stand-ins.
const Domain = "prod.example.com"

const defaultAccessLifetime = 15 * time.Minute

// Token is the made-up token that [Serve] gives a supervisor.
const Token = "made-up.supervisor.token"

// Serve serves handler until the test ends, as the workload API of a server. It returns
// what a supervisor needs to reach it.
func Serve(tb testing.TB, handler http.Handler) handover.Access {
	tb.Helper()

	authority := spiffetest.NewAuthority(tb, Domain)
	// For its listener alone, on a port of loopback that the system picks.
	listener := httptest.NewUnstartedServer(nil).Listener

	return AccessTo(tb, authority, Listen(tb, listener, authority.Server(tb), handler))
}

// AccessTo is what a supervisor gets for the server of authority at origin.
func AccessTo(tb testing.TB, authority *spiffetest.Authority, origin string) handover.Access {
	tb.Helper()

	bundle, err := authority.Bundle(tb).Marshal()
	if err != nil {
		tb.Fatal(err)
	}

	return handover.Access{
		Token: handover.NewToken(Token), ExpiresIn: defaultAccessLifetime,
		TrustDomain: Domain, TrustBundle: bundle, Origin: origin,
	}
}

// Listen serves handler on listener until the test ends, and shows certificate. It
// returns the origin of the server.
func Listen(
	tb testing.TB, listener net.Listener, certificate *tls.Certificate, handler http.Handler,
) string {
	tb.Helper()

	server := new(http.Server)
	server.Handler = handler
	server.TLSConfig = spiffe.WorkloadAPIConfig(
		func() (*tls.Certificate, error) { return certificate, nil },
	)
	// A handshake that a client gives up is what some tests are about.
	server.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	server.Protocols = new(http.Protocols)
	server.Protocols.SetHTTP2(true)

	done := make(chan error, 1)

	go func() { done <- server.ServeTLS(listener, "", "") }()

	tb.Cleanup(func() {
		_ = server.Close()

		err := <-done
		if !errors.Is(err, http.ErrServerClosed) {
			tb.Error(err)
		}
	})

	return "https://" + listener.Addr().String()
}
