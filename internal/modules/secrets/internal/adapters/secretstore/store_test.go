// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//nolint:testpackage // The constructor over a driver is private.
package secretstore

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/osdrivers/secret"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/secretstoretest"
)

// memory is a driver in memory. It reports its limit and leaves it to the store.
// It has no lock: a test changes it only while no call of the store reads that.
type memory struct {
	items    map[string][]byte
	maxBytes int
	failure  error                 // Every call but Put fails with it.
	before   func(context.Context) // It runs before Get and List.
}

func newMemory(maxBytes int) *memory {
	return &memory{
		items: map[string][]byte{}, maxBytes: maxBytes, failure: nil,
		before: func(context.Context) {},
	}
}

func (m *memory) Put(_ context.Context, key string, value []byte) error {
	if _, exists := m.items[key]; exists {
		return secret.ErrExists
	}

	m.items[key] = bytes.Clone(value)

	return nil
}

func (m *memory) Get(ctx context.Context, key string) ([]byte, error) {
	m.before(ctx)

	value, exists := m.items[key]
	if !exists || m.failure != nil {
		return nil, cmp.Or(m.failure, secret.ErrNotFound) //nolint:wrapcheck // A driver's own.
	}

	return bytes.Clone(value), nil
}

func (m *memory) Delete(_ context.Context, key string) error {
	if _, exists := m.items[key]; !exists || m.failure != nil {
		return cmp.Or(m.failure, secret.ErrNotFound) //nolint:wrapcheck // A driver's own.
	}

	delete(m.items, key)

	return nil
}

// List gives each key twice, as a keychain's search list can.
func (m *memory) List(ctx context.Context) ([]string, error) {
	m.before(ctx)

	keys := slices.Collect(maps.Keys(m.items))

	return slices.Concat(keys, keys), m.failure
}

func (m *memory) Status(context.Context) (secret.Capabilities, error) {
	can := secret.Capabilities{MayPrompt: true, MaxBytes: m.maxBytes}

	return can, m.failure
}

func TestStore(t *testing.T) {
	t.Parallel()

	for _, limit := range []int{0, 16} {
		secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
			driver := newMemory(limit)

			return secretstoretest.Fixture{
				Store:  newStore(driver),
				Lock:   func(*testing.T) { driver.failure = secret.ErrLocked },
				Unlock: func(*testing.T) { driver.failure = nil },
			}
		})
	}
}

func TestCorruptItem(t *testing.T) {
	t.Parallel()

	for _, item := range []string{"other\x00made-up", "made-up"} {
		driver := newMemory(0)
		driver.items["key"] = []byte(item)

		value, err := newStore(driver).Get(t.Context(), "key")
		if !errors.Is(err, secrets.ErrSecretStoreDenied) || value != nil {
			t.Errorf("Get of %q = %d bytes, %v, want denied", item, len(value), err)
		}
	}
}

func TestErrors(t *testing.T) {
	t.Parallel()

	for cause, want := range map[error]error{
		secret.ErrNotFound:    secrets.ErrSecretNotFound,
		secret.ErrExists:      secrets.ErrSecretExists,
		secret.ErrLocked:      secrets.ErrSecretStoreLocked,
		secret.ErrDenied:      secrets.ErrSecretStoreDenied,
		secret.ErrUnavailable: secrets.ErrSecretStoreUnavailable,
		secret.ErrNoStore:     secrets.ErrNoSecretStore,
		secret.ErrTooLarge:    secrets.ErrSecretTooLarge,
		context.Canceled:      secrets.ErrSecretStoreUnavailable,
	} {
		driver := newMemory(0)
		driver.failure = cause
		values, ctx := newStore(driver), t.Context()

		_, get := values.Get(ctx, "key")
		_, list := values.List(ctx, "")
		_, status := values.Status(ctx)
		_, put := values.Put(ctx, "key", nil)
		calls := []error{put, get, list, status}

		// A missing item counts as deleted, as the suite shows.
		if !errors.Is(cause, secret.ErrNotFound) {
			calls = append(calls, values.Delete(ctx, "key"))
		}

		for i, err := range calls {
			if !errors.Is(err, want) || !strings.Contains(err.Error(), cause.Error()) {
				t.Errorf("call %d on %v = %v, want %v", i, cause, err, want)
			}
		}
	}
}

func TestCancellation(t *testing.T) {
	t.Parallel()

	driver := newMemory(0)
	values := newStore(driver)
	ctx, cancel := context.WithCancel(t.Context())

	// The caller gives up during the call, and the driver returns that error.
	driver.before = func(call context.Context) {
		cancel()
		<-call.Done()
		driver.failure = call.Err()
	}

	_, during := values.List(ctx, "")

	driver.before = func(context.Context) { t.Error("a call after the cancellation") }

	_, after := values.List(ctx, "")

	for _, err := range []error{during, after} {
		if !errors.Is(err, secrets.ErrSecretStoreUnavailable) || !errors.Is(err, context.Canceled) {
			t.Errorf("List = %v, want unavailable and cancelled", err)
		}
	}
}

// late is a driver whose Get and Put answer after a while, whatever the caller does,
// as a native call does. Its Status answers at once, so that a Put gets that far.
type late struct {
	*memory

	after   time.Duration
	failure error
	wrote   chan []byte
}

func (l late) Get(context.Context, string) ([]byte, error) {
	time.Sleep(l.after)

	if l.failure != nil {
		return nil, l.failure
	}

	return []byte("key\x00made-up"), nil
}

func (l late) Put(_ context.Context, _ string, item []byte) error {
	time.Sleep(l.after)

	l.wrote <- bytes.Clone(item)

	return l.failure
}

// pending is one call of the store: when the store answers and with what, when the
// caller leaves, and whether it saves or reads.
type pending struct {
	answers, leaves time.Duration
	failure         error
	save            bool
}

// limit is what a call of the store gets, as the store's users know it.
const limit = 30 * time.Second

// play runs the call in a bubble, and says what's wrong with its end, or nothing.
func (p pending) play(parent context.Context) string {
	driver := late{newMemory(0), p.answers, p.failure, make(chan []byte, 1)}
	start := time.Now()
	got, settled, err := p.call(parent, newStore(driver))
	took, early := time.Since(start), closed(settled)

	// The driver's call goes on. It has to end before the bubble does.
	time.Sleep(time.Until(start.Add(p.answers)))
	synctest.Wait()

	return cmp.Or(
		p.judge(took, got, err), p.judgeWrite(driver.wrote),
		p.judgeSettled(settled != nil, early, closed(settled)),
	)
}

func closed(settled <-chan struct{}) bool {
	select {
	case <-settled:
		return true
	default:
		return false
	}
}

// judgeSettled says what's wrong with the channel of a save, or nothing: only a save that
// goes on after its caller returns one, and it closes when the driver's call ends.
func (p pending) judgeSettled(returned, early, end bool) string {
	left := p.save && p.answers > min(p.leaves, limit)
	if returned != left || early || end != left {
		return fmt.Sprintf("channel returned %t, closed early %t, closed at the end %t, want %t",
			returned, early, end, left)
	}

	return ""
}

// call saves or reads, for a caller that leaves in time.
func (p pending) call(
	parent context.Context, values *store,
) ([]byte, <-chan struct{}, error) {
	ctx, cancel := context.WithCancel(parent)

	defer cancel()
	defer time.AfterFunc(p.leaves, cancel).Stop()

	if !p.save {
		got, err := values.Get(ctx, "key")

		return got, nil, err
	}

	value := []byte("made-up")
	settled, err := values.Put(ctx, "key", value)
	clear(value) // The caller has its buffer back.

	return nil, settled, err
}

// wanted returns the kinds that the call's error has to have.
func (p pending) wanted() []error {
	switch {
	case p.answers < min(p.leaves, limit):
		return map[error][]error{
			secret.ErrLocked: {secrets.ErrSecretStoreLocked},
			secret.ErrDenied: {secrets.ErrSecretStoreDenied},
		}[p.failure]
	case limit < p.leaves:
		return []error{secrets.ErrSecretStoreUnanswered}
	default:
		return []error{secrets.ErrSecretStoreUnavailable, context.Canceled}
	}
}

// judge says what's wrong with the call's end, or nothing.
func (p pending) judge(took time.Duration, got []byte, err error) string {
	want := p.wanted()
	kinds := slices.DeleteFunc([]error{
		secrets.ErrSecretStoreLocked,
		secrets.ErrSecretStoreDenied,
		secrets.ErrSecretStoreUnanswered,
		secrets.ErrSecretStoreUnavailable,
		context.Canceled,
	}, func(kind error) bool { return !errors.Is(err, kind) })

	value := ""
	if !p.save && want == nil {
		value = "made-up"
	}

	// Only a save that can still write says so.
	_, late := errors.AsType[*secrets.PutPendingError](err)
	if took != min(p.answers, p.leaves, limit) || !slices.Equal(kinds, want) ||
		(err == nil) != (want == nil) || string(got) != value ||
		late != (p.save && took < p.answers) {
		return fmt.Sprintf("after %s: %d bytes and %v, want %v", took, len(got), err, want)
	}

	return ""
}

// judgeWrite says what's wrong with what a save wrote, also a late one.
func (p pending) judgeWrite(wrote <-chan []byte) string {
	if !p.save {
		return ""
	}

	select {
	case item := <-wrote:
		if string(item) != "key\x00made-up" {
			return fmt.Sprintf("the late item has %d bytes, or other ones", len(item))
		}

		return ""
	default:
		return "nothing was written"
	}
}

// A call ends with the store's answer, after 30 seconds, or when the caller leaves,
// whichever comes first. Only a store that says it's locked is reported as locked,
// and a late save still writes the value that it got.
func TestUnanswered(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		// Half and quarter seconds keep the answer, the caller, and the limit apart.
		seconds := rapid.Map(rapid.IntRange(0, 60), func(n int) time.Duration {
			return time.Duration(n) * time.Second
		})
		call := pending{
			answers: seconds.Draw(run, "answers") + time.Second/2,
			leaves:  seconds.Draw(run, "leaves") + time.Second/4,
			failure: rapid.SampledFrom([]error{nil, secret.ErrLocked, secret.ErrDenied}).
				Draw(run, "failure"),
			save: rapid.Bool().Draw(run, "save"),
		}
		wrong := ""

		// The bubble's own test can't fail, or rapid wouldn't find a shorter case.
		synctest.Test(t, func(t *testing.T) { wrong = call.play(t.Context()) })

		if wrong != "" {
			run.Fatal(wrong)
		}
	})
}

func TestPanic(t *testing.T) {
	t.Parallel()

	driver := newMemory(0)
	driver.before = func(context.Context) { panic("made-up value") }

	_, err := newStore(driver).Get(t.Context(), "key")
	if !errors.Is(err, secrets.ErrSecretStoreUnavailable) ||
		strings.Contains(err.Error(), "made-up") {
		t.Fatalf("Get = %v, want unavailable without the panic's value", err)
	}
}
