// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

// Code names why a call of a provider failed.
type Code string

// The codes that a command shows.
const (
	ValueInvalid Code = "value-invalid"
	ValueRefused Code = "value-refused"
	CheckFailed  Code = "check-failed"
	ToolMissing  Code = "tool-missing"
	ToolUntested Code = "tool-untested"
	ToolFailed   Code = "tool-failed"
	Timeout      Code = "timeout"
	Cancelled    Code = "cancelled"
	Internal     Code = "internal-error"
)

// SignInUnusable means that a vendor's tool saved a new sign-in that afakt can't use, so
// the saved one has probably ended. No command shows it: the server logs it.
const SignInUnusable Code = "sign-in-unusable"

// Error is the only error of a call of a provider.
type Error struct {
	Code Code
	// Detail is in afakt's own words. It never holds a value, or text from a
	// vendor or its tool.
	Detail string
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return string(e.Code)
	}

	return string(e.Code) + ": " + e.Detail
}
