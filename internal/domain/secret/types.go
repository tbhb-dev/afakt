// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret

import (
	"maps"
	"slices"
)

// Type names a kind of secret, and the provider that creates it.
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

// TypeInfo is what holds for every secret of a type.
type TypeInfo struct {
	Expiry       Expiry // Without a date from the vendor or a person.
	ChangesInUse bool
	HasAccount   bool
	LLMProvider  string // Empty for a type that no model request uses.
}

var types = map[Type]TypeInfo{ //nolint:gochecknoglobals // The table of types.
	ClaudeCodeOAuthToken: {ExpiryEstimated, false, false, "claude-code"},
	CodexLogin:           {ExpiryUnknown, true, true, "codex"},
	AgyLogin:             {ExpiryUnknown, true, true, "agy"},
	AnthropicAPIKey:      {ExpiryUnknown, false, false, "anthropic-api"},
	OpenAIAPIKey:         {ExpiryUnknown, false, false, "openai-api"},
	GeminiAPIKey:         {ExpiryUnknown, false, false, "gemini-api"},
	GitHubAppKey:         {ExpiryNone, false, true, ""},
}

// Types returns every secret type in lexical order.
func Types() []Type { return slices.Sorted(maps.Keys(types)) }

// Info looks the type up in the table.
func (t Type) Info() (TypeInfo, bool) {
	info, known := types[t]

	return info, known
}
