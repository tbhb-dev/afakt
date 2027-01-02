// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/secrets/secretstest"
)

type fakeHomes struct {
	makeErr, remErr error
	active, made    atomic.Int32
}

func (h *fakeHomes) Make() (string, error) {
	if h.makeErr != nil {
		return "", h.makeErr
	}

	h.active.Add(1)
	h.made.Add(1)

	return "home", nil
}

func (h *fakeHomes) Remove(string) error {
	h.active.Add(-1)

	return h.remErr
}

type fakeProvider struct {
	expires, exact time.Time
	err, checkErr  error
	boom           bool
	onCheck        func()
	checks         atomic.Int32
}

func (p *fakeProvider) Complete(data secrets.Data) (secrets.Result, error) {
	if p.boom {
		panic(madeUpValue)
	} else if p.err != nil {
		return secrets.Result{}, p.err
	}

	return secrets.Result{
		Data: data, Account: secrets.Account{Name: "", Expires: time.Time{}},
		Expires: p.expires, AccessExpires: time.Time{},
	}, nil
}

func (p *fakeProvider) Check(
	context.Context, string, secrets.Data,
) (secrets.Account, error) {
	p.checks.Add(1)

	if p.onCheck != nil {
		p.onCheck()
	}

	return secrets.Account{Name: "", Expires: p.exact}, p.checkErr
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
	cr    *app.Creator
}

func oneProv(prov app.Provider) map[secrets.Type]app.Provider {
	//nolint:exhaustive // The two providers that the server can create.
	return map[secrets.Type]app.Provider{
		secrets.ClaudeCodeOAuthToken: prov, secrets.GitHubPackagesToken: prov,
	}
}

func newCFix() creatorFix {
	fix := newFixture()
	homes, prov := &fakeHomes{nil, nil, atomic.Int32{}, atomic.Int32{}}, &fakeProvider{
		time.Time{}, time.Time{}, nil, nil, false, nil, atomic.Int32{},
	}

	return creatorFix{fix, homes, prov, app.NewCreator(fix.service, oneProv(prov), homes, nil)}
}

func newReq(data []byte, skip bool) secrets.NewSecret {
	var rec secrets.Secret

	rec.ProjectID, rec.Name, rec.Type = "p1", secretName, secrets.ClaudeCodeOAuthToken

	return secrets.NewSecret{
		Record: rec, Data: dataOf(rec.Type, string(data)), SkipCheck: skip, Actor: "uid:501",
	}
}

func hasCode(err error, code secrets.Code) bool {
	se, ok := errors.AsType[*secrets.Error](err)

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
		kind                     secrets.Type
		skip                     bool
		estimated, checked, want time.Time
		state                    secrets.State
		xpy                      secrets.Expiry
		chk                      int32
	}{
		{secrets.ClaudeCodeOAuthToken, false, exp, zero, exp, secrets.Ready, secrets.ExpiryEstimated, 1},
		{secrets.ClaudeCodeOAuthToken, false, zero, zero, zero, secrets.Ready, secrets.ExpiryUnknown, 1},
		{secrets.ClaudeCodeOAuthToken, true, exp, zero, exp, secrets.Unchecked, secrets.ExpiryEstimated, 0},
		{secrets.GitHubPackagesToken, false, exp.Add(time.Hour), exp, exp, secrets.Ready, secrets.ExpiryExact, 1},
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

	refused := &secrets.Error{Code: secrets.ValueRefused, Detail: ""}
	failed := &secrets.Error{Code: secrets.CheckFailed, Detail: ""}

	for _, test := range []struct {
		code  secrets.Code
		setup func(*fakeProvider)
	}{
		{secrets.ValueRefused, func(p *fakeProvider) { p.err = refused }},
		{secrets.CheckFailed, func(p *fakeProvider) { p.checkErr = failed }},
		{secrets.Internal, func(p *fakeProvider) { p.boom = true }},
	} {
		fix := newCFix()
		test.setup(fix.prov)

		req := newReq([]byte(madeUpValue), false)
		req.Record.Type = secrets.GitHubPackagesToken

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

	_, emptyErr := newCFix().cr.Create(t.Context(), newReq(nil, false))
	if !hasCode(emptyErr, secrets.ValueInvalid) {
		t.Fatalf("empty: %v", emptyErr)
	}

	// The limit counts for the encoded data, which has the field's name too.
	largest := bytes.Repeat([]byte("x"), limit-len(`{"token":""}`))
	assertCreate(t, newCFix(), newReq(append(largest, 'x'), false), secrets.ErrSecretTooLarge, 0)
	assertCreate(t, newCFix(), newReq(largest, false), nil, 1)

	fix := newCFix()
	fix.homes.remErr = errDown
	assertCreate(t, fix, newReq(val, false), nil, 1)

	if !strings.Contains(fix.output.String(), "remove home") {
		t.Fatalf("missing remove log: %q", fix.output.String())
	}

	req := newReq(val, false)
	req.Record.Type, req.Data = secrets.CodexLogin, dataOf(secrets.CodexLogin, madeUpValue)
	assertCreate(t, newCFix(), req, secrets.ErrTypeUnavailable, 0)

	fix = newCFix()
	fix.cr = app.NewCreator(fix.service, oneProv(fix.prov), nil, secrets.ErrPostgres)
	assertCreate(t, fix, newReq(val, false), secrets.ErrPostgres, 0)
	assertCreate(t, fix, newReq(val, true), secrets.ErrPostgres, 0)

	fix = newCFix()
	fix.homes.makeErr = errDown
	assertCreate(t, fix, newReq(val, false), errDown, 0)
	assertCreate(t, fix, newReq(val, true), nil, 1) // Without a check, nothing needs a folder.

	fix = newCFix()
	fix.prov.onCheck = func() { fix.values.Fail(secrets.ErrSecretStoreLocked) }
	assertCreate(t, fix, newReq(val, false), secrets.ErrSecretStoreLocked, 0)

	fix = newCFix()
	old := newReq(val, false).Record
	old.ID, old.State = "o", secrets.Ready
	fix.database.records[old.ID] = old
	assertCreate(t, fix, newReq(val, false), secrets.ErrNameTaken, 0)
}

func TestCreatorPrepare(t *testing.T) {
	t.Parallel()

	missing := &secrets.Error{Code: secrets.ToolMissing, Detail: ""}

	for _, test := range []struct {
		code  secrets.Code
		setup func(*fakeProvider, context.CancelFunc)
	}{
		{"", func(*fakeProvider, context.CancelFunc) {}},
		{secrets.ToolMissing, func(p *fakeProvider, _ context.CancelFunc) { p.err = missing }},
		{secrets.Internal, func(p *fakeProvider, _ context.CancelFunc) {
			p.err = fmt.Errorf("%w: %s", errDown, madeUpValue)
		}},
		{secrets.Internal, func(p *fakeProvider, _ context.CancelFunc) { p.boom = true }},
		{secrets.Cancelled, func(p *fakeProvider, stop context.CancelFunc) { p.onCheck = stop }},
	} {
		fix := newCFix()
		ctx, cancel := context.WithCancel(t.Context())
		test.setup(fix.prov, cancel)

		tool, err := fix.cr.Prepare(ctx, newReq(nil, false).Record, false)

		cancel()

		found := err == nil && tool == "/home/tool"
		if found != (test.code == "") || !found && (tool != "" || !hasCode(err, test.code)) ||
			fix.homes.active.Load() != 0 || len(fix.database.records) != 0 ||
			len(fix.database.entries) != 0 {
			t.Fatalf("%q: Prepare() = %q, %v", test.code, tool, err)
		}

		fix.check(t, 0, tool, err)
	}
}

func TestCreatorPrepareStops(t *testing.T) {
	t.Parallel()

	stops := func(fix creatorFix, rec secrets.Secret, skipTool bool, want error) {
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

	fix.cr = app.NewCreator(
		fix.service, oneProv(struct{ app.Provider }{fix.prov}), fix.homes, nil,
	)
	stops(fix, rec, false, nil)

	fix.cr = app.NewCreator(fix.service, oneProv(fix.prov), nil, secrets.ErrPostgres)
	stops(fix, rec, true, secrets.ErrPostgres)
	stops(fix, rec, false, secrets.ErrPostgres)
	checkRefusalOrder(t, fix, rec)

	other := rec
	other.Type = secrets.AgyLogin
	stops(newCFix(), other, true, secrets.ErrTypeUnavailable)

	fix = newCFix()
	rec.ID, rec.State = "o", secrets.Ready
	fix.database.records[rec.ID] = rec
	stops(fix, rec, true, secrets.ErrNameTaken)
}

// A store with a limit refuses a Codex sign-in before anybody signs in, and takes what
// can fit.
func TestCreatorSignInTooLarge(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		kind  secrets.Type
		limit int
		want  error
	}{
		{secrets.CodexLogin, 2560, secrets.ErrSignInTooLarge},
		{secrets.CodexLogin, 0, nil},
		{secrets.CodexLogin, 2561, nil},
		{secrets.ClaudeCodeOAuthToken, 2560, nil},
	} {
		fix := newFixture()
		service := app.New(
			fix.database, secretstest.NewFake(test.limit), fix.database, fix.lock,
			slog.New(slog.DiscardHandler), "d1",
		)
		providers := make(map[secrets.Type]app.Provider, 1)
		providers[test.kind] = new(fakeProvider)
		creator := app.NewCreator(service, providers, new(fakeHomes), nil)

		var record secrets.Secret

		record.Name, record.Type = "work", test.kind

		_, err := creator.Prepare(t.Context(), record, false)
		if !errors.Is(err, test.want) {
			t.Errorf("%s, limit %d: got %v, want %v", test.kind, test.limit, err, test.want)
		}
	}
}

func checkRefusalOrder(t *testing.T, fix creatorFix, rec secrets.Secret) {
	t.Helper()

	fix.values.Fail(secrets.ErrSecretStoreLocked)

	_, err := fix.cr.Prepare(t.Context(), rec, true)
	if !errors.Is(err, secrets.ErrPostgres) {
		t.Fatalf("refusal over locked = %v, want %v", err, secrets.ErrPostgres)
	}

	fix.values.Fail(secrets.ErrNoSecretStore)

	_, err = fix.cr.Prepare(t.Context(), rec, true)
	if !errors.Is(err, secrets.ErrNoSecretStore) {
		t.Fatalf("no store over refusal = %v, want %v", err, secrets.ErrNoSecretStore)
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
	if !errors.Is(err, secrets.ErrInvalidName) {
		t.Fatalf("invalid name over refusal = %v, want %v", err, secrets.ErrInvalidName)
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
	app.ValueStore

	started, release chan struct{}
}

func (b *blockingValues) Put(
	ctx context.Context, key string, value []byte,
) (<-chan struct{}, error) {
	close(b.started)
	<-b.release

	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("put cancelled: %w", err)
	}

	return b.ValueStore.Put(ctx, key, value)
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
		if !hasCode(err, secrets.Cancelled) || len(fix.database.records) != 0 {
			t.Fatalf("cancelled check: err=%v", err)
		}

		fix.check(t, 0, err)
	}

	fix := newCFix()
	blocked := &blockingValues{fix.values, make(chan struct{}), make(chan struct{})}
	svc := app.New(
		fix.database, blocked, fix.database, fix.lock,
		slog.New(slog.NewTextHandler(fix.output, nil)), "d1",
	)
	fix.cr = app.NewCreator(svc, oneProv(fix.prov), fix.homes, nil)

	ctx, cancel := context.WithCancel(t.Context())
	res := make(chan error, 1)

	go func() { _, e := fix.cr.Create(ctx, newReq([]byte(madeUpValue), false)); res <- e }()

	<-blocked.started
	cancel()

	shortCtx, shortCancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer shortCancel()

	err := fix.cr.Shutdown(shortCtx)
	_, lateErr := fix.cr.Create(t.Context(), newReq([]byte(madeUpValue), false))

	if !errors.Is(err, context.DeadlineExceeded) || !hasCode(lateErr, secrets.Cancelled) {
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
	if !hasCode(err, secrets.Cancelled) {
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

// trimming cuts the space around a token, as a provider's Complete can.
type trimming struct{ app.Provider }

func (trimming) Complete(data secrets.Data) (secrets.Result, error) {
	var result secrets.Result

	result.Data = secrets.TextData("token", strings.TrimSpace(data.Text("token")))

	return result, nil
}

// The store has what the provider completed, and not what the request had.
func TestCreatorStoresTheCompletedData(t *testing.T) {
	t.Parallel()

	for _, skip := range []bool{false, true} {
		fix := newCFix()
		cr := app.NewCreator(fix.service, oneProv(trimming{fix.prov}), fix.homes, nil)

		got, err := cr.Create(t.Context(), newReq([]byte(" "+madeUpValue+"\n"), skip))
		if err != nil {
			t.Fatal(err)
		}

		kept, err := fix.values.Get(t.Context(), domain.Key("d1", got.ID, 1))
		if err != nil || string(kept) != `{"token":"`+madeUpValue+`"}` {
			t.Errorf("skip %t: stored %q, %v", skip, kept, err)
		}
	}
}

func TestCreatorRequiresPackagesCheck(t *testing.T) {
	t.Parallel()

	fix := newCFix()
	fix.prov.boom = true // Reaching the provider must produce a different error.
	req := newReq([]byte(madeUpValue), true)
	req.Record.Type = secrets.GitHubPackagesToken

	_, err := fix.cr.Create(t.Context(), req)
	_, dryErr := fix.cr.Prepare(t.Context(), req.Record, req.SkipCheck)

	if !hasCode(err, secrets.ValueInvalid) || !hasCode(dryErr, secrets.ValueInvalid) ||
		fix.prov.checks.Load() != 0 || len(fix.database.records) != 0 {
		t.Fatal("unchecked creation or preparation reached the provider or wrote a record")
	}

	fix.check(t, 0, err, dryErr)
}
