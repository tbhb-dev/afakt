// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// needsPeerCheck skips a test of a whole boot where the server's socket can't say
// who listens, which is Windows yet.
func needsPeerCheck(t *testing.T) {
	t.Helper()

	_, err := sockets.Peer(0)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip("the supervisor can't check the server's socket here: tbhb-dev/afakt#2500")
	}
}

// linkIdentities are the two ends' certificates of one boot's link.
func linkIdentities(t *testing.T) (guestclient.Identity, guestapi.Identity) {
	t.Helper()

	host := certificate(t, "host.test", x509.ExtKeyUsageServerAuth)
	guest := certificate(t, "guest.test", x509.ExtKeyUsageClientAuth)

	return guestclient.Identity{Certificate: host, Guest: guest.Certificate[0]},
		guestapi.Identity{Certificate: guest, Host: host.Certificate[0]}
}

func newTestGuest() *testGuest {
	return &testGuest{
		Operations:  nil,
		created:     make(chan workloads.GuestContainer, 1),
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
