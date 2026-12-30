// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"errors"
	"fmt"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/faults"
	"go.tbhb.dev/afakt/internal/platform/errs"
)

var errRefused = errors.New("connection refused")

// A declared failure mode has the name of its page, and a second declaration of it is the same failure mode.
func TestNewFailureMode(t *testing.T) {
	t.Parallel()

	for want, fault := range map[string]faults.FailureMode{
		"cached-image-damaged":       cachedImageDamaged(),
		"image-download-slow":        imageDownloadSlow(),
		"image-registry-unreachable": imageRegistryUnreachable(),
	} {
		if got := fault.String(); got != want || fault != faults.NewFailureMode(want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestWrap(t *testing.T) {
	t.Parallel()

	for subject, message := range map[string]string{
		"ghcr.io": "ghcr.io: connection refused",
		"":        "connection refused",
	} {
		err := faults.Wrap(imageRegistryUnreachable(), subject, errRefused)
		err = fmt.Errorf("fetch: %w", err)

		if want := "fetch: image-registry-unreachable: " + message; err.Error() != want {
			t.Errorf("got %q, want %q", err, want)
		}

		if fault, ok := faults.Of(err); !ok || fault != imageRegistryUnreachable() {
			t.Errorf("Of(%q) returned %q, %t", err, fault, ok)
		}

		coded, ok := errors.AsType[*errs.CodeError](err)
		if !ok || *coded != (errs.CodeError{Code: "image-registry-unreachable", Message: message}) {
			t.Errorf("%q has the coded error %+v", err, coded)
		}

		if !errors.Is(err, errRefused) {
			t.Errorf("%q lost its cause", err)
		}
	}
}

func TestUnnamed(t *testing.T) {
	t.Parallel()

	err := faults.Wrap(imageDownloadSlow(), "ghcr.io", nil)
	if err != nil {
		t.Errorf("Wrap without an error returned %v", err)
	}

	unnamed := faults.Wrap(faults.FailureMode{}, "ghcr.io", errRefused)
	if !errors.Is(unnamed, errRefused) || unnamed.Error() != errRefused.Error() {
		t.Errorf("Wrap without a failure mode returned %v", unnamed)
	}

	for _, err := range []error{nil, unnamed} {
		if fault, ok := faults.Of(err); ok || fault != (faults.FailureMode{}) {
			t.Errorf("Of(%v) returned %q, %t", err, fault, ok)
		}
	}
}

func TestNamed(t *testing.T) {
	t.Parallel()

	wrapped := fmt.Errorf(
		"fetch: %w",
		faults.Wrap(imageRegistryUnreachable(), "ghcr.io", errRefused),
	)
	fault, subject, cause := faults.Named(wrapped)

	if fault != imageRegistryUnreachable() || subject != "ghcr.io" ||
		!errors.Is(cause, errRefused) {
		t.Errorf("Named(%q) returned %q, %q, %v", wrapped, fault, subject, cause)
	}

	for _, err := range []error{nil, errRefused} {
		fault, subject, cause = faults.Named(err)
		if fault != (faults.FailureMode{}) || subject != "" || cause != nil {
			t.Errorf("Named(%v) returned %q, %q, %v", err, fault, subject, cause)
		}
	}
}

func TestSeveral(t *testing.T) {
	t.Parallel()

	const named = "image-registry-unreachable: ghcr.io: connection refused"

	refused := faults.Wrap(imageRegistryUnreachable(), "ghcr.io", errRefused)
	slow := faults.Wrap(imageDownloadSlow(), "ghcr.io", errRefused)
	coded := &errs.CodeError{Code: "server-unreachable", Message: "no answer"}
	recoded := faults.Wrap(imageRegistryUnreachable(), "ghcr.io", coded)

	for _, item := range []struct {
		err  error
		want string
	}{
		{faults.Wrap(imageDownloadSlow(), "vm", refused), named},
		{errors.Join(refused, slow), named + "\nimage-download-slow: ghcr.io: connection refused"},
		{recoded, "image-registry-unreachable: ghcr.io: no answer"},
	} {
		fault, ok := faults.Of(item.err)
		if !ok || fault != imageRegistryUnreachable() || item.err.Error() != item.want {
			t.Errorf("got %q with the failure mode %q, want %q", item.err, fault, item.want)
		}
	}
}
