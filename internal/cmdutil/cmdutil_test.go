// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/errs"
)

var errMulti = errors.New("bad\r\ninput\nagain")

var errFlag = errors.New("bad flag")

func TestExit(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		err      error
		exitCode int
		line     string
	}{
		{nil, 0, ""},
		{errMulti, 1, "error: failure: bad input again\n"},
		{&cmdutil.FlagError{Err: errFlag}, 1, "error: usage: bad flag\n"},
		{&cmdutil.CancelError{}, 2, "error: interrupted: interrupted\n"},
		{context.Canceled, 2, "error: interrupted: context canceled\n"},
		{errs.ErrWriteRefused, 3, "error: write-refused: content write refused\n"},
		{fmt.Errorf("read: %w", errs.ErrMissingCredentials), 4, "error: missing-credentials: read: missing credentials\n"},
		{errs.ErrTargetChanged, 75, "error: target-changed: target changed\n"},
		{&cmdutil.NoResultsError{}, 1, "error: no-results: no results\n"},
		{&cmdutil.ExitError{ExitCode: 42}, 42, "error: child-exit: child exited with status 42\n"},
		{&cmdutil.SilentError{Err: errs.ErrTargetChanged}, 75, ""},
	} {
		var stderr strings.Builder

		got := cmdutil.Exit(testCase.err, &stderr)
		if got != testCase.exitCode || stderr.String() != testCase.line {
			t.Errorf("Exit(%+v) returned %d, %q", testCase, got, stderr.String())
		}
	}
}

const outputKey = "AFAKT_OUTPUT"

func TestOutputFlags(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		flags string
		env   map[string]string
		tty   bool
		want  string
	}{
		{"", nil, true, cmdutil.ModeHuman},
		{"", nil, false, cmdutil.ModePlain},
		{"", map[string]string{"AI_AGENT": "1"}, true, cmdutil.ModeJSON},
		{"", map[string]string{"CLAUDECODE": "1"}, false, cmdutil.ModeJSON},
		{"", map[string]string{outputKey: cmdutil.ModePlain, "AI_AGENT": "1"}, true, cmdutil.ModePlain},
		{"--json", map[string]string{outputKey: cmdutil.ModeHuman}, true, cmdutil.ModeJSON},
		{"--plain", nil, true, cmdutil.ModePlain},
		{"--format=human", nil, false, cmdutil.ModeHuman},
		{"--format=json", nil, true, cmdutil.ModeJSON},
		{"--format=plain", nil, true, cmdutil.ModePlain},
		{"--format=", nil, true, ""},
		{"--format=bad", nil, true, ""},
		{"--plain --json", nil, true, ""},
		{"--json --format=plain", nil, true, ""},
		{"", map[string]string{outputKey: "bad"}, true, ""},
	} {
		root := new(cobra.Command)
		opts := cmdutil.RegisterOutputFlags(root)

		err := root.ParseFlags(strings.Fields(testCase.flags))
		if err != nil {
			t.Fatal(err)
		}

		got, err := opts.Mode(testCase.env, testCase.tty)

		_, usage := errors.AsType[*cmdutil.FlagError](err)
		if got != testCase.want || (testCase.want == "" && !usage) ||
			(testCase.want != "" && err != nil) {
			t.Errorf("Mode(%+v) = %q, %v", testCase, got, err)
		}
	}
}

func TestWriteJSON(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	err := cmdutil.WriteJSON(&out, "v1", map[string]any{"count": 2})
	if err != nil {
		t.Fatal(err)
	}

	if out.String() != `{"count":2,"schema_version":"v1"}`+"\n" {
		t.Errorf("unexpected output %q", out.String())
	}
}
