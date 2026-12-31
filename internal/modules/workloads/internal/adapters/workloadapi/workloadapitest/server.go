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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Domain is the trust domain of the stand-ins.
const Domain = "prod.example.com"

// Token is the made-up token that [Serve] gives a supervisor.
const Token = "made-up.supervisor.token"

// Server is a stand-in for the workload API of a server.
type Server struct {
	// Access is what a supervisor needs to reach the server.
	Access handover.Access
	// Authority signed the server's certificate.
	Authority *spiffetest.Authority
}

// Serve serves handler until the test ends, with the certificate of the server.
func Serve(tb testing.TB, handler http.Handler) Server {
	tb.Helper()

	authority := spiffetest.NewAuthority(tb, Domain)
	// For its listener alone, on a port of loopback that the system picks.
	listener := httptest.NewUnstartedServer(nil).Listener
	origin := Listen(tb, listener, authority.Server(tb), handler)

	return Server{Access: AccessTo(tb, authority, origin), Authority: authority}
}

// AccessTo is what a supervisor gets for the server of authority at origin.
func AccessTo(tb testing.TB, authority *spiffetest.Authority, origin string) handover.Access {
	tb.Helper()

	bundle, err := authority.Bundle(tb).Marshal()
	if err != nil {
		tb.Fatal(err)
	}

	return handover.Access{
		Token: handover.NewToken(Token), TrustDomain: Domain, TrustBundle: bundle,
		Origin: origin,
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
