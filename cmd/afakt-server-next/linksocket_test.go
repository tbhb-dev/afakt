// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/tls"
	"net"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Never: a certificate that opens a door at the server. link.sock speaks no TLS, so a
// workload's certificate can't even be shown there.
//
// Requirement 01mb5jw1c2fm29sq12q7sczxxn, proof-of-another-kind.
func TestWorkloadAPICertificateOnLinkSocket(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	key := newKey(t)

	signed, err := server.issuer.WorkloadCertificate(
		t.Context(), testInstance, secretBytes(server.request(key)),
	)
	if err != nil || signed == nil {
		t.Fatal(err)

		return
	}

	conn, err := new(net.Dialer).DialContext(
		t.Context(), "unix", filepath.Join(server.dir, linkSocketFile),
	)
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	defer func() { _ = conn.Close() }()

	config := spiffe.ClientConfig(authority{issuer: server.issuer}.current,
		spiffetest.Source(presented(signed.Raw, key, signed)))

	err = tls.Client(conn, config).HandshakeContext(t.Context())

	// What the client says when the other end answers in plain text.
	if err == nil || !strings.Contains(err.Error(), "does not look like a TLS handshake") {
		t.Errorf("link.sock took part in a handshake: %v", err)
	}
}
