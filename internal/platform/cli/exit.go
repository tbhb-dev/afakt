// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package cli shares output flags and exit handling between command trees.
package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/errs"
)

var _ error = (*pflag.InvalidValueError)(nil) // Tells errortype how pflag uses it.

// The static parts of usage errors that say more.
var (
	errUnknownCommand = errors.New("unknown command")
	errFlagValue      = errors.New("invalid value")
)

// FlagError reports invalid arguments or flags.
type FlagError struct {
	Err  error
	hint string
}

func (e *FlagError) Error() string { return e.Err.Error() }
func (e *FlagError) Unwrap() error { return e.Err }

// Hint points callers to the available flags and arguments.
func (e *FlagError) Hint() string { return e.hint }

// WrapArgs reports Cobra positional argument failures as usage errors.
func WrapArgs(validate cobra.PositionalArgs) cobra.PositionalArgs {
	return func(cmd *cobra.Command, args []string) error {
		err := validate(cmd, args)
		if err != nil {
			return FlagErrorFunc(cmd, err)
		}

		return nil
	}
}

// CommandGroupArgs refuses each argument of a command group, which can only be a
// command that the group doesn't have, and names the ones that it has. It doesn't repeat
// the argument, which can be a pasted token. The group needs a RunE, because Cobra
// checks no arguments of a command without one.
func CommandGroupArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	var names []string

	for _, child := range cmd.Commands() {
		if child.IsAvailableCommand() {
			names = append(names, child.Name())
		}
	}

	return fmt.Errorf("%w for %q, which has these commands: %s",
		errUnknownCommand, cmd.CommandPath(), strings.Join(names, ", "))
}

// FlagErrorFunc adapts Cobra flag parsing failures for SetFlagErrorFunc.
func FlagErrorFunc(cmd *cobra.Command, err error) error {
	return &FlagError{Err: withoutValue(err), hint: cmd.CommandPath() + " --help"}
}

// withoutValue replaces pflag's error about the value of a flag, which repeats the
// value, and so does its cause. A value can be a token that someone pasted. A flag that
// has more to say returns a coded error, whose message never has a value.
func withoutValue(err error) error {
	invalid, ok := errors.AsType[*pflag.InvalidValueError](err)
	if !ok {
		return err
	}

	if coded, ok := errors.AsType[*errs.CodeError](invalid.Unwrap()); ok {
		return coded
	}

	flag := invalid.GetFlag()

	// A flag from [pflag.FlagSet.TextVar] has no name for its type, so its help text
	// says what it takes.
	takes := "the type " + flag.Value.Type()
	if flag.Value.Type() == "" {
		takes = flag.Usage
	}

	return fmt.Errorf("%w for --%s, which takes %s", errFlagValue, flag.Name, takes)
}

// SilentError marks a failure that the command has already reported.
type SilentError struct{ Err error }

func (e *SilentError) Error() string { return e.Err.Error() }
func (e *SilentError) Unwrap() error { return e.Err }

// CancelError reports a user interruption.
type CancelError struct{}

func (*CancelError) Error() string { return "interrupted" }

// ToolError marks a failure of afakt itself in a command that otherwise passes a
// child's status through.
type ToolError struct{ Err error }

func (e *ToolError) Error() string { return e.Err.Error() }
func (e *ToolError) Unwrap() error { return e.Err }

// NewCodeError returns a failure that [Exit] reports under code, with status 1.
// The message must never have a value, such as a credential, or text from a
// vendor.
func NewCodeError(code, message string) error {
	return &errs.CodeError{Code: code, Message: message}
}

// ErrorCode returns the code of the coded error that err holds. [Exit] never
// writes the text around such an error, so that text needs no redaction.
func ErrorCode(err error) (string, bool) {
	coded, ok := errors.AsType[*errs.CodeError](err)
	if !ok {
		return "", false
	}

	return coded.Code, true
}

// NoResultsError reports a query that required a match.
type NoResultsError struct{}

func (*NoResultsError) Error() string { return "no results" }

// FindingsError reports a completed check that found errors.
type FindingsError struct{}

func (*FindingsError) Error() string { return "the check found errors" }

// UpdateAvailableError reports a completed check that found a newer release.
// An update isn't a failure, so Exit writes nothing to standard error.
type UpdateAvailableError struct{}

func (*UpdateAvailableError) Error() string { return "update available" }

// ExitError passes through a child's status only when command help documents it.
type ExitError struct{ ExitCode int }

func (e *ExitError) Error() string { return fmt.Sprintf("child exited with status %d", e.ExitCode) }

// ChildExit preserves a child's status and reports why it ended when known.
func ChildExit(status int, why error) error {
	child := &ExitError{ExitCode: status}
	if why == nil {
		return &SilentError{Err: child}
	}

	return fmt.Errorf("%w: %w", child, why)
}

func (e *ExitError) classify(err error) (int, string) {
	status := e.ExitCode
	if status < 0 {
		status = 1
	}

	if code, ok := ErrorCode(err); ok {
		return status, validCode(code)
	}

	return status, "child-exit"
}

//nolint:tagliatelle // The CLI error schema requires snake_case fields.
type diagnostic struct {
	Code          string `json:"code"`
	ExitCode      int    `json:"exit_code"`
	Hint          string `json:"hint"`
	Message       string `json:"message"`
	SchemaVersion string `json:"schema_version"`
}

type hintedError interface {
	error
	Hint() string
}

// Hint is the command that goes on from err, or "" if it names none.
func Hint(err error) string {
	if e, ok := errors.AsType[hintedError](err); ok {
		return e.Hint()
	}

	return ""
}

// Exit returns the process status and reports each unsilenced failure once.
func Exit(err error, stderr io.Writer, mode OutputMode) int {
	if err == nil {
		return 0
	}

	if _, ok := errors.AsType[*UpdateAvailableError](err); ok {
		return exitUpdate
	}

	if read, ok := errors.AsType[*ModeError](err); ok {
		mode = read.Mode
	}

	exitCode, code := classify(err)
	if _, ok := errors.AsType[*FindingsError](err); ok {
		code = "findings"
	}

	if _, ok := errors.AsType[*ToolError](err); ok {
		exitCode = exitTool
	}

	if _, silent := errors.AsType[*SilentError](err); exitCode != 0 && !silent {
		message := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ").Replace(messageOf(err))
		if mode.Format == ModeJSON {
			//nolint:errchkjson // A failed diagnostic must preserve the original exit status.
			_ = json.NewEncoder(stderr).Encode(diagnostic{
				Code:          code,
				ExitCode:      exitCode,
				Hint:          Hint(err),
				Message:       message,
				SchemaVersion: "v1",
			})
		} else {
			_, _ = io.WriteString(stderr, diagnosticText(TerminalWidth(stderr), code, message))
		}
	}

	return exitCode
}

func diagnosticText(width int, code, message string) string {
	const indent = "  "

	label := "error: " + code + ":"
	message = plainMessage(message)

	if width <= len(indent)+utf8.UTFMax || len(label)+1+len(message) <= width {
		return label + " " + message + "\n"
	}

	var out strings.Builder

	out.WriteString(label + "\n")

	width -= len(indent)
	for len(message) > width {
		end := messageEnd(message, width)
		out.WriteString(indent + message[:end] + "\n")
		message = strings.TrimLeft(message[end:], " ")
	}

	out.WriteString(indent + message + "\n")

	return out.String()
}

func messageEnd(message string, width int) int {
	if end := strings.LastIndexByte(message[:width+1], ' '); end > 0 {
		return end
	}

	for !utf8.RuneStart(message[width]) {
		width--
	}

	return width
}

// messageOf is what Exit says about err. The text around a coded error can have
// anything in it, so none of it is written.
func messageOf(err error) string {
	coded, ok := errors.AsType[*errs.CodeError](err)

	switch {
	case !ok:
		return err.Error()
	case Interrupted(err):
		return new(CancelError).Error()
	default:
		return coded.Message
	}
}

func plainMessage(message string) string {
	var out strings.Builder

	for _, char := range message {
		switch {
		case char < 0x20 || char == 0x7f:
			fmt.Fprintf(&out, "\\x%02x", char)
		case char >= 0x80 && char <= 0x9f:
			fmt.Fprintf(&out, "\\u%04x", char)
		default:
			out.WriteRune(char)
		}
	}

	return out.String()
}

const (
	exitInterrupted = 2
	exitRefused     = 3
	exitCredentials = 4
	exitChanged     = 75
	exitUpdate      = 100
	exitTool        = 125
)

const codeFailure = "failure"

// codePattern is the form of a code in errors-and-exit-codes-006.
var codePattern = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

func classify(err error) (int, string) {
	if child, ok := errors.AsType[*ExitError](err); ok {
		return child.classify(err)
	}

	if _, ok := errors.AsType[*FlagError](err); ok {
		return 1, "usage"
	}

	if Interrupted(err) {
		return exitInterrupted, "interrupted"
	}

	if code, ok := ErrorCode(err); ok {
		return 1, validCode(code)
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
		return 1, codeFailure
	}
}

func validCode(code string) string {
	if !codePattern.MatchString(code) {
		return codeFailure
	}

	return code
}

// Interrupted says whether err is from an interrupt by the person.
func Interrupted(err error) bool {
	_, ok := errors.AsType[*CancelError](err)

	return ok || errors.Is(err, context.Canceled)
}
