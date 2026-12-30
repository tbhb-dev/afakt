// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"maps"
	"slices"
)

// Type names a kind of secret.
type Type string

// Secret types.
const (
	ClaudeCodeOAuthToken Type = "claude-code-oauth-token" //nolint:gosec // A type's name.
	CodexLogin           Type = "codex-login"
	AgyLogin             Type = "agy-login"
	AnthropicAPIKey      Type = "anthropic-api-key" //nolint:gosec // A type's name.
	OpenAIAPIKey         Type = "openai-api-key"    //nolint:gosec // A type's name.
	GeminiAPIKey         Type = "gemini-api-key"    //nolint:gosec // A type's name.
	GitHubPackagesToken  Type = "github-packages-token"
	GitHubWebhookSecret  Type = "github-webhook-secret" //nolint:gosec // The name of a type, not a credential.
	SSHKey               Type = "ssh-key"
	GitHubApp            Type = "github-app"
)

// Field returns the field of the data that a user of the type gets, or "" for an unknown type.
func (t Type) Field() string {
	switch t {
	case ClaudeCodeOAuthToken, GitHubPackagesToken:
		return "token"
	case CodexLogin:
		return "auth"
	case AgyLogin:
		return "signIn"
	case AnthropicAPIKey, OpenAIAPIKey, GeminiAPIKey:
		return "apiKey"
	case GitHubWebhookSecret:
		return "secret"
	case SSHKey, GitHubApp:
		return "privateKey"
	}

	return ""
}

// The lint test fails when a type is missing here.
var gatewayTypes = map[Type]bool{ //nolint:gochecknoglobals // The table of types.
	AgyLogin: true, AnthropicAPIKey: true, ClaudeCodeOAuthToken: true, CodexLogin: true,
	GeminiAPIKey: true, GitHubApp: false, GitHubPackagesToken: false,
	GitHubWebhookSecret: false, OpenAIAPIKey: true, SSHKey: false,
}

// Types returns every secret type in lexical order.
func Types() []Type { return slices.Sorted(maps.Keys(gatewayTypes)) }

// NeedsCheck reports whether a new secret of this type requires a successful check.
func (t Type) NeedsCheck() bool { return t == GitHubPackagesToken || t == CodexLogin }

// ForGateway reports whether the LLM gateway may use a secret of the type.
func (t Type) ForGateway() bool { return gatewayTypes[t] }
