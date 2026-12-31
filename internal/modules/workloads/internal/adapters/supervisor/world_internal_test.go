// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"path/filepath"
	"testing"

	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
)

// needsUnixPaths skips a test whose sockets are Unix paths under /tmp, and whose stand-ins for the proxy are links to
// a program without an ending, which Windows doesn't run.
func needsUnixPaths(t *testing.T) {
	t.Helper()

	if !filepath.IsAbs("/tmp") {
		t.Skip("the test's sockets are Unix paths under /tmp")
	}
}

// linkIdentities are the two ends' certificates of one boot's link.
func linkIdentities(t *testing.T) (bootfiles.Identity, guestapi.Identity) {
	t.Helper()

	host := certificate(t, "host.test", x509.ExtKeyUsageServerAuth)
	guest := certificate(t, "guest.test", x509.ExtKeyUsageClientAuth)

	return bootfiles.Identity{Certificate: host, Guest: guest.Certificate[0]},
		guestapi.Identity{Certificate: guest, Host: host.Certificate[0]}
}

func newTestGuest() *testGuest {
	return &testGuest{
		Operations:  nil,
		created:     make(chan workloads.GuestContainer, 1),
		started:     make(chan struct{}, 2),
		exited:      make(chan struct{}),
		output:      new(testOutput),
		input:       new(testInput),
		connections: make(chan *testConnection),
		accepted:    make(chan *testConnection, 1),
		workspace:   workloads.WorkspaceStatus{Commit: "", Branch: ""},
		refusal:     nil,
		hydrated:    make(chan workloads.GuestHydration, 1),
	}
}
