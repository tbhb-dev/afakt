// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"crypto/tls"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Safety: the host shows its certificate and requests none, so a guest needs no key.
func TestTheHostRequestsNoCertificate(t *testing.T) {
	t.Parallel()

	// A test server has a certificate, and a client that trusts it.
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)

	trusting, ok := server.Client().Transport.(*http.Transport)
	if !ok {
		t.Fatal("not the test server's client")

		return
	}

	config := trusting.TLSClientConfig.Clone()
	config.MinVersion, config.NextProtos, config.ServerName = tls.VersionTLS13, []string{
		"h2",
	}, "example.com"

	requested := false
	config.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		requested = true

		return new(tls.Certificate), nil
	}

	hostEnd, guestEnd := net.Pipe()

	t.Cleanup(func() { _, _ = hostEnd.Close(), guestEnd.Close() })

	done := make(chan error, 1)

	go func() { done <- tls.Client(guestEnd, config).HandshakeContext(t.Context()) }()

	_, err := Identity{Certificate: server.TLS.Certificates[0]}.accept(t.Context(), hostEnd)
	guestErr := <-done

	if err != nil || guestErr != nil {
		t.Fatal(err, guestErr)
	}

	if requested {
		t.Error("the host requested a certificate")
	}
}
