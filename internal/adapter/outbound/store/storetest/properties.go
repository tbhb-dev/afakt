// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

type actions = map[string]func(*rapid.T)

// Properties draws calls and compares each answer with a model in memory. Both
// databases have to match the same model, so they give the same answers. The
// database is new, and both stores reach it.
func Properties(t *testing.T, store, writer secrets.Records, database *sql.DB) {
	t.Helper()

	shared := world{stores: []secrets.Records{store, writer}}

	rapid.Check(t, func(run *rapid.T) {
		_, err := database.ExecContext(run.Context(), "DELETE FROM secrets")
		expect(run, "clear", err, nil)
		run.Repeat(secretActions(shared))
	})
}

// world is one database, and the stores that reach it.
type world struct {
	stores []secrets.Records
}

// store draws who makes the next call.
//
//nolint:ireturn // The model calls the contract.
func (w world) store(run *rapid.T) secrets.Records { return *pick(run, "store", w.stores) }

// pick draws one of the items, or another action if there are none yet.
func pick[T any](run *rapid.T, label string, items []T) *T {
	if len(items) == 0 {
		run.Skip("nothing to pick yet")
	}

	return &items[rapid.IntRange(0, len(items)-1).Draw(run, label)]
}

// pickRead draws what the caller read: the last item three times in four, and
// otherwise any.
func pickRead[T any](run *rapid.T, history []T) *T {
	if len(history) > 0 && rapid.SampledFrom([]bool{true, true, true, false}).Draw(run, "current") {
		return last(history)
	}

	return pick(run, "read", history)
}

func last[T any](items []T) *T { return &items[len(items)-1] }

// expect compares errors.
func expect(run *rapid.T, call string, got, want error) {
	expectSame(run, call, errors.Is(got, want), got, want)
}

// expectSame fails with a message that stays the same, because rapid shrinks a case
// only while it does. What varies goes to the log.
func expectSame(run *rapid.T, call string, same bool, got, want any) {
	if !same {
		run.Logf("%s: got %+v, want %+v", call, got, want)
		run.Fatalf("%s: wrong answer", call)
	}
}

// secretModel has each secret as it was after each write.
type secretModel struct {
	world

	secrets [][]secret.Secret
}

// A write with an old version or revision changes nothing, a deleted secret
// never comes back, and each read shows exactly the writes that succeeded.
func secretActions(shared world) actions {
	model := secretModel{world: shared, secrets: nil}

	return actions{
		"insert": model.insert, "read": model.read, "list": model.list,
		"move": model.move, "set state": model.setState,
	}
}

// live returns the secrets that aren't deleted.
func (m *secretModel) live() []secret.Secret {
	var live []secret.Secret

	for _, history := range m.secrets {
		if last(history).State != secret.Deleted {
			live = append(live, *last(history))
		}
	}

	return live
}

func (m *secretModel) insert(run *rapid.T) {
	var record secret.Secret

	record.ID, record.ProjectID = secret.NewID(time.Now(), idbytes.New()), defaultProject
	record.Name = rapid.SampledFrom([]string{"a", "a-b", "ab", "a0"}).Draw(run, "name")
	record.Type, record.Revision = secret.CodexLogin, 1
	record.Value = secretValue(run, 1, secret.Unchecked, secret.Ready)

	var want error

	taken := func(other secret.Secret) bool { return other.Name == record.Name }
	if slices.ContainsFunc(m.live(), taken) {
		want = secret.ErrNameTaken
	} else {
		m.secrets = append(m.secrets, []secret.Secret{record})
	}

	expect(run, "insert", m.store(run).InsertSecret(run.Context(), record), want)
}

func (m *secretModel) read(run *rapid.T) {
	want := *last(*pick(run, "secret", m.secrets))
	got, err := m.store(run).ReadSecret(run.Context(), want.ID)
	expect(run, "read", err, nil)
	expectSame(run, "read", sameSecret(got, want), got, want)
}

// The names come in the order of their bytes, whatever the database's collation:
// en_US.UTF-8 has a0 before a-b.
func (m *secretModel) list(run *rapid.T) {
	want := m.live()
	got, err := m.store(run).ListSecrets(run.Context())
	expect(run, "list", err, nil)

	slices.SortFunc(want, func(a, b secret.Secret) int { return strings.Compare(a.Name, b.Name) })
	expectSame(run, "list", slices.EqualFunc(got, want, sameSecret), got, want)
}

func (m *secretModel) move(run *rapid.T) {
	history := pick(run, "secret", m.secrets)
	next, from := *last(*history), pickRead(run, *history).Version
	version := from + rapid.SampledFrom([]uint64{1, 2, 0}).Draw(run, "newer by")
	value := secretValue(run, version, secret.Ready, secret.Unchecked, secret.Missing)

	var want error

	switch {
	case version == from || value.State == secret.Missing:
		want = secret.ErrTransition
	case next.State == secret.Deleted || next.Version != from:
		want = secret.ErrStale
	default:
		next.Value, next.StateReason, next.Revision = value, "", next.Revision+1
		*history = append(*history, next)
	}

	expect(run, "move", m.store(run).MoveSecretVersion(run.Context(), next.ID, from, value), want)
}

func (m *secretModel) setState(run *rapid.T) {
	history := pick(run, "secret", m.secrets)
	next, read := *last(*history), *pickRead(run, *history)
	state := rapid.SampledFrom([]secret.State{
		secret.Ready, secret.NeedsRotation, secret.Missing, secret.Deleted, secret.Unchecked,
	}).Draw(run, "state")
	reason := rapid.SampledFrom([]string{"", "cleanup-pending"}).Draw(run, "reason")
	want := secret.CheckTransition(read.State, state)

	switch {
	case want != nil:
	case next.Revision != read.Revision:
		want = secret.ErrStale
	default:
		next.State, next.StateReason, next.Revision = state, reason, next.Revision+1
		*history = append(*history, next)
	}

	expect(run, "set state", m.store(run).SetSecretState(run.Context(), read, state, reason), want)
}

func secretValue(run *rapid.T, version uint64, states ...secret.State) secret.Value {
	var value secret.Value

	value.Version, value.Expiry = version, secret.ExpiryUnknown
	value.State = rapid.SampledFrom(states).Draw(run, "state")

	if rapid.Bool().Draw(run, "expires") {
		value.ExpiresAt = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
		value.Expiry = secret.ExpiryExact
	}

	return value
}
