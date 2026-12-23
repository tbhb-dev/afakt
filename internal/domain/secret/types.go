// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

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
	GitHubAppKey         Type = "github-app-key"
)

// Types returns every secret type in lexical order.
func Types() []Type {
	return []Type{
		AgyLogin, AnthropicAPIKey, ClaudeCodeOAuthToken, CodexLogin,
		GeminiAPIKey, GitHubAppKey, OpenAIAPIKey,
	}
}
