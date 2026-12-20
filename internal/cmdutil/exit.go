// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cmdutil shares output flags and exit handling between command trees.
package cmdutil

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/support/errs"
)

// FlagError reports invalid arguments or flags.
type FlagError struct{ Err error }

func (e *FlagError) Error() string { return e.Err.Error() }
func (e *FlagError) Unwrap() error { return e.Err }

// FlagErrorFunc adapts Cobra flag parsing failures for SetFlagErrorFunc.
func FlagErrorFunc(_ *cobra.Command, err error) error {
	return &FlagError{Err: err}
}

// SilentError marks a failure that the command has already reported.
type SilentError struct{ Err error }

func (e *SilentError) Error() string { return e.Err.Error() }
func (e *SilentError) Unwrap() error { return e.Err }

// CancelError reports a user interruption.
type CancelError struct{}

func (*CancelError) Error() string { return "interrupted" }

// NoResultsError reports a query that required a match.
type NoResultsError struct{}

func (*NoResultsError) Error() string { return "no results" }

// ExitError passes through a child's status only when command help documents it.
type ExitError struct{ ExitCode int }

func (e *ExitError) Error() string { return fmt.Sprintf("child exited with status %d", e.ExitCode) }

func (e *ExitError) status() int {
	if e.ExitCode < 0 {
		return 1
	}

	return e.ExitCode
}

// Exit returns the process status and reports each unsilenced failure once.
func Exit(err error, stderr io.Writer, mode OutputMode) int {
	if err == nil {
		return 0
	}

	exitCode, code := classify(err)
	if _, silent := errors.AsType[*SilentError](err); exitCode != 0 && !silent {
		message := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(err.Error())
		if mode.Format == ModeJSON {
			writeErr := json.NewEncoder(stderr).Encode(map[string]string{
				"schema_version": "v1",
				"code":           code,
				"message":        message,
			})
			if writeErr != nil {
				// A failed diagnostic must preserve the original status.
				return exitCode
			}
		} else {
			_, _ = fmt.Fprintf(stderr, "error: %s: %s\n", code, message)
		}
	}

	return exitCode
}

const (
	exitInterrupted = 2
	exitRefused     = 3
	exitCredentials = 4
	exitChanged     = 75
)

func classify(err error) (int, string) {
	if child, ok := errors.AsType[*ExitError](err); ok {
		return child.status(), "child-exit"
	}

	if _, ok := errors.AsType[*FlagError](err); ok {
		return 1, "usage"
	}

	if _, ok := errors.AsType[*CancelError](err); ok || errors.Is(err, context.Canceled) {
		return exitInterrupted, "interrupted"
	}

	if _, ok := errors.AsType[*NoResultsError](err); ok {
		return 1, "no-results"
	}

	switch {
	case errors.Is(err, errs.ErrWriteRefused):
		return exitRefused, "write-refused"
	case errors.Is(err, errs.ErrMissingCredentials):
		return exitCredentials, "missing-credentials"
	case errors.Is(err, errs.ErrTargetChanged):
		return exitChanged, "target-changed"
	default:
		return 1, "failure"
	}
}
