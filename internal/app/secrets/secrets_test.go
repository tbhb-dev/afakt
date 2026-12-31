// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const madeUp = "made-up-value-7f3a"

// provider is a made-up provider that does what its function says.
type provider func(context.Context) error

func (provider) Complete(data secret.Data) (secret.Result, error) {
	var result secret.Result

	result.Data = data

	return result, nil
}

func (p provider) Check(
	ctx context.Context, _ string, _ secret.Data,
) (secret.Account, error) {
	return secret.Account{Name: "made-up", Expires: time.Time{}}, p(ctx)
}

func (p provider) Refresh(
	ctx context.Context, _ string, old secret.Data,
) (secret.Result, error) {
	var result secret.Result

	kind := secret.CodexLogin
	if old.Text(secret.AgyLogin.Field()) != "" {
		kind = secret.AgyLogin
	}

	result.Data = secret.TextData(kind.Field(), madeUp)

	return result, p(ctx)
}

var (
	errVendor = errors.New("vendor said " + madeUp)
	errKnown  = &secret.Error{Code: secret.ValueRefused, Detail: ""}
)

// panicInGoroutine lets the provider go on as if nothing happened.
func panicInGoroutine(ctx context.Context) error {
	done := make(chan struct{})

	safego.Go(ctx, func() {
		defer close(done)

		panic(madeUp)
	})
	<-done

	return nil
}

// wait is a call that ends only when its context does.
func wait(ctx context.Context) error {
	<-ctx.Done()

	return fmt.Errorf("waited: %w", ctx.Err())
}

type testCase struct {
	run    provider
	cancel time.Duration
	code   secret.Code
	took   time.Duration
}

func check(t *testing.T, test testCase) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if test.cancel != 0 {
		time.AfterFunc(test.cancel, cancel)
	}

	start := time.Now()
	account, err := secrets.Check(ctx, test.run, "", secret.TextData("token", madeUp))
	took := time.Since(start)

	// A cancelled or late call still has to end inside the bubble.
	time.Sleep(time.Hour)

	failure, _ := errors.AsType[*secret.Error](err)

	switch {
	case test.code == "" && (err != nil || account.Name != "made-up"):
		t.Fatalf("Check() = %v, %v", account, err)
	case test.code != "" && (failure == nil || failure.Code != test.code):
		t.Fatalf("Check() error = %v, want %s", err, test.code)
	case took != test.took:
		t.Errorf("Check() took %s, want %s", took, test.took)
	}

	if strings.Contains(fmt.Sprintf("%v %+v %#v", err, err, err), madeUp) {
		t.Errorf("the error holds the value: %v", err)
	}
}

// captureLogs returns what the default logger writes during the test.
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()

	logs, previous := new(bytes.Buffer), slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	return logs
}

// crashing panics with the data that it has to complete.
type crashing struct{ provider }

func (crashing) Complete(data secret.Data) (secret.Result, error) {
	panic(data.Text("token"))
}

//nolint:paralleltest // It reads the default logger, which is global.
func TestCompletePanic(t *testing.T) {
	logs := captureLogs(t)

	var err error

	// Complete can return before the log has the panic. The bubble waits for both.
	synctest.Test(t, func(t *testing.T) {
		_, err = secrets.Complete(t.Context(), crashing{nil}, secret.TextData("token", madeUp))
	})

	failure, ok := errors.AsType[*secret.Error](err)
	if !ok || failure.Code != secret.Internal {
		t.Errorf("Complete() = %v, want %s", err, secret.Internal)
	}

	if text := fmt.Sprintf("%v %#v %s", err, err, logs); strings.Contains(text, madeUp) ||
		!strings.Contains(text, "secrets_test.go:") {
		t.Errorf("the value is there, or the place of the panic isn't: %s", text)
	}
}

//nolint:paralleltest // It reads the default logger, which is global.
func TestCheck(t *testing.T) {
	crash := func(context.Context) error { panic(madeUp) }
	fail := func(err error) provider { return func(context.Context) error { return err } }
	hang := func(context.Context) error {
		time.Sleep(time.Hour)

		return nil
	}
	known, internal := errKnown.Code, secret.Internal
	late, gone := secret.Timeout, secret.Cancelled
	tests := map[string]testCase{
		"success":       {run: fail(nil), cancel: 0, code: "", took: 0},
		"error":         {run: fail(errKnown), cancel: 0, code: known, took: 0},
		"unknown error": {run: fail(errVendor), cancel: 0, code: internal, took: 0},
		"panic":         {run: crash, cancel: 0, code: internal, took: 0},
		"panic below":   {run: panicInGoroutine, cancel: 0, code: internal, took: 0},
		"hang":          {run: hang, cancel: 0, code: late, took: 2 * time.Minute},
		"cancel":        {run: wait, cancel: time.Second, code: gone, took: time.Second},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			logs := captureLogs(t)

			synctest.Test(t, func(t *testing.T) { check(t, test) })

			if strings.Contains(logs.String(), madeUp) {
				t.Errorf("log holds the value: %s", logs.String())
			}

			placed := strings.Contains(logs.String(), "secrets_test.go:")
			if strings.HasPrefix(name, "panic") && !placed {
				t.Errorf("log lacks the place of the panic: %s", logs.String())
			}
		})
	}
}
