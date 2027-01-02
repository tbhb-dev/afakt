// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"errors"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

var errWrapped = errors.New("the reason")

// An error that only marks another says what that one says.
func TestMarkedErrorText(t *testing.T) {
	t.Parallel()

	var mode cli.OutputMode

	for _, err := range []error{
		&cli.SilentError{Err: errWrapped},
		&cli.ToolError{Err: errWrapped},
		&cli.ModeError{Err: errWrapped, Mode: mode},
	} {
		if err.Error() != errWrapped.Error() || !errors.Is(err, errWrapped) {
			t.Errorf("%T: got %q", err, err.Error())
		}
	}
}

func TestExitFindings(t *testing.T) {
	t.Parallel()

	var mode cli.OutputMode

	checkDiagnostic(
		t, &cli.FindingsError{}, mode, 1, "error: findings: the check found errors\n",
	)
}

func TestPlural(t *testing.T) {
	t.Parallel()

	for count, want := range map[int]string{0: "files", 1: "file", 2: "files"} {
		if got := cli.Plural(count, "file"); got != want {
			t.Errorf("Plural(%d) = %q; want %q", count, got, want)
		}
	}
}
