// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
)

// supervised boots a workload with a proxy that behaves as how says.
func supervised(t *testing.T, how string) (context.Context, *world, *session, *int) {
	t.Helper()

	ctx, fixture := newBrokenWorld(t, how)
	code := new(int)
	*code = -1

	instance := fixture.instance(ctx, http.StatusOK)
	instance.Exited = func(exit int) { *code = exit }

	booted, err := fixture.supervisor.Supervise(ctx, instance)

	made, ok := booted.(*session)
	if err != nil || !ok || made == nil {
		t.Fatal(err)

		return ctx, fixture, new(session), code
	}

	t.Cleanup(made.Close)

	return ctx, fixture, made, code
}

// logged is the supervisor's log, once its proxy is gone.
func (fixture *world) logged(session vmprovider.Session) string {
	fixture.t.Helper()
	session.Close()

	data, err := os.ReadFile(filepath.Clean(filepath.Join(fixture.dir, "proxy.log")))
	if err != nil {
		fixture.t.Fatal(err)
	}

	return string(data)
}

// Safety: a guest's connection that ends without an exit ends the session, so no instance stays running, and each
// reason is reported as what it is.
func TestTheSessionSaysWhyItEnded(t *testing.T) {
	t.Parallel()

	for how, want := range map[string]error{
		"drops":    vmprovider.ErrDisconnected,
		"violates": errViolated,
		"ends":     errProxyEnded,
	} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()

			ctx, _, session, code := supervised(t, how)
			receive(ctx, t, session.Ended())

			err := session.Err()
			if !errors.Is(err, want) || ctx.Err() != nil || *code != -1 {
				t.Fatalf("the session ended with %v and the exit %d", err, *code)
			}

			if strings.ContainsRune(err.Error(), '\x1b') {
				t.Errorf("the guest's words aren't quoted: %q", err)
			}
		})
	}
}

// Safety: after the exit, the end of the guest's connection loses neither the exit code nor the answer to the save
// that's on its way, because the proxy stays until the supervisor ends it.
func TestAnExitCountsWhenTheConnectionEnds(t *testing.T) {
	t.Parallel()

	ctx, _, session, code := supervised(t, "exits-then-drops")
	receive(ctx, t, session.Ended())

	if session.Err() != nil || *code != 3 {
		t.Fatalf("the session ended with %v and the exit %d", session.Err(), *code)
	}

	err := session.Save(ctx)
	if err != nil {
		t.Errorf("the proxy didn't take the order: %v", err)
	}
}

// Safety: a guest that never signed in fails the boot with what the proxy says about it.
func TestNoSignInSaysWhy(t *testing.T) {
	t.Parallel()

	ctx, fixture := newBrokenWorld(t, "never-signed-in")

	session, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if session != nil || !errors.Is(err, errSignedIn) ||
		!errors.Is(err, vmprovider.ErrDisconnected) ||
		!strings.Contains(err.Error(), "no guest") {
		t.Fatalf("got %v", err)
	}
}

// Safety: with the built proxy, a guest's connection that ends is reported as that, and not as the end of the proxy.
func TestTheProxyStaysWithoutItsGuest(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)

	session, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || session == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(session.Close)
	receive(ctx, t, fixture.guest.started)

	_ = fixture.dialed.Close()

	receive(ctx, t, session.Ended())

	if !errors.Is(session.Err(), vmprovider.ErrDisconnected) {
		t.Fatalf("the session ended with %v", session.Err())
	}
}

// Safety: however many messages the proxy sends, each of them puts at most one line into the supervisor's log.
func TestAFloodOfMessagesLogsOnce(t *testing.T) {
	t.Parallel()

	ctx, fixture, session, _ := supervised(t, "repeats")
	receive(ctx, t, session.Ended())

	log := fixture.logged(session)
	if strings.Count(log, "\n") > 3 || strings.Count(log, `"again"`) != 1 {
		t.Errorf("the log has %d bytes: %.400q", len(log), log)
	}
}

// Safety: a second exit is refused.
func TestASecondExitEndsTheInstance(t *testing.T) {
	t.Parallel()

	ctx, _, session, _ := supervised(t, "exits-twice")
	receive(ctx, t, session.Ended())

	if !errors.Is(session.Err(), errUnknown) {
		t.Fatalf("the session ended with %v", session.Err())
	}
}

// Safety: what the proxy writes into the supervisor's log stops at its limit, which the log says once. Liveness: the
// proxy goes on, and the workload runs on.
func TestAFloodOfTheProxysLogIsCut(t *testing.T) {
	t.Parallel()

	ctx, fixture, session, _ := supervised(t, "floods-log")

	err := session.Save(ctx)
	if err != nil || session.Err() != nil {
		t.Fatalf("the workload didn't go on: %v, %v", err, session.Err())
	}

	log := fixture.logged(session)
	if len(log) > keptLog+200 || strings.Count(log, "the rest is dropped") != 1 {
		t.Errorf("the log has %d bytes", len(log))
	}
}

// Safety: whatever the proxy writes, the log keeps at most the limit of it and one notice, and the proxy is never
// refused.
func TestCappedLog(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		var log bytes.Buffer

		limit := rapid.IntRange(0, 64).Draw(draw, "limit")
		capped := &cappedLog{log: &log, left: limit}

		var written []byte

		for _, data := range rapid.SliceOf(rapid.SliceOfN(rapid.Just(byte('x')), 0, 40)).
			Draw(draw, "writes") {
			count, err := capped.Write(data)
			if count != len(data) || err != nil {
				draw.Fatalf("a write of %d got %d, %v", len(data), count, err)
			}

			written = append(written, data...)
		}

		kept, notice, cut := strings.Cut(log.String(), "\n")

		if kept != string(written[:min(limit, len(written))]) || cut != (len(written) > limit) ||
			strings.Count(notice, "the rest is dropped") != map[bool]int{false: 0, true: 1}[cut] {
			draw.Fatalf("limit %d, %d written: %q", limit, len(written), log.String())
		}
	})
}
