// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package apiwire

import (
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"net/netip"
	"time"
)

// ErrCertificateEnded is the cause of a context that ended with its caller's
// certificate.
var ErrCertificateEnded = errors.New("the caller's certificate has ended")

// CertificateLeft is how long the certificate of a connection still lasts, by the
// time now, and false for a connection without one.
func CertificateLeft(connection *tls.ConnectionState, now time.Time) (time.Duration, bool) {
	if connection == nil || len(connection.PeerCertificates) == 0 {
		return 0, false
	}

	return connection.PeerCertificates[0].NotAfter.Sub(now), true
}

// WhileCertified ends ctx when the certificate of a connection ends, by the time
// now. Without a certificate, ctx stays as it is. Call the function that it
// returns once the request is over.
func WhileCertified(
	ctx context.Context, connection *tls.ConnectionState, now time.Time,
) (context.Context, context.CancelFunc) {
	left, certified := CertificateLeft(connection, now)
	if !certified {
		return ctx, func() {}
	}

	return context.WithTimeoutCause(ctx, left, ErrCertificateEnded)
}

// CallerAddress is the IP address of a request's caller, or empty.
func CallerAddress(request *http.Request) string {
	from, err := netip.ParseAddrPort(request.RemoteAddr)
	if err != nil {
		return ""
	}

	return from.Addr().WithZone("").Unmap().String()
}
