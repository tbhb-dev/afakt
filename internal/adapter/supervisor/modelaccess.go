// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"slices"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
	"go.tbhb.dev/afakt/internal/domain/port"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// AllowModel lets the programs of a new container use the model proxy that has
// this CA certificate. The main process and each command of exec get the
// variables. Those that params has already come later, so they win.
func AllowModel(
	params *guestv1.ContainerCreateParams, provider llmprofile.Provider, certificate []byte,
) {
	env := []string{}

	switch provider {
	case llmprofile.ClaudeCode:
		env = []string{
			"ANTHROPIC_BASE_URL=https://" + network.ModelName,
			// Claude Code needs one to start. The gateway puts the real one there.
			"CLAUDE_CODE_OAUTH_TOKEN=" + port.ModelPlaceholder,
			"NODE_EXTRA_CA_CERTS=" + shared.CACertificatePath,
		}
	case llmprofile.Codex:
		// Codex reads its base URLs and inert auth file from the agents' image.
		env = []string{"CODEX_CA_CERTIFICATE=" + shared.CACertificatePath}
	case llmprofile.Agy:
		env = []string{
			"CLOUD_CODE_URL=https://" + network.ModelName,
			"USER_INFO_OVERRIDE_URL=https://" + network.ModelName + "/oauth2/v2/userinfo",
			"AGY_CA_CERT=" + shared.CACertificatePath,
		}
	case llmprofile.AnthropicAPI, llmprofile.GeminiAPI, llmprofile.OpenAIAPI:
		// --llm-profile refuses these, so no program's variables fit them.
	}

	if params.Env != nil {
		env = slices.Concat(env, *params.Env)
	}

	params.Env = &env
	params.Names = &[]string{network.ModelName}
	params.CaCertificate = new(string(certificate))
}
