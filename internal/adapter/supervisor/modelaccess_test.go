// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor_test

import (
	"slices"
	"strings"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
)

// The container gets the one name, the certificate, and exactly these variables in
// front of the workload's own. No other one may change how the harness runs.
func TestAllowModel(t *testing.T) {
	t.Parallel()

	const (
		wantClaude = "ANTHROPIC_BASE_URL=https://llm.afakt.internal " +
			"CLAUDE_CODE_OAUTH_TOKEN=placeholder NODE_EXTRA_CA_CERTS=/.afakt/ca/afakt.pem"
		wantCodex = "CODEX_CA_CERTIFICATE=/.afakt/ca/afakt.pem"
		wantAgy   = "CLOUD_CODE_URL=https://llm.afakt.internal " +
			"USER_INFO_OVERRIDE_URL=https://llm.afakt.internal/oauth2/v2/userinfo " +
			"AGY_CA_CERT=/.afakt/ca/afakt.pem"
	)

	// The API providers have no program in a workload, so they get no variables.
	wants := map[llmprofile.Provider]string{
		llmprofile.ClaudeCode:   wantClaude,
		llmprofile.Codex:        wantCodex,
		llmprofile.Agy:          wantAgy,
		llmprofile.AnthropicAPI: "",
		llmprofile.GeminiAPI:    "",
		llmprofile.OpenAIAPI:    "",
	}

	for _, provider := range llmprofile.Providers() {
		want := strings.Fields(wants[provider])

		var params guestv1.ContainerCreateParams

		supervisor.AllowModel(&params, provider, []byte("certificate"))

		if !slices.Equal(*params.Env, want) || *params.CaCertificate != "certificate" ||
			!slices.Equal(*params.Names, []string{"llm.afakt.internal"}) {
			t.Errorf("%s: got %q, %q and %q",
				provider, *params.Env, *params.CaCertificate, *params.Names)
		}

		params.Env = &[]string{"A=b"}

		supervisor.AllowModel(&params, provider, nil)

		if !slices.Equal(*params.Env, append(want, "A=b")) {
			t.Errorf("%s: got %q", provider, *params.Env)
		}
	}
}
