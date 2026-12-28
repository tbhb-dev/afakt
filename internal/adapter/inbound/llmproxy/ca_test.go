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
	"go.tbhb.dev/afakt/internal/domain/network"
)

func newCA(t *testing.T, extraNames ...string) (*llmproxy.CA, *x509.CertPool) {
	t.Helper()

	authority, err := llmproxy.NewCA(extraNames...)
	roots := x509.NewCertPool()

	if err == nil && authority != nil && roots.AppendCertsFromPEM(authority.CertificatePEM()) {
		return authority, roots
	}

	t.Fatalf("make a CA and trust it: %v", err)

	return new(llmproxy.CA), roots
}

const (
	upperAgyHost = "OAUTH2.GOOGLEAPIS.COM"
	testIPv4     = "192.0.2.1"
)

func TestCANameConstraints(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{
		"", upperAgyHost, "oauth2.googleapis.com.", "*.googleapis.com",
		"oauth2.googleapis.com:443", "-a.example", testIPv4,
	} {
		_, err := llmproxy.NewCA(bad)
		if err == nil {
			t.Errorf("NewCA(%q) succeeded", bad)
		}
	}

	def, defRoots := newCA(t)

	_, err := def.ServerCertificateFor(network.AgyOAuthHost)
	if err == nil {
		t.Fatal("default CA issued for AgyOAuthHost")
	}

	checkLeaf(t, def, defRoots, network.AgyOAuthHost, false)

	agy, agyRoots := newCA(t, network.AgyOAuthHost, network.AgyOAuthHost)
	for name, allowed := range map[string]bool{
		network.ModelName: true, network.AgyOAuthHost: true,
		"api.anthropic.com": false, testIPv4: false, "2001:db8::1": false,
	} {
		checkLeaf(t, agy, agyRoots, name, allowed)
	}
}

func checkLeaf(t *testing.T, auth *llmproxy.CA, roots *x509.CertPool, name string, allowed bool) {
	t.Helper()

	leaf, err := issue(t, auth, name), error(nil)
	if allowed {
		leaf, err = auth.ServerCertificateFor(name)
	}

	if err == nil {
		err = handshake(t, leaf, roots, name)
	}

	var invalid x509.CertificateInvalidError
	if allowed && err != nil || !allowed && (!errors.As(err, &invalid) ||
		invalid.Reason != x509.CANotAuthorizedForThisName) {
		t.Errorf("%s (want %t): %v", name, allowed, err)
	}
}

func TestCAOnlySignsTheModelProxyName(t *testing.T) {
	t.Parallel()

	authority, roots := newCA(t)

	for name, trusted := range map[string]bool{
		network.ModelName:    true,
		"api.anthropic.com":  false,
		"mcp.afakt.internal": false,
		"afakt.internal":     false,
		testIPv4:             false,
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
	case name == network.ModelName:
		cert, err = authority.ServerCertificateFor(name)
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

// The guest gets the certificate of the CA that signed the proxy's own.
func TestOpen(t *testing.T) {
	t.Parallel()

	proxy, certificate, err := llmproxy.Open(link(echo), network.AgyOAuthHost)
	if proxy == nil || err != nil || !x509.NewCertPool().AppendCertsFromPEM(certificate) {
		t.Errorf("got the certificate %q and %v", certificate, err)
	}

	// The first is no name for a certificate, and the second belongs to the models.
	for _, bad := range []string{upperAgyHost, network.ModelName} {
		proxy, certificate, err = llmproxy.Open(link(echo), bad)
		if proxy != nil || certificate != nil || err == nil {
			t.Errorf("Open(%q) succeeded", bad)
		}
	}
}
