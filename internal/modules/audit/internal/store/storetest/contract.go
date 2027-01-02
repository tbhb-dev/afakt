// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package storetest is the contract of the module's store, which SQLite and PostgreSQL
// both have to keep.
package storetest

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/audit"
	"go.tbhb.dev/afakt/internal/modules/audit/internal/store"
	"go.tbhb.dev/afakt/internal/platform/database"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Open opens a new database with the migrations of the module, and with those of a
// module that logs.
type Open func(t testing.TB, callers fs.FS) *database.DB

// world is a log, and a module that logs to it.
type world struct {
	log *store.Store
	// audit is the log's own handle, and caller that of the module that logs, which has
	// the table changes.
	audit, caller *database.Handle
	postgres      bool
}

// Run checks the store on the databases that open makes.
func Run(t *testing.T, postgres bool, open Open) {
	t.Helper()

	// The time in the name of the caller's migration is later than any of the log's.
	const later, changes = 20990101000001, "CREATE TABLE changes (id TEXT NOT NULL);"

	callers := databasetest.Set(later, "create_changes", changes, changes)

	for name, check := range map[string]func(*testing.T, world){
		"writes each kind without a transaction":      checkWithout,
		"has each kind right after a rollback":        checkRollback,
		"commits a record with its change":            checkCommit,
		"keeps the caller's transaction after a wait": checkRefusedWait,
		"ends the transaction of a refused record":    checkRefusedInside,
		"writes after a transaction that has ended":   checkEnded,
		"writes nothing once the caller stops":        checkStopped,
		"waits for the disk":                          checkDurable,
		"takes no value":                              checkValues,
		"takes no half of a grant":                    checkGrants,
		"never changes an entry":                      checkAppendOnly,
		"reads by secret and time in order":           checkRead,
		"says whether it has a record":                checkHas,
		"logs through the registry":                   checkRegistry,
		"keeps the records of identities":             checkIdentities,
		"keeps request claims with the change":        checkClaims,
		"keeps no secret in a record of an identity":  checkIdentityValues,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			db := open(t, callers)
			handle := db.For("audit")
			check(t, world{
				log:      store.New(handle),
				audit:    handle,
				caller:   db.For("secrets"),
				postgres: postgres,
			})
		})
	}
}

// Names of actions, as a module declares them.
const creation, grant = "secrets.create", "secrets.grant"

func newID(prefix string) string { return typeid.New(prefix, time.Now(), idbytes.New()) }

// created is the record of a new secret, as an action of this kind.
func created(kind audit.Kind) audit.Record {
	var record audit.Record

	record.Action = audit.Action{Name: creation, Kind: kind}
	record.SecretID, record.Version, record.Actor = newID("secret"), 1, "operator"

	return record
}

// granted is the record of a grant for a launch.
func granted() audit.Record {
	var record audit.Record

	record.Action = audit.Action{Name: grant, Kind: audit.HandOver}
	record.SecretID, record.Version = newID("secret"), 2
	record.GrantID, record.LaunchID = newID("grant"), newID("agent_launch")
	record.Part, record.Purpose = "llm-gateway", "model-requests"

	return record
}

var errWork = errors.New("the work failed")

// atOnce is far more than a write needs. One that waits for the caller's transaction
// would wait until the context ends.
const atOnce = 10 * time.Second

// inTx runs work in the transaction of a module, and fails if it waited.
func inTx(t *testing.T, handle *database.Handle, work func(context.Context) error) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), atOnce)
	defer cancel()

	err := handle.InTx(ctx, work)
	if ctx.Err() != nil {
		t.Fatalf("waited for %s: %v", atOnce, err)
	}

	return err
}

// change writes the caller's own record.
func (w world) change(ctx context.Context, t *testing.T) {
	t.Helper()

	transaction, err := w.caller.Tx(ctx)
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = transaction.ExecContext(ctx, "INSERT INTO changes (id) VALUES ('change')")
	must(t, err)
}

// records returns the log's records, the oldest first.
func (w world) records(t *testing.T) []audit.Record {
	t.Helper()

	var everything audit.Query

	entries, err := w.log.Read(t.Context(), everything)
	must(t, err)

	records := make([]audit.Record, 0, len(entries))

	for _, entry := range entries {
		if entry.At.IsZero() {
			t.Errorf("an entry has no time: %+v", entry)
		}

		records = append(records, entry.Record)
	}

	return records
}

// left checks what the log and the caller's table have.
func (w world) left(t *testing.T, changes int, want ...audit.Record) {
	t.Helper()

	if got := w.records(t); !sameRecords(got, want) {
		t.Errorf("the log has %+v, want %+v", got, want)
	}

	if got := w.count(t, "SELECT count(*) FROM changes"); got != changes {
		t.Errorf("%d changes, want %d", got, changes)
	}
}

func sameRecords(got, want []audit.Record) bool {
	return slices.EqualFunc(
		got,
		want,
		func(a, b audit.Record) bool { return reflect.DeepEqual(a, b) },
	)
}

// pool runs work with the pool, outside any transaction.
func (w world) pool(t *testing.T, work func(database.Querier) error) error {
	t.Helper()

	querier, err := w.audit.Querier(t.Context())
	if err != nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return work(querier)
}

func (w world) execute(t *testing.T, statement string) error {
	t.Helper()

	return w.pool(t, func(querier database.Querier) error {
		_, err := querier.ExecContext(t.Context(), statement)

		return err
	})
}

func (w world) count(t *testing.T, query string) int {
	t.Helper()

	var found int

	must(t, w.pool(t, func(querier database.Querier) error {
		return querier.QueryRowContext(t.Context(), query).Scan(&found)
	}))

	return found
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func wantText(t *testing.T, err error, want string) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("got %v, want an error about %q", err, want)
	}
}
