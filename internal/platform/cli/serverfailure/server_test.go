// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverfailure_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
)

func refusal(code string, fields ...common.FieldError) error {
	refused := new(sdk.Error)
	refused.Status, refused.Problem.Code = 409, code
	refused.Problem.Detail = "another\x1bsecret has this name"

	if len(fields) > 0 {
		refused.Problem.Errors = &fields
	}

	return refused
}

func TestServerError(t *testing.T) {
	t.Parallel()

	name := common.FieldError{Field: "name", Detail: "taken"}

	for want, err := range map[string]error{
		"1 error: secret-exists: another secret has this name":      refusal("SecretExists"),
		"1 error: id-prefix-mismatch: another secret has this name": refusal("IDPrefixMismatch"),
		"1 error: llm-profile-gone: another secret has this name (name: taken)": refusal(
			"LLMProfileGone", name,
		),
		"1 error: server-answer: the afakt server gave an answer with status 409 " +
			"that this client can't read": refusal(""),
		"1 error: server-unreachable: no afakt server takes the connection": sdk.ErrUnreachable,
		"1 error: unknown-result: the answer was lost, so the server may have done what " +
			"the request asks": sdk.ErrUnknownResult,
		"2 error: interrupted: the answer was lost, so the server may have done what the " +
			"request asks: context canceled": fmt.Errorf(
			"%w: %w", sdk.ErrUnknownResult, context.Canceled,
		),
		"1 error: failure: unexpected EOF": io.ErrUnexpectedEOF,
		"1 error: server-answer: The afakt server gave an answer that this afakt can't read.": serverfailure.AnswerError(),
		"0 ": nil,
	} {
		var stderr strings.Builder

		mode := cli.OutputMode{Format: "", Agent: false}

		status := cli.Exit(serverfailure.ServerError(err), &stderr, mode)
		if got := fmt.Sprint(status, " ", strings.TrimSuffix(stderr.String(), "\n")); got != want {
			t.Errorf("%v: got %q, want %q", err, got, want)
		}
	}

	if !errors.Is(serverfailure.ServerError(context.Canceled), context.Canceled) {
		t.Error("an interrupt became something else")
	}
}
