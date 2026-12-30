// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
)

// What the log says when a record can't commit apart from the open transaction.
const beforeIt = "log it before the transaction"

// Without a transaction, a change is refused and every other kind commits at once.
func checkWithout(t *testing.T, env world) {
	t.Helper()

	wantText(t, env.log.Write(t.Context(), created(audit.Change)), "no transaction is open")
	env.left(t, 0)

	after, handOver, act := created(audit.After), granted(), created(audit.Act)

	for _, record := range []audit.Record{after, handOver, act} {
		must(t, env.log.Write(t.Context(), record))
	}

	env.left(t, 0, after, handOver, act)
}

// A change and what happens after it go with the caller's transaction. A hand-over and
// the record before an act have committed already, or were refused on SQLite.
func checkRollback(t *testing.T, env world) {
	t.Helper()

	var want []audit.Record

	// It reads through the pool, as any other caller would.
	seen := func() { env.left(t, 0, want...) }
	kinds := []audit.Kind{audit.Change, audit.After, audit.HandOver, audit.Act}

	for _, kind := range kinds {
		record := created(kind)
		own := kind == audit.HandOver || kind == audit.Act

		err := inTx(t, env.caller, func(ctx context.Context) error {
			env.change(ctx, t)

			err := env.log.Write(ctx, record)

			switch {
			case own && !env.postgres:
				wantText(t, err, beforeIt)
			case own:
				must(t, err)

				// Another connection sees it before the caller's transaction ends.
				want = append(want, record)

				seen()
			default:
				must(t, err)
			}

			return errWork
		})
		if !errors.Is(err, errWork) {
			t.Errorf("%s: InTx: %v", kind, err)
		}

		env.left(t, 0, want...)
	}
}

func checkCommit(t *testing.T, env world) {
	t.Helper()

	change, after := created(audit.Change), created(audit.After)

	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		env.change(ctx, t)
		must(t, env.log.Write(ctx, change))

		return env.log.Write(ctx, after)
	}))
	env.left(t, 1, change, after)

	// The module's own transaction is the caller's too.
	own := created(audit.Change)

	must(t, inTx(t, env.audit, func(ctx context.Context) error {
		return env.log.Write(ctx, own)
	}))
	env.left(t, 1, change, after, own)
}

// A record that can't commit on its own leaves the caller's transaction as it was.
func checkRefusedWait(t *testing.T, env world) {
	t.Helper()

	change, act := created(audit.Change), created(audit.Act)

	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		env.change(ctx, t)

		err := env.log.Write(ctx, act)
		if env.postgres {
			must(t, err)
		} else {
			wantText(t, err, beforeIt)
		}

		return env.log.Write(ctx, change)
	}))

	if env.postgres {
		env.left(t, 1, act, change)
	} else {
		env.left(t, 1, change)
	}
}

// The caller can't commit a change whose record the log refused, also when it handles
// the error.
func checkRefusedInside(t *testing.T, env world) {
	t.Helper()

	unnamed, mistaken := created(audit.Change), created(audit.After)
	unnamed.Version = 0
	mistaken.SecretID = "secret_mistaken"

	for _, handle := range []struct {
		record audit.Record
		own    bool
	}{{unnamed, false}, {mistaken, false}, {unnamed, true}} {
		caller := env.caller
		if handle.own {
			caller = env.audit
		}

		var refusal error

		err := inTx(t, caller, func(ctx context.Context) error {
			if !handle.own {
				env.change(ctx, t)
			}

			refusal = env.log.Write(ctx, handle.record)

			return nil
		})
		if refusal == nil || err == nil {
			t.Errorf("Write %v, InTx %v: want both refused", refusal, err)
		}

		env.left(t, 0)
	}
}

// After a nested failure, the context's transaction is over and can't take a record.
func checkEnded(t *testing.T, env world) {
	t.Helper()

	after, act := created(audit.After), created(audit.Act)

	err := inTx(t, env.caller, func(ctx context.Context) error {
		env.change(ctx, t)

		_ = env.caller.InTx(ctx, func(context.Context) error { return errWork })

		wantText(t, env.log.Write(ctx, created(audit.Change)), "rolled back or has ended")
		must(t, env.log.Write(ctx, after))

		return env.log.Write(ctx, act)
	})
	if !errors.Is(err, errWork) {
		t.Errorf("InTx: %v", err)
	}

	env.left(t, 0, after, act)
}

// A record that commits on its own still ends with the caller's context.
func checkStopped(t *testing.T, env world) {
	t.Helper()

	stopped, stop := context.WithCancel(t.Context())
	stop()

	for _, kind := range []audit.Kind{audit.After, audit.HandOver, audit.Act} {
		err := env.log.Write(stopped, created(kind))
		if !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v, want %v", kind, err, context.Canceled)
		}
	}

	wantText(t, env.log.Write(t.Context(), created("")), "unknown kind of audit action")
	env.left(t, 0)
}

// On PostgreSQL, the test's role doesn't wait for the disk. A record that the effect
// waits for does, and one in the caller's transaction commits as the caller does.
func checkDurable(t *testing.T, env world) {
	t.Helper()

	if !env.postgres {
		return // Every commit of the platform's SQLite waits for the disk.
	}

	must(t, env.execute(t, `CREATE TABLE waits (kind text, setting text);
		CREATE FUNCTION note_wait() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN INSERT INTO waits VALUES (NEW.kind, current_setting('synchronous_commit'));
		RETURN NEW; END $$;
		CREATE TRIGGER note_wait BEFORE INSERT ON audit_events
		FOR EACH ROW EXECUTE FUNCTION note_wait()`))

	alone := []audit.Kind{audit.HandOver, audit.Act}
	for _, kind := range alone {
		must(t, env.log.Write(t.Context(), created(kind)))
	}

	must(t, inTx(t, env.caller, func(ctx context.Context) error {
		return env.log.Write(ctx, created(audit.Change))
	}))

	const waited = `SELECT count(*) FROM waits
		WHERE setting = CASE kind WHEN 'change' THEN 'off' ELSE 'on' END`

	if got := env.count(t, waited); got != len(alone)+1 {
		t.Errorf("%d commits waited as they should, want %d", got, len(alone)+1)
	}
}
