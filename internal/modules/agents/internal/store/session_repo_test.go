// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/database/postgres"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/testutil/pgtest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
)

const (
	sessionID                    = "agent_session_01kc000000e008000000000001"
	noSession                    = "agent_session_01kc000000e008000000000009"
	ownerOne, ownerTwo           = "server-run-1", "server-run-2"
	leaseTTL, renewAt, beforeEnd = 30 * time.Second, 10 * time.Second, 35 * time.Second
	afterEnd, raceWrites         = 41 * time.Second, 20
)

type sessionPeer struct {
	srv server
	id  string
}

func TestSQLiteSessions(t *testing.T) {
	t.Parallel()
	sessions(t, sqlite.Open, sqlitetest.Path(t))
}

func TestPostgreSQLSessions(t *testing.T) {
	t.Parallel()
	sessions(t, postgres.Open, pgtest.Address(t))
}

func sessions(t *testing.T, open opener, address string) {
	t.Helper()

	ctx, staleErr := t.Context(), agents.ErrStaleOwner
	first, other := startServer(t, open, address), startServer(t, open, address)
	base := time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)

	seed := agents.Session{SessionID: sessionID, ProjectID: taskProject, CreatedAt: base}
	must(t, first.InsertSession(ctx, seed))

	for _, pair := range [][2]string{{taskProject, noSession}, {otherProject, sessionID}} {
		_, err := first.GetSession(ctx, pair[0], pair[1])
		wantErr(t, err, agents.ErrSessionNotFound)
	}

	win, lose, epoch := raceClaim(t, first, other, base)

	_, err := lose.srv.ClaimSession(ctx, sessionID, lose.id, base.Add(renewAt), leaseTTL)
	wantErr(t, err, agents.ErrSessionOwned)
	must(t, win.srv.RenewSessionLease(ctx, sessionID, win.id, epoch, base.Add(renewAt), leaseTTL))

	_, err = lose.srv.ClaimSession(ctx, sessionID, lose.id, base.Add(beforeEnd), leaseTTL)
	wantErr(t, err, agents.ErrSessionOwned)

	// Allowed writes at the active epoch serve as the witness for fencing assertions.
	must(t, win.srv.SetACPSessionID(ctx, sessionID, "acp-1", epoch))
	must(t, win.srv.RecordSessionTranscript(ctx, sessionID, epoch, agents.SessionTranscript{
		ControlSizeBytes: 120, OutputSizeBytes: 480, ControlLastSeq: 3, OutputLastSeq: 9,
	}))

	expired := base.Add(afterEnd)
	err = win.srv.RenewSessionLease(ctx, sessionID, win.id, epoch, expired, leaseTTL)
	wantErr(t, err, staleErr)

	epochTwo := raceTakeover(t, win, lose, epoch, expired)
	want := seed
	want.ACPSessionID, want.OwnerEpoch = "acp-2", epochTwo
	want.Transcript = agents.SessionTranscript{
		ControlSizeBytes: 240, OutputSizeBytes: 960, ControlLastSeq: 6, OutputLastSeq: 18,
	}

	must(t, lose.srv.inTx(ctx, func(txCtx context.Context) error {
		return errors.Join(
			lose.srv.RecordSessionTranscript(txCtx, sessionID, epochTwo, want.Transcript),
			lose.srv.ReleaseSession(txCtx, sessionID, lose.id, epochTwo),
		)
	}))
	wantErr(t, lose.srv.SetACPSessionID(ctx, sessionID, "late", epochTwo), staleErr)
	must(t, errors.Join(first.close(), other.close()))
	reopened := startServer(t, open, address)
	t.Cleanup(func() { must(t, reopened.close()) })
	checkRestart(t, reopened, want, expired)
}

func checkRestart(t *testing.T, srv server, want agents.Session, expired time.Time) {
	t.Helper()

	ctx := t.Context()
	got, err := srv.GetSession(ctx, taskProject, sessionID)
	must(t, err)

	if !reflect.DeepEqual(got, want) {
		t.Errorf("after restart %+v, want %+v", got, want)
	}

	next, err := srv.ClaimSession(ctx, sessionID, ownerOne, expired.Add(time.Second), leaseTTL)
	if err != nil || next != want.OwnerEpoch+1 {
		t.Errorf("reclaim after release: %d, %v", next, err)
	}
}

func raceClaim(t *testing.T, first, other server, now time.Time) (sessionPeer, sessionPeer, int64) {
	t.Helper()

	peers := [2]sessionPeer{{first, ownerOne}, {other, ownerTwo}}
	ctx := t.Context()

	var epochs [2]int64

	var errs [2]error

	var calls sync.WaitGroup

	for idx, peer := range peers {
		calls.Go(func() {
			epochs[idx], errs[idx] = peer.srv.ClaimSession(ctx, sessionID, peer.id, now, leaseTTL)
		})
	}

	calls.Wait()

	win, lose := 0, 1
	if errs[1] == nil {
		win, lose = 1, 0
	}

	if errs[win] != nil || epochs[win] != 1 || !errors.Is(errs[lose], agents.ErrSessionOwned) {
		t.Fatalf("claim race: (%d, %v) and (%d, %v)", epochs[0], errs[0], epochs[1], errs[1])
	}

	return peers[win], peers[lose], epochs[win]
}

func raceTakeover(t *testing.T, stale, next sessionPeer, oldEpoch int64, now time.Time) int64 {
	t.Helper()

	ctx, staleErr := t.Context(), agents.ErrStaleOwner

	var zero agents.SessionTranscript

	var nextEpoch int64

	var calls sync.WaitGroup

	calls.Go(func() {
		for range raceWrites {
			err := stale.srv.SetACPSessionID(ctx, sessionID, "acp-stale", oldEpoch)
			if err != nil {
				wantErr(t, err, staleErr)
			}
		}
	})
	calls.Go(func() {
		var err error

		nextEpoch, err = next.srv.ClaimSession(ctx, sessionID, next.id, now, leaseTTL)
		if err == nil {
			err = next.srv.SetACPSessionID(ctx, sessionID, "acp-2", nextEpoch)
		}

		wantErr(t, err, nil)
	})
	calls.Wait()

	err := stale.srv.RenewSessionLease(ctx, sessionID, stale.id, oldEpoch, now, leaseTTL)
	wantErr(t, err, staleErr)
	wantErr(t, stale.srv.SetACPSessionID(ctx, sessionID, "acp-old", oldEpoch), staleErr)
	wantErr(t, stale.srv.RecordSessionTranscript(ctx, sessionID, oldEpoch, zero), staleErr)
	wantErr(t, stale.srv.ReleaseSession(ctx, sessionID, stale.id, oldEpoch), staleErr)

	got, err := next.srv.GetSession(ctx, taskProject, sessionID)
	must(t, err)

	if nextEpoch != oldEpoch+1 || got.OwnerEpoch != nextEpoch ||
		got.OwnerID != next.id || got.ACPSessionID != "acp-2" {
		t.Fatalf("takeover race: epoch=%d session=%+v", nextEpoch, got)
	}

	return nextEpoch
}

func wantErr(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
