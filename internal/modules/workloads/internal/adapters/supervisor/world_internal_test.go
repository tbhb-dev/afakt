// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/guestclient"
	guestapi "go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// needsUnixFixtures skips a test of a whole boot on a system whose files have no
// permission bits, as on Windows: the fixtures make their sockets in /tmp and name
// their programs as Linux and macOS do.
func needsUnixFixtures(t *testing.T) {
	t.Helper()

	probe := filepath.Join(t.TempDir(), "probe")
	err := os.WriteFile(probe, nil, 0o600)
	info, statErr := os.Stat(probe)

	if errors.Join(err, statErr) != nil || info == nil {
		t.Fatal(err, statErr)

		return
	}

	if info.Mode().Perm() != 0o600 {
		t.Skip("the fixtures of a whole boot need Linux or macOS yet: tbhb-dev/afakt#3013")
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
	}
}
