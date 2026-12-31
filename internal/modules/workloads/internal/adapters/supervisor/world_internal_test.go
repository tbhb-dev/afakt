// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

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
