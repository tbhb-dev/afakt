// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

type fakeHomes struct {
	makeErr, remErr error
	active          atomic.Int32
}

func (h *fakeHomes) Make() (string, error) {
	if h.makeErr != nil {
		return "", h.makeErr
	}

	h.active.Add(1)

	return "home", nil
}

func (h *fakeHomes) Remove(string) error {
	h.active.Add(-1)

	return h.remErr
}

type fakeProvider struct {
	expires, exact time.Time
	err, checkErr  error
	askTwice, boom bool
	onCheck        func()
	checks         atomic.Int32
}

func (p *fakeProvider) Create(
	ctx context.Context, _ string, person port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	if p.boom {
		panic(madeUpValue)
	} else if p.err != nil {
		return port.SecretResult{}, p.err
	}

	_ = person.Show(ctx, "line")
	_ = person.Open(ctx, "https://example.invalid", "code")

	var question port.SecretQuestion

	val, err := person.Ask(ctx, question)
	if err == nil && p.askTwice {
		_, err = person.Ask(ctx, question)
	}

	if err != nil {
		return port.SecretResult{}, err //nolint:wrapcheck // Forward error.
	}

	return port.SecretResult{
		Value: val, Account: port.SecretAccount{Name: "", Expires: time.Time{}},
		Expires: p.expires, AccessExpires: time.Time{},
	}, nil
}

func (p *fakeProvider) Check(
	context.Context, string, port.SecretValue,
) (port.SecretAccount, error) {
	p.checks.Add(1)

	if p.onCheck != nil {
		p.onCheck()
	}

	return port.SecretAccount{Name: "", Expires: p.exact}, p.checkErr
}

func (p *fakeProvider) Prepare(ctx context.Context, home string) (string, error) {
	if p.onCheck != nil {
		p.onCheck()
	}

	if p.boom {
		panic(madeUpValue)
	}

	return "/" + home + "/tool", errors.Join(p.err, ctx.Err())
}

type creatorFix struct {
	fixture

	homes *fakeHomes
	prov  *fakeProvider
	cr    *secrets.Creator
}

func oneProv(prov port.SecretProvider) map[secret.Type]port.SecretProvider {
	//nolint:exhaustive // The two providers that the server can create.
	return map[secret.Type]port.SecretProvider{
		secret.ClaudeCodeOAuthToken: prov, secret.GitHubPackagesToken: prov,
	}
}

func newCFix() creatorFix {
	fix := newFixture()
	homes, prov := &fakeHomes{nil, nil, atomic.Int32{}}, &fakeProvider{
		time.Time{}, time.Time{}, nil, nil, false, false, nil, atomic.Int32{},
	}

	return creatorFix{fix, homes, prov, secrets.NewCreator(fix.service, oneProv(prov), homes, nil)}
}

func newReq(data []byte, skip bool) secrets.NewSecret {
	var rec secret.Secret

	rec.ProjectID, rec.Name, rec.Type = "p1", secretName, secret.ClaudeCodeOAuthToken

	return secrets.NewSecret{
		Record: rec, Value: port.NewSecretValue(data), SkipCheck: skip, Actor: "uid:501",
	}
}

func hasCode(err error, code port.SecretCode) bool {
	se, ok := errors.AsType[*port.SecretError](err)

	return ok && se.Code == code
}

func assertCreate(t *testing.T, fix creatorFix, req secrets.NewSecret, want error, items int) {
	t.Helper()

	_, err := fix.cr.Create(t.Context(), req)
	if !errors.Is(err, want) {
		t.Fatalf("Create() = %v, want %v", err, want)
	}

	fix.values.Fail(nil)
	fix.check(t, items, err)
}

func TestCreatorSuccessAndSkipCheck(t *testing.T) {
	t.Parallel()

	exp := time.Date(2027, 12, 23, 0, 0, 0, 0, time.UTC)

	var zero time.Time

	for _, test := range []struct {
		kind                     secret.Type
		skip                     bool
		estimated, checked, want time.Time
		state                    secret.State
		xpy                      secret.Expiry
		chk                      int32
	}{
		{secret.ClaudeCodeOAuthToken, false, exp, zero, exp, secret.Ready, secret.ExpiryEstimated, 1},
		{secret.ClaudeCodeOAuthToken, false, zero, zero, zero, secret.Ready, secret.ExpiryUnknown, 1},
		{secret.ClaudeCodeOAuthToken, true, exp, zero, exp, secret.Unchecked, secret.ExpiryEstimated, 0},
		{secret.GitHubPackagesToken, false, exp.Add(time.Hour), exp, exp, secret.Ready, secret.ExpiryExact, 1},
	} {
		fix := newCFix()
		fix.prov.expires, fix.prov.exact = test.estimated, test.checked
		req := newReq([]byte(madeUpValue), test.skip)
		req.Record.Type = test.kind

		got, err := fix.cr.Create(t.Context(), req)
		if err != nil || got.State != test.state || got.Expiry != test.xpy ||
			!got.ExpiresAt.Equal(test.want) || got.CreatedAt.IsZero() ||
			fix.prov.checks.Load() != test.chk || fix.homes.active.Load() != 0 ||
			strings.Contains(fmt.Sprintf("%+v", req), madeUpValue) {
			t.Fatalf("got=%+v err=%v checks=%d", got, err, fix.prov.checks.Load())
		}

		fix.check(t, 1, got, err)
	}
}

func TestCreatorProviderFailures(t *testing.T) {
	t.Parallel()

	refused := &port.SecretError{Code: port.SecretValueRefused, Detail: "", Granted: false}
	failed := &port.SecretError{Code: port.SecretCheckFailed, Detail: "", Granted: false}

	for _, test := range []struct {
		code  port.SecretCode
		setup func(*fakeProvider)
	}{
		{port.SecretValueRefused, func(p *fakeProvider) { p.err = refused }},
		{port.SecretCheckFailed, func(p *fakeProvider) { p.checkErr = failed }},
		{port.SecretInternal, func(p *fakeProvider) { p.boom = true }},
		{port.SecretValueInvalid, func(p *fakeProvider) { p.askTwice = true }},
	} {
		fix := newCFix()
		test.setup(fix.prov)

		req := newReq([]byte(madeUpValue), false)
		req.Record.Type = secret.GitHubPackagesToken

		_, err := fix.cr.Create(t.Context(), req)
		if !hasCode(err, test.code) || len(fix.database.records) != 0 ||
			fix.homes.active.Load() != 0 {
			t.Fatalf("%s: err=%v records=%d", test.code, err, len(fix.database.records))
		}

		fix.check(t, 0, err)
	}
}

func TestCreatorPreconditions(t *testing.T) {
	t.Parallel()

	const limit = 32 * 1024

	val := []byte(madeUpValue)

	assertCreate(t, newCFix(), newReq(nil, false), secrets.ErrEmptyValue, 0)
	assertCreate(t, newCFix(), newReq(make([]byte, limit+1), false), port.ErrSecretTooLarge, 0)
	assertCreate(t, newCFix(), newReq(make([]byte, limit), false), nil, 1)

	fix := newCFix()
	fix.homes.remErr = errDown
	assertCreate(t, fix, newReq(val, false), nil, 1)

	if !strings.Contains(fix.output.String(), "remove home") {
		t.Fatalf("missing remove log: %q", fix.output.String())
	}

	req := newReq(val, false)
	req.Record.Type = secret.CodexLogin
	assertCreate(t, newCFix(), req, secrets.ErrTypeUnavailable, 0)

	fix = newCFix()
	fix.cr = secrets.NewCreator(fix.service, oneProv(fix.prov), nil, secrets.ErrPostgres)
	assertCreate(t, fix, newReq(val, false), secrets.ErrPostgres, 0)
	assertCreate(t, fix, newReq(val, true), secrets.ErrPostgres, 0)

	fix = newCFix()
	fix.homes.makeErr = errDown
	assertCreate(t, fix, newReq(val, false), errDown, 0)

	fix = newCFix()
	fix.prov.onCheck = func() { fix.values.Fail(port.ErrSecretStoreLocked) }
	assertCreate(t, fix, newReq(val, false), port.ErrSecretStoreLocked, 0)

	fix = newCFix()
	old := newReq(val, false).Record
	old.ID, old.State = "o", secret.Ready
	fix.database.records[old.ID] = old
	assertCreate(t, fix, newReq(val, false), secret.ErrNameTaken, 0)
}

func TestCreatorPrepare(t *testing.T) {
	t.Parallel()

	missing := &port.SecretError{Code: port.SecretToolMissing, Detail: "", Granted: false}

	for _, test := range []struct {
		code  port.SecretCode
		setup func(*fakeProvider, context.CancelFunc)
	}{
		{"", func(*fakeProvider, context.CancelFunc) {}},
		{port.SecretToolMissing, func(p *fakeProvider, _ context.CancelFunc) { p.err = missing }},
		{port.SecretInternal, func(p *fakeProvider, _ context.CancelFunc) {
			p.err = fmt.Errorf("%w: %s", errDown, madeUpValue)
		}},
		{port.SecretInternal, func(p *fakeProvider, _ context.CancelFunc) { p.boom = true }},
		{port.SecretCancelled, func(p *fakeProvider, stop context.CancelFunc) { p.onCheck = stop }},
	} {
		fix := newCFix()
		ctx, cancel := context.WithCancel(t.Context())
		test.setup(fix.prov, cancel)

		tool, err := fix.cr.Prepare(ctx, newReq(nil, false).Record, false)

		cancel()

		found := err == nil && tool == "/home/tool"
		if found != (test.code == "") || !found && (tool != "" || !hasCode(err, test.code)) ||
			fix.homes.active.Load() != 0 || len(fix.database.records) != 0 {
			t.Fatalf("%q: Prepare() = %q, %v", test.code, tool, err)
		}

		fix.check(t, 0, tool, err)
	}
}

func TestCreatorPrepareStops(t *testing.T) {
	t.Parallel()

	stops := func(fix creatorFix, rec secret.Secret, skipTool bool, want error) {
		t.Helper()

		fix.prov.boom = true // No case may reach the provider.
		tool, err := fix.cr.Prepare(t.Context(), rec, skipTool)

		if tool != "" || !errors.Is(err, want) || fix.homes.active.Load() != 0 {
			t.Fatalf("Prepare() = %q, %v, want %v", tool, err, want)
		}

		fix.check(t, 0, err)
	}

	rec := newReq(nil, false).Record

	fix := newCFix()
	fix.homes.makeErr = errDown
	stops(fix, rec, false, errDown)
	stops(fix, rec, true, nil)

	fix.cr = secrets.NewCreator(
		fix.service, oneProv(struct{ port.SecretProvider }{fix.prov}), fix.homes, nil,
	)
	stops(fix, rec, false, nil)

	fix.cr = secrets.NewCreator(fix.service, oneProv(fix.prov), nil, secrets.ErrPostgres)
	stops(fix, rec, true, secrets.ErrPostgres)
	stops(fix, rec, false, secrets.ErrPostgres)
	checkRefusalOrder(t, fix, rec)

	other := rec
	other.Type = secret.CodexLogin
	stops(newCFix(), other, true, secrets.ErrTypeUnavailable)

	fix = newCFix()
	rec.ID, rec.State = "o", secret.Ready
	fix.database.records[rec.ID] = rec
	stops(fix, rec, true, secret.ErrNameTaken)
}

func checkRefusalOrder(t *testing.T, fix creatorFix, rec secret.Secret) {
	t.Helper()

	fix.values.Fail(port.ErrSecretStoreLocked)

	_, err := fix.cr.Prepare(t.Context(), rec, true)
	if !errors.Is(err, secrets.ErrPostgres) {
		t.Fatalf("refusal over locked = %v, want %v", err, secrets.ErrPostgres)
	}

	fix.values.Fail(port.ErrNoSecretStore)

	_, err = fix.cr.Prepare(t.Context(), rec, true)
	if !errors.Is(err, port.ErrNoSecretStore) {
		t.Fatalf("no store over refusal = %v, want %v", err, port.ErrNoSecretStore)
	}

	fix.values.Fail(nil)

	badType := rec
	badType.Type = "unknown"

	_, err = fix.cr.Prepare(t.Context(), badType, true)
	if !errors.Is(err, secrets.ErrUnknownType) {
		t.Fatalf("unknown type over refusal = %v, want %v", err, secrets.ErrUnknownType)
	}

	badName := rec
	badName.Name = "BAD"

	_, err = fix.cr.Prepare(t.Context(), badName, true)
	if !errors.Is(err, secret.ErrInvalidName) {
		t.Fatalf("invalid name over refusal = %v, want %v", err, secret.ErrInvalidName)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// A select between a free turn and an ended context picks one at random, so one try
	// could pass by luck.
	for range 100 {
		_, err = fix.cr.Prepare(ctx, rec, true)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("canceled over refusal = %v, want %v", err, context.Canceled)
		}
	}
}

type blockingValues struct {
	port.SecretValueStore

	started, release chan struct{}
}

func (b *blockingValues) Put(ctx context.Context, key string, value []byte) error {
	close(b.started)
	<-b.release

	err := ctx.Err()
	if err != nil {
		return fmt.Errorf("put cancelled: %w", err)
	}

	return b.SecretValueStore.Put(ctx, key, value) //nolint:wrapcheck // Test wrapper.
}

func TestCreatorCancelAndShutdown(t *testing.T) {
	t.Parallel()

	for _, act := range []func(creatorFix, context.CancelFunc){
		func(_ creatorFix, cancel context.CancelFunc) { cancel() },
		func(fix creatorFix, _ context.CancelFunc) { _ = fix.cr.Shutdown(t.Context()) },
	} {
		fix := newCFix()
		ctx, cancel := context.WithCancel(t.Context())
		fix.prov.onCheck = func() { act(fix, cancel) }

		_, err := fix.cr.Create(ctx, newReq([]byte(madeUpValue), false))
		if !hasCode(err, port.SecretCancelled) || len(fix.database.records) != 0 {
			t.Fatalf("cancelled check: err=%v", err)
		}

		fix.check(t, 0, err)
	}

	fix := newCFix()
	blocked := &blockingValues{fix.values, make(chan struct{}), make(chan struct{})}
	svc := secrets.New(
		fix.database, blocked, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1",
	)
	fix.cr = secrets.NewCreator(svc, oneProv(fix.prov), fix.homes, nil)

	ctx, cancel := context.WithCancel(t.Context())
	res := make(chan error, 1)

	go func() { _, e := fix.cr.Create(ctx, newReq([]byte(madeUpValue), false)); res <- e }()

	<-blocked.started
	cancel()

	shortCtx, shortCancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer shortCancel()

	err := fix.cr.Shutdown(shortCtx)
	_, lateErr := fix.cr.Create(t.Context(), newReq([]byte(madeUpValue), false))

	if !errors.Is(err, context.DeadlineExceeded) || !hasCode(lateErr, port.SecretCancelled) {
		t.Fatalf("Shutdown=%v late=%v", err, lateErr)
	}

	close(blocked.release)

	err = fix.cr.Shutdown(t.Context())
	if err != nil || <-res != nil || len(fix.database.records) != 1 ||
		fix.homes.active.Load() != 0 {
		t.Fatalf("shutdown=%v records=%d", err, len(fix.database.records))
	}

	fix.check(t, 1)
}

// Canceling a Create right before it writes must not block the next Create.
func TestCreatorSaveAfterCancel(t *testing.T) {
	t.Parallel()

	fix := newCFix()
	ctx, cancel := context.WithCancel(t.Context())
	fix.prov.onCheck = cancel

	_, err := fix.cr.Create(ctx, newReq([]byte(madeUpValue), false))
	if !hasCode(err, port.SecretCancelled) {
		t.Fatalf("canceled save: %v", err)
	}

	fix.prov.onCheck = nil
	next := make(chan error, 1)

	go func() {
		_, err := fix.cr.Create(t.Context(), newReq([]byte(madeUpValue), false))
		next <- err
	}()

	select {
	case err = <-next:
	case <-time.After(5 * time.Second): // Not in a bubble, whose clock stands still at a mutex.
		t.Fatal("a second Create() is still blocked after 5 seconds")
	}

	if err != nil {
		t.Error(err)
	}

	fix.check(t, 1, err)
}

func TestCreatorRequiresPackagesCheck(t *testing.T) {
	t.Parallel()

	fix := newCFix()
	fix.prov.boom = true // Reaching the provider must produce a different error.
	req := newReq([]byte(madeUpValue), true)
	req.Record.Type = secret.GitHubPackagesToken

	_, err := fix.cr.Create(t.Context(), req)
	_, dryErr := fix.cr.Prepare(t.Context(), req.Record, req.SkipCheck)

	if !hasCode(err, port.SecretValueInvalid) || !hasCode(dryErr, port.SecretValueInvalid) ||
		fix.prov.checks.Load() != 0 || len(fix.database.records) != 0 {
		t.Fatal("unchecked creation or preparation reached the provider or wrote a record")
	}

	fix.check(t, 0, err, dryErr)
}
