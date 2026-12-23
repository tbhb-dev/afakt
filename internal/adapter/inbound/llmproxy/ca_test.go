// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmproxy_test

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
)

func newCA(t *testing.T) (*llmproxy.CA, *x509.CertPool) {
	t.Helper()

	authority, err := llmproxy.NewCA()
	roots := x509.NewCertPool()

	if err == nil && authority != nil && roots.AppendCertsFromPEM(authority.CertificatePEM()) {
		return authority, roots
	}

	t.Fatalf("make a CA and trust it: %v", err)

	return new(llmproxy.CA), roots
}

func TestCAOnlySignsTheModelProxyName(t *testing.T) {
	t.Parallel()

	authority, roots := newCA(t)

	for name, trusted := range map[string]bool{
		llmproxy.Name:        true,
		"api.anthropic.com":  false,
		"mcp.afakt.internal": false,
		"afakt.internal":     false,
		"192.0.2.1":          false,
		"2001:db8::1":        false,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			leaf := issue(t, authority, name)

			err := handshake(t, leaf, roots, name)
			if trusted {
				if err != nil {
					t.Fatalf("client refused %s: %v", name, err)
				}

				return
			}

			var invalid x509.CertificateInvalidError
			if !errors.As(err, &invalid) || invalid.Reason != x509.CANotAuthorizedForThisName {
				t.Fatalf("certificate for %s: %v", name, err)
			}
		})
	}
}

// issue signs for name, with an address in place of a DNS name for an IP.
func issue(t *testing.T, authority *llmproxy.CA, name string) tls.Certificate {
	t.Helper()

	var (
		cert tls.Certificate
		err  error
	)

	switch ip := net.ParseIP(name); {
	case name == llmproxy.Name:
		cert, err = authority.ServerCertificate()
	case ip != nil:
		cert, err = authority.IssueIP(ip)
	default:
		cert, err = authority.Issue(name)
	}

	if err != nil {
		t.Fatal(err)
	}

	return cert
}

func handshake(t *testing.T, leaf tls.Certificate, roots *x509.CertPool, name string) error {
	t.Helper()

	// Not net.Pipe: a client that refuses the certificate writes while the
	// server still does, and an unbuffered pipe would hang them both.
	var listen net.ListenConfig

	listener, err := listen.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil
	}

	defer func() { _ = listener.Close() }()

	var server, client tls.Config

	server.MinVersion = tls.VersionTLS13
	server.Certificates = []tls.Certificate{leaf}
	server.SessionTicketsDisabled = true
	client.MinVersion = tls.VersionTLS13
	client.RootCAs = roots
	client.ServerName = name

	done := make(chan struct{})

	go func() {
		defer close(done)

		conn, err := listener.Accept()
		if err != nil {
			return
		}

		_ = tls.Server(conn, &server).HandshakeContext(t.Context())
		_ = conn.Close()
	}()

	var dialer tls.Dialer

	dialer.Config = &client

	conn, err := dialer.DialContext(t.Context(), "tcp", listener.Addr().String())
	if err == nil {
		err = conn.Close()
	}

	<-done

	return err //nolint:wrapcheck // The test inspects the TLS error.
}
