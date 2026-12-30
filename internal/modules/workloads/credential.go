// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"fmt"
	"io"
	"log/slog"
)

// GitHubTokenKind is the kind of a credential backed by a GitHub access token.
const GitHubTokenKind = "github-token"

// Credential is one named credential of a claimed start.
type Credential struct {
	Name, Kind  string
	Token       CredentialToken
	Placeholder *IssuedPlaceholder //exhaustruct:optional
}

// IssuedPlaceholder is the substitute supplied to the supervisor for one start.
type IssuedPlaceholder struct {
	EnvNames []string
	Value    string
}

// CredentialToken carries a secret that only its intended recipient should see.
type CredentialToken struct {
	// Formatting a private field can bypass its methods, so keep the token in a closure.
	reveal func() string
}

const credentialMask = "[secret]"

// NewCredentialToken wraps a raw token for a credential answer.
func NewCredentialToken(value string) CredentialToken {
	return CredentialToken{reveal: func() string { return value }}
}

// Reveal returns the token for delivery to its authorized worker.
func (t CredentialToken) Reveal() string {
	if t.reveal == nil {
		return ""
	}

	return t.reveal()
}

// Format covers every verb of fmt.
func (CredentialToken) Format(
	state fmt.State,
	_ rune,
) {
	_, _ = io.WriteString(state, credentialMask)
}

func (CredentialToken) String() string { return credentialMask }

// MarshalText also masks the token in structured encodings.
func (CredentialToken) MarshalText() ([]byte, error) { return []byte(credentialMask), nil }

// LogValue implements slog.LogValuer.
func (CredentialToken) LogValue() slog.Value { return slog.StringValue(credentialMask) }
