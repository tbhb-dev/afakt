// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"encoding/json/v2"
	"errors"
	"maps"
	"math"
	"slices"
	"unicode/utf8"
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
	SSHKey               Type = "ssh-key"
	GitHubApp            Type = "github-app"
	GitHubToken          Type = "github-token"
)

// Field returns the field of the data that a user of the type gets, or "" for an unknown type.
func (t Type) Field() string {
	switch t {
	case ClaudeCodeOAuthToken, GitHubPackagesToken, GitHubToken:
		return "token"
	case CodexLogin:
		return "auth"
	case AgyLogin:
		return "signIn"
	case AnthropicAPIKey, OpenAIAPIKey, GeminiAPIKey:
		return "apiKey"
	case SSHKey, GitHubApp:
		return "privateKey"
	}

	return ""
}

// The lint test fails when a type is missing here.
var gatewayTypes = map[Type]bool{ //nolint:gochecknoglobals // The table of types.
	AgyLogin: true, AnthropicAPIKey: true, ClaudeCodeOAuthToken: true, CodexLogin: true,
	GeminiAPIKey: true, GitHubApp: false, GitHubPackagesToken: false, GitHubToken: false,
	OpenAIAPIKey: true, SSHKey: false,
}

// Types returns every secret type in lexical order.
func Types() []Type { return slices.Sorted(maps.Keys(gatewayTypes)) }

// NeedsCheck reports whether a new secret of this type requires a successful check.
func (t Type) NeedsCheck() bool {
	return t == GitHubPackagesToken || t == GitHubToken || t == CodexLogin || t == SSHKey
}

// Hosts returns the only hosts that may get the value of a secret of a type that fixes
// them, and nil for any other type.
func (t Type) Hosts() []string {
	if t == GitHubToken {
		return []string{"api.github.com", "github.com"}
	}

	return nil
}

// ForGateway reports whether the LLM gateway may use a secret of the type.
func (t Type) ForGateway() bool { return gatewayTypes[t] }

var errSchema = errors.New("unreadable schema of a secret type")

// Schema says which fields the data of a secret type has.
type Schema struct {
	required   []string
	properties map[string]property
}

type property struct {
	Type      string `json:"type"`
	MinLength int    `json:"minLength"`
	MaxLength int    `json:"maxLength"`
	// The limits of a whole number.
	Minimum float64 `json:"minimum"`
	Maximum float64 `json:"maximum"`
}

// ParseSchema reads the schema file of a type, whose fields are text or whole numbers. The
// files are a part of the program, and a test holds each one to the keywords that Check
// applies.
func ParseSchema(file []byte) (Schema, error) {
	var document struct {
		Defs map[string]struct {
			Required   []string            `json:"required"`
			Properties map[string]property `json:"properties"`
		} `json:"$defs"`
	}

	err := json.Unmarshal(file, &document)
	if err != nil || len(document.Defs) != 1 {
		return Schema{}, errSchema
	}

	var schema Schema

	for _, definition := range document.Defs {
		schema = Schema{definition.Required, definition.Properties}
	}

	return schema, nil
}

// Check returns nil if the data fits the schema. Otherwise, its [*Error] names one field and
// the rule that it breaks, and holds nothing else of the data.
func (s Schema) Check(data Data) error {
	fields := data.fields()

	for name := range fields {
		if _, known := s.properties[name]; !known {
			return dataError("data", "UnknownField")
		}
	}

	for _, name := range slices.Sorted(maps.Keys(s.properties)) {
		value, found := fields[name]
		if !found {
			if slices.Contains(s.required, name) {
				return dataError(name, "Required")
			}

			continue
		}

		err := s.properties[name].check(name, value)
		if err != nil {
			return err
		}
	}

	return nil
}

func (p property) check(name string, value any) error {
	if p.Type == "integer" {
		return p.checkWhole(name, value)
	}

	text, isText := value.(string)

	switch {
	case !isText:
		return dataError(name, "NotString")
	case utf8.RuneCountInString(text) < p.MinLength:
		return dataError(name, "TooShort")
	case utf8.RuneCountInString(text) > p.MaxLength:
		return dataError(name, "TooLong")
	}

	return nil
}

// A decoded JSON number is a float64.
func (p property) checkWhole(name string, value any) error {
	number, isNumber := value.(float64)

	switch {
	case !isNumber || number != math.Trunc(number):
		return dataError(name, "NotInteger")
	case number < p.Minimum:
		return dataError(name, "TooSmall")
	case number > p.Maximum:
		return dataError(name, "TooLarge")
	}

	return nil
}
