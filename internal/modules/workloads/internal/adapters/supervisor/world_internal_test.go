// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/platform/spiffe/guestcheck"
)

// needsUnixPaths skips a test whose sockets are Unix paths under /tmp, and whose stand-ins for the proxy are links to
// a program without an ending, which Windows doesn't run.
func needsUnixPaths(t *testing.T) {
	t.Helper()

	if !filepath.IsAbs("/tmp") {
		t.Skip("the test's sockets are Unix paths under /tmp")
	}
}

// linkIdentities are what the two ends of one boot's link hold: the host's identity, and the guest's check of it.
func linkIdentities(t *testing.T) (bootfiles.Identity, guestcheck.Host) {
	t.Helper()

	identity, host, err := newLinkIdentities()
	if err != nil {
		t.Fatal(err)
	}

	return identity, host
}

// newLinkIdentities is linkIdentities for the stand-in for the supervisor's program, which has no test.
func newLinkIdentities() (bootfiles.Identity, guestcheck.Host, error) {
	identity, files, errBoot := bootfiles.New("wl_1")

	host, errHost := guestcheck.Parse(files.Authorities, files.WorkloadID)

	return identity, host, errors.Join(errBoot, errHost)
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
	booted := false
	machine := instance.Machine
	instance.Machine = func(ctx context.Context) (net.Listener, error) {
		booted = true

		return machine(ctx)
	}

	sessionState, err := fixture.supervisor.Supervise(ctx, instance)
	if sessionState != nil {
		t.Cleanup(sessionState.Close)
	}

	if sessionState != nil || err == nil ||
		!strings.Contains(err.Error(), "give the workload proxy the server") ||
		booted || leaks([]byte(err.Error())) {
		t.Fatalf("got %v, %v (machine booted: %t)", sessionState, err, booted)
	}
}
