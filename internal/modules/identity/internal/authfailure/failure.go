// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package authfailure supplies diagnostics shared by af authentication commands.
package authfailure

import "go.tbhb.dev/afakt/internal/platform/cli"

type brokenSignInError struct {
	error

	command string
}

func (e *brokenSignInError) Unwrap() error { return e.error }
func (e *brokenSignInError) Hint() string  { return e.command }

// BrokenSignIn reports a damaged record without including anything from it.
func BrokenSignIn(program string) error {
	command := program + " auth login"

	return &brokenSignInError{cli.NewCodeError("broken-sign-in", "Run "+command+" again."), command}
}
