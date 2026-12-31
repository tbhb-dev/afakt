// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// Points 1 and 3 of "What must never happen" for a running supervisor renewing its tokens.

import (
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
)

// Point 1: over 24 hours of the test's clock and 20 restarts of the server, each shorter
// than half of a token's life, the proxy has a valid set at every moment while the server
// is up, and the control socket stays healthy.
func TestRenewalRunsADayAcrossRestarts(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	provider := vmprovider.Provider{State: t.TempDir(), Managed: true}

	const workloadID = "01kd2y8m3zf5s9q7v4x6n0t1aa"

	inst := startLiveInstance(t, server, provider, workloadID)
	inst.checkLLMWhile(clock, workloadID)

	if err := inst.health(); err != nil {
		t.Fatalf("control socket health at start: %v", err)
	}

	const (
		totalRestarts = 20
		step          = 2 * time.Minute
		outage        = time.Minute // < half of 5m proxy token life and < 90s renewBefore
		between       = 70 * time.Minute
	)

	restarts := 0
	nextRestart := 40 * time.Minute

	for clock.Now() < 24*time.Hour {
		if restarts < totalRestarts && clock.Now() >= nextRestart {
			server.stop()
			clock.Advance(outage)
			server.start()

			restarts++
			nextRestart += between
		} else {
			clock.Advance(min(step, 24*time.Hour-clock.Now()))
		}

		// While the server is up, the proxy must present a valid unexpired token for this workload.
		inst.checkLLMWhile(clock, workloadID)
	}

	if restarts != totalRestarts {
		t.Fatalf("restarts = %d, want %d", restarts, totalRestarts)
	}

	if err := inst.health(); err != nil {
		t.Fatalf("control socket health after 24h: %v", err)
	}

	select {
	case <-inst.session.Ended():
		t.Fatalf("session ended during 24h run: %v", inst.session.Err())
	default:
	}
}

// Point 3: with two workloads on one worker, each proxy only ever has its own tokens.
func TestTwoWorkloadsKeepOwnTokens(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	provider := vmprovider.Provider{State: t.TempDir(), Managed: true}

	const (
		firstID  = "01kd2y8m3zf5s9q7v4x6n0t1b1"
		secondID = "01kd2y8m3zf5s9q7v4x6n0t1b2"
	)

	first := startLiveInstance(t, server, provider, firstID)
	second := startLiveInstance(t, server, provider, secondID)

	checkBoth := func() {
		t.Helper()
		first.checkLLMWhile(clock, firstID)
		second.checkLLMWhile(clock, secondID)
	}

	checkBoth()

	// Cross several proxy and supervisor renewals (over 45 minutes of test clock).
	for range 20 {
		clock.Advance(2 * time.Minute)
		checkBoth()
	}

	for _, inst := range []*liveInstance{first, second} {
		if err := inst.health(); err != nil {
			t.Fatalf("control socket health for %s: %v", inst.workloadID, err)
		}
	}
}
