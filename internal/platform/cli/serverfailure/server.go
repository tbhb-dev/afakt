// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package serverfailure turns a failed request to the afakt server into a command's
// failure, says when another version of the server explains it, and when to send a
// read that got no answer again.
package serverfailure

import (
	"errors"
	"strings"
	"unicode"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

// ServerError gives the failure of a request to the server a code that stays the same,
// such as secret-exists for the server's SecretExists. An interrupt stays as it is. A
// failure that another version of the server can explain is marked for [ExplainVersion].
func ServerError(err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case cli.Interrupted(err):
		return err
	case answered && refused.Problem.Code != "":
		code, text := serverCode(refused.Problem.Code), serverText(refused)
		if fromAnotherVersion(code) {
			return doubted(code, text, false)
		}

		return cli.NewCodeError(code, text)
	case answered:
		return doubted(codeAnswer, refused.Error(), true)
	case errors.Is(err, sdk.ErrUnreachable):
		return cli.NewCodeError("server-unreachable", err.Error())
	case errors.Is(err, sdk.ErrUnknownResult):
		return cli.NewCodeError("unknown-result", err.Error())
	case Unreadable(err):
		// A decoder's text can quote the answer.
		return AnswerError()
	default:
		return err
	}
}

// AnswerError reports an answer that succeeded and still lacks what it should have.
func AnswerError() error {
	return doubted(codeAnswer, "The afakt server gave an answer that this afakt can't read.", true)
}

// fromAnotherVersion says whether an older server gives code for a route, a field or a
// value that it doesn't know.
func fromAnotherVersion(code string) bool {
	switch code {
	case "invalid-request", "not-found", "method-not-allowed", "unknown-provider", "unknown-type":
		return true
	default:
		return false
	}
}

const codeAnswer = "server-answer"

// serverCode writes a code of the server, such as IDPrefixMismatch, as a code of the
// command line, such as id-prefix-mismatch.
func serverCode(code string) string {
	var out strings.Builder

	runes := []rune(code)

	for i, char := range runes {
		starts := i > 0 && unicode.IsUpper(char) && (!unicode.IsUpper(runes[i-1]) ||
			i+1 < len(runes) && unicode.IsLower(runes[i+1]))
		if starts {
			out.WriteByte('-')
		}

		out.WriteRune(unicode.ToLower(char))
	}

	return out.String()
}

// serverText is the server's text about a refusal, with what it says about single fields.
func serverText(refused *sdk.Error) string {
	var text strings.Builder

	text.WriteString(refused.Problem.Detail)

	if fields := refused.Problem.Errors; fields != nil {
		for _, field := range *fields {
			text.WriteString(" (" + field.Field + ": " + field.Detail + ")")
		}
	}

	// The server's text must not control a terminal.
	return strings.Join(strings.FieldsFunc(text.String(), unicode.IsControl), " ")
}
