// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"
	"strings"
	"unicode"

	sdk "go.tbhb.dev/afakt/sdk/go"
)

// ServerError gives the failure of a request to the server a code that stays the same,
// such as secret-exists for the server's SecretExists. An interrupt stays as it is.
func ServerError(err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case interrupted(err):
		return err
	case answered && refused.Problem.Code != "":
		return NewCodeError(serverCode(refused.Problem.Code), serverText(refused))
	case answered:
		return NewCodeError(codeAnswer, refused.Error())
	case errors.Is(err, sdk.ErrUnreachable):
		return NewCodeError("server-unreachable", err.Error())
	case errors.Is(err, sdk.ErrUnknownResult):
		return NewCodeError("unknown-result", err.Error())
	default:
		return err
	}
}

// AnswerError reports an answer that succeeded and still lacks what it should have.
func AnswerError() error {
	return NewCodeError(codeAnswer, "The afakt server gave an answer that this afakt can't read.")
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
