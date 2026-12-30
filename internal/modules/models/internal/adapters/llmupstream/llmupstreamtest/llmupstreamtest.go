// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmupstreamtest has a model provider for tests: a certificate for its name,
// and a TLS server that a [llmupstream.Client] reaches in place of any address.
package llmupstreamtest

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmupstream"
)

// Certify returns the settings of a server with a certificate for name and more, and
// a pool that trusts it.
func Certify(test rapid.TB, name string, more ...string) (*tls.Config, *x509.CertPool) {
	test.Helper()

	var template x509.Certificate

	template.DNSNames = append([]string{name}, more...)
	template.NotAfter = time.Now().Add(time.Hour)
	template.Subject.CommonName = name

	key, keyErr := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificate(rand.Reader, &template, &template, key.Public(), key)

	err = errors.Join(keyErr, err)
	if err != nil {
		test.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		test.Fatal(err)
	}

	config, roots := new(tls.Config), x509.NewCertPool()
	config.Certificates = make([]tls.Certificate, 1)
	pair := &config.Certificates[0]
	pair.Certificate, pair.PrivateKey = [][]byte{der}, key

	roots.AddCert(certificate)

	return config, roots
}

// ServeTLS runs a server with a certificate for name until the test ends. It returns
// the options of a client that connects to it in place of any address, and trusts the
// certificate alone.
func ServeTLS(t *testing.T, name string, answer http.HandlerFunc) llmupstream.Options {
	t.Helper()

	config, roots := Certify(t, name)
	server := httptest.NewUnstartedServer(answer)
	server.TLS = config

	server.StartTLS()
	t.Cleanup(server.Close)

	return llmupstream.Options{
		Roots: roots,
		Dial: func(ctx context.Context, family, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, family, server.Listener.Addr().String())
		},
	}
}
