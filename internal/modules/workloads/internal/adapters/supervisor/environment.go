// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"slices"
	"strings"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/egress"
)

type containerEnvironment struct {
	certificate  string
	github       bool
	placeholders []string
}

func (settings containerEnvironment) apply(create *guestclient.ContainerCreate, profile string) {
	if profile == "" && !settings.github {
		return
	}

	create.CaCertificate = &settings.certificate

	var env []string
	if profile != "" {
		env = modelEnvironment(profile)

		addModelName(create)
	}

	if create.Env != nil {
		env = append(env, *create.Env...)
	}

	if settings.github {
		env = append(
			env,
			"CURL_CA_BUNDLE="+workloads.GuestCABundlePath,
			"SSL_CERT_FILE="+workloads.GuestCABundlePath,
			"GIT_SSL_CAINFO="+workloads.GuestCABundlePath,
		)
	}

	env = append(env, settings.placeholders...)

	if len(env) > 0 {
		create.Env = &env
	}
}

func addModelName(create *guestclient.ContainerCreate) {
	if create.Names == nil {
		create.Names = new([]string{egress.ModelName})
	} else if !slices.Contains(*create.Names, egress.ModelName) {
		create.Names = new(append(slices.Clone(*create.Names), egress.ModelName))
	}
}

func modelEnvironment(profile string) []string {
	provider, _, _ := strings.Cut(profile, ":")

	switch models.Provider(provider) {
	case models.ClaudeCode:
		return []string{
			"ANTHROPIC_BASE_URL=https://" + egress.ModelName,
			"CLAUDE_CODE_OAUTH_TOKEN=" + models.ModelPlaceholder,
			"NODE_EXTRA_CA_CERTS=" + workloads.GuestCACertificatePath,
		}
	case models.Codex:
		return []string{"CODEX_CA_CERTIFICATE=" + workloads.GuestCACertificatePath}
	case models.Agy:
		return []string{
			"CLOUD_CODE_URL=https://" + egress.ModelName,
			"USER_INFO_OVERRIDE_URL=https://" + egress.ModelName + "/oauth2/v2/userinfo",
			"AGY_CA_CERT=" + workloads.GuestCACertificatePath,
		}
	case models.AnthropicAPI, models.GeminiAPI, models.OpenAIAPI:
		return nil
	}

	return nil
}
