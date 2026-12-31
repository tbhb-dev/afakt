// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestCredentialTokenMasks(t *testing.T) {
	t.Parallel()

	const value = "fixture-token-value"

	token := workloads.NewCredentialToken(value)
	list := []workloads.Credential{{
		Name: "forge", Kind: workloads.GitHubTokenKind, Token: token, Placeholder: nil,
	}}

	var logged strings.Builder

	logger := slog.New(slog.NewJSONHandler(&logged, nil))
	logger.InfoContext(t.Context(), "resolved", "token", token, "credentials", list)

	for _, text := range []string{
		fmt.Sprintf("%v %+v %#v %s %q %d %x", token, token, token, token, token, token, token),
		fmt.Sprintf("%+v %#v", list, list),
		logged.String(),
	} {
		if strings.Contains(text, value) || !strings.Contains(text, "[secret]") {
			t.Error("a credential was not masked")
		}
	}

	if token.Reveal() != value {
		t.Error("the credential has the wrong value")
	}

	var zero workloads.CredentialToken
	if zero.Reveal() != "" {
		t.Error("a zero credential token should reveal empty")
	}
}
