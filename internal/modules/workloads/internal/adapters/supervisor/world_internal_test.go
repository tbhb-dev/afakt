// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"crypto/x509"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workloadapi/workloadapitest"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// needsUnixPaths skips a test whose sockets are Unix paths under /tmp, and whose stand-ins for the proxy are links to
// a program without an ending, which Windows doesn't run.
func needsUnixPaths(t *testing.T) {
	t.Helper()

	if !filepath.IsAbs("/tmp") {
		t.Skip("the test's sockets are Unix paths under /tmp")
	}
}

// linkIdentities are what the two ends of one boot's link hold: the host's certificate and key, as a server's
// authority signs them, and the guest's check with the boot files of that authority.
func linkIdentities(t *testing.T) (vmprovider.Identity, guestcheck.Host) {
	t.Helper()

	authority := spiffetest.NewAuthority(t, workloadapitest.Domain)
	certificate := authority.Workload(t, "wl_1")

	bundle := workloadapitest.AccessTo(t, authority, "").TrustBundle
	files, errFiles := bootfiles.New(workloadapitest.Domain, bundle, "wl_1")
	peer, errPeer := guestcheck.Parse(files.Authorities, files.WorkloadID)
	key, errKey := x509.MarshalPKCS8PrivateKey(certificate.PrivateKey)

	err := errors.Join(errFiles, errPeer, errKey)
	if err != nil {
		t.Fatal(err)
	}

	host := vmprovider.Identity{
		Certificate: certificate.Certificate[0], Key: handover.NewKey(key),
	}

	return host, peer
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

func TestSuperviseRefusesUncheckableServer(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	instance := fixture.instance(ctx, http.StatusOK)
	instance.Access.TrustBundle = []byte("not a bundle")
	listener := &observedListener{Listener: instance.Guest, accepts: 0}
	instance.Guest = listener

	sessionState, err := fixture.supervisor.Supervise(ctx, instance)
	if sessionState != nil {
		t.Cleanup(sessionState.Close)
	}

	if sessionState != nil || err == nil ||
		!strings.Contains(err.Error(), "give the workload proxy the server") ||
		listener.accepts != 0 || leaks([]byte(err.Error())) {
		t.Fatalf("got %v, %v after %d accepts", sessionState, err, listener.accepts)
	}
}
