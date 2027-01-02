// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/audit"
)

var errFull = errors.New("disk full")

func create() audit.Action { return audit.Action{Name: "secrets.create", Kind: audit.Act} }

func grant() audit.Action { return audit.Action{Name: "secrets.grant", Kind: audit.HandOver} }

func update() audit.Action { return audit.Action{Name: "secrets.update", Kind: audit.Change} }

// key is where a test context has its transaction.
type key struct{}

// writer keeps what it gets, and returns err.
type writer struct {
	records  []audit.Record
	contexts []context.Context
	err      error
}

func (w *writer) Write(ctx context.Context, r audit.Record) error {
	w.records, w.contexts = append(w.records, r), append(w.contexts, ctx)

	return w.err
}

func TestActionClaimedTwice(t *testing.T) {
	t.Parallel()

	registry := audit.NewRegistry(&writer{records: nil, contexts: nil, err: nil})

	_, err := registry.Logger(create())
	if err != nil {
		t.Fatal(err)
	}

	// The name is the claim, also with another kind.
	for _, again := range []audit.Action{create(), {Name: create().Name, Kind: audit.Change}} {
		logger, err := registry.Logger(again)
		if err == nil || logger != nil {
			t.Errorf("Logger(%+v) = %v, %v, want a refusal", again, logger, err)
		}
	}
}

func TestRefusedCallClaimsNothing(t *testing.T) {
	t.Parallel()

	registry := audit.NewRegistry(&writer{records: nil, contexts: nil, err: nil})

	_, err := registry.Logger(create())
	if err != nil {
		t.Fatal(err)
	}

	for _, actions := range [][]audit.Action{{grant(), create()}, {grant(), update(), grant()}} {
		_, err = registry.Logger(actions...)
		if err == nil {
			t.Errorf("Logger(%+v) passed, want a refusal", actions)
		}
	}

	_, err = registry.Logger(grant(), update())
	if err != nil {
		t.Errorf("after refused calls: %v", err)
	}
}

func TestLogRefusesAnotherAction(t *testing.T) {
	t.Parallel()

	written := &writer{records: nil, contexts: nil, err: nil}
	registry := audit.NewRegistry(written)
	actions := []audit.Action{create()}

	logger, err := registry.Logger(actions...)
	if err != nil || logger == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	_, err = registry.Logger(grant())
	if err != nil {
		t.Fatal(err)
	}

	// Neither another module's action nor another kind gets in, also not through the
	// slice that made the logger.
	actions[0] = grant()

	others := []audit.Action{
		grant(), update(), {Name: create().Name, Kind: audit.After}, {Name: "", Kind: ""},
	}

	for _, other := range others {
		var record audit.Record

		record.Action = other

		err = logger.Log(t.Context(), record)
		if err == nil {
			t.Errorf("Log(%+v) passed, want a refusal", other)
		}
	}

	if len(written.records) != 0 {
		t.Errorf("the writer got %+v", written.records)
	}
}

func TestLogPassesOn(t *testing.T) {
	t.Parallel()

	written := &writer{records: nil, contexts: nil, err: nil}

	logger, err := audit.NewRegistry(written).Logger(create(), grant())
	if err != nil || logger == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	// The context carries the transaction.
	ctx := context.WithValue(t.Context(), key{}, "transaction")

	var record audit.Record

	record.Action, record.SecretID, record.Version, record.Actor = grant(), "secret", 2, "actor"
	record.GrantID, record.Part, record.Purpose, record.LaunchID = "grant", "part", "purpose", "launch"

	err = logger.Log(ctx, record)
	if err != nil || !reflect.DeepEqual(written.records, []audit.Record{record}) ||
		written.contexts[0] != ctx {
		t.Errorf("Log = %v, and the writer got %+v", err, written.records)
	}

	written.err = errFull

	err = logger.Log(ctx, record)
	if !errors.Is(err, written.err) {
		t.Errorf("Log = %v, want %v", err, written.err)
	}
}
