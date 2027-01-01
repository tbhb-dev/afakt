// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiwire_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
)

// A context ends when the certificate ends, and says why. Without one, it doesn't.
func TestWhileCertified(t *testing.T) {
	t.Parallel()

	var (
		certificate x509.Certificate
		connection  tls.ConnectionState
	)

	now := time.Now()
	certificate.NotAfter = now.Add(10 * time.Millisecond)
	connection.PeerCertificates = []*x509.Certificate{&certificate}

	ctx, release := apiwire.WhileCertified(t.Context(), &connection, now)
	defer release()

	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("the context outlived the certificate")
	}

	if !errors.Is(context.Cause(ctx), apiwire.ErrCertificateEnded) {
		t.Error(context.Cause(ctx))
	}

	for _, none := range []*tls.ConnectionState{nil, new(tls.ConnectionState)} {
		open, done := apiwire.WhileCertified(t.Context(), none, now)

		_, ends := open.Deadline()

		done()

		if ends || open != t.Context() {
			t.Error("a context without a certificate got an end")
		}
	}
}

func TestCallerAddress(t *testing.T) {
	t.Parallel()

	for from, want := range map[string]string{
		"192.0.2.1:50000": "192.0.2.1", "[::ffff:192.0.2.1]:1": "192.0.2.1",
		"[fe80::1%en0]:1": "fe80::1", "pipe": "",
	} {
		var request http.Request

		request.RemoteAddr = from

		if got := apiwire.CallerAddress(&request); got != want {
			t.Errorf("%s: %q, want %q", from, got, want)
		}
	}
}
