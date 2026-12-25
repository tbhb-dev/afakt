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
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/support/safego"
)

const madeUp = "made-up-value-7f3a"

// provider is a made-up provider that does what its function says.
type provider func(context.Context) error

func (p provider) Create(
	ctx context.Context, _ string, _ port.SecretPerson, _ port.SecretOptions,
) (port.SecretResult, error) {
	return port.SecretResult{
		Value:   port.NewSecretValue([]byte(madeUp)),
		Account: port.SecretAccount{Name: "", Expires: time.Time{}},
		Expires: time.Time{}, AccessExpires: time.Time{},
	}, p(ctx)
}

func (p provider) Check(
	ctx context.Context, _ string, _ port.SecretValue,
) (port.SecretAccount, error) {
	return port.SecretAccount{Name: "made-up", Expires: time.Time{}}, p(ctx)
}

var (
	errVendor = errors.New("vendor said " + madeUp)
	errKnown  = &port.SecretError{Code: port.SecretValueRefused, Detail: "", Granted: true}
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
	code   port.SecretCode
	took   time.Duration
}

func create(t *testing.T, test testCase) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if test.cancel != 0 {
		time.AfterFunc(test.cancel, cancel)
	}

	start := time.Now()
	options := port.SecretOptions{Browser: false}
	result, err := secrets.Create(ctx, test.run, 0, "", nil, options)
	took := time.Since(start)

	// A cancelled or late call still has to end inside the bubble.
	time.Sleep(time.Hour)

	failure, _ := errors.AsType[*port.SecretError](err)

	switch {
	case test.code == "" && (err != nil || string(result.Value.Reveal()) != madeUp):
		t.Fatalf("Create() = %v, %v", result, err)
	case test.code != "" && (failure == nil || failure.Code != test.code):
		t.Fatalf("Create() error = %v, want %s", err, test.code)
	case took != test.took:
		t.Errorf("Create() took %s, want %s", took, test.took)
	}

	out := fmt.Sprintf("%v %+v %#v %s %v", result, result, result, result.Value, err)
	if strings.Contains(out, madeUp) {
		t.Errorf("output holds the value: %s", out)
	}
}

//nolint:paralleltest // It reads the default logger, which is global.
func TestCreate(t *testing.T) {
	crash := func(context.Context) error { panic(madeUp) }
	fail := func(err error) provider { return func(context.Context) error { return err } }
	hang := func(context.Context) error {
		time.Sleep(time.Hour)

		return nil
	}
	known, internal := errKnown.Code, port.SecretInternal
	late, gone := port.SecretTimeout, port.SecretCancelled
	tests := map[string]testCase{
		"success":       {run: fail(nil), cancel: 0, code: "", took: 0},
		"error":         {run: fail(errKnown), cancel: 0, code: known, took: 0},
		"unknown error": {run: fail(errVendor), cancel: 0, code: internal, took: 0},
		"panic":         {run: crash, cancel: 0, code: internal, took: 0},
		"panic below":   {run: panicInGoroutine, cancel: 0, code: internal, took: 0},
		"hang":          {run: hang, cancel: 0, code: late, took: 15 * time.Minute},
		"cancel":        {run: wait, cancel: time.Second, code: gone, took: time.Second},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var logs bytes.Buffer

			previous := slog.Default()

			slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(previous) })

			synctest.Test(t, func(t *testing.T) { create(t, test) })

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

func TestCheckTimeLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := secrets.Check(t.Context(), provider(wait), "", port.NewSecretValue(nil))

		if err == nil || err.Error() != "timeout" || time.Since(start) != 2*time.Minute {
			t.Errorf("Check() error = %v after %s", err, time.Since(start))
		}
	})
}

// refresher is a made-up tool that renews as its function says.
type refresher func(context.Context) error

func (r refresher) Refresh(
	ctx context.Context, _ string, value port.SecretValue,
) (port.SecretResult, error) {
	return port.SecretResult{
		Value:   value,
		Account: port.SecretAccount{Name: "", Expires: time.Time{}},
		Expires: time.Time{}, AccessExpires: time.Time{},
	}, r(ctx)
}

func TestRefreshTimeLimit(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]refresher{
		"ends with its context": wait,
		"never ends": func(context.Context) error {
			time.Sleep(time.Hour)

			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				value := port.NewSecretValue([]byte(madeUp))

				result, err := secrets.Refresh(t.Context(), run, "", value)
				took := time.Since(start)

				// A late call still has to end inside the bubble.
				time.Sleep(time.Hour)

				if err == nil || err.Error() != "timeout" || took != 45*time.Second ||
					result.Value.Reveal() != nil {
					t.Errorf("Refresh() error = %v after %s", err, took)
				}
			})
		})
	}
}
