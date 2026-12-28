// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package llmprofile describes a named pairing of an LLM provider with a secret.
// Nothing here holds a secret value.
package llmprofile

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
)

const idPrefix = "llm_profile"

// LoadLimit is how long a view of a profile may take, because loading its secret can wait
// for a person, who has 30 seconds to answer a prompt.
const LoadLimit = 35 * time.Second

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

// Provider names an LLM provider that profiles can target.
type Provider string

// LLM providers supported by profiles.
const (
	ClaudeCode   Provider = "claude-code"
	Codex        Provider = "codex"
	Agy          Provider = "agy"
	AnthropicAPI Provider = "anthropic-api"
	OpenAIAPI    Provider = "openai-api"
	GeminiAPI    Provider = "gemini-api"
)

var secretTypes = map[Provider]secret.Type{ //nolint:gochecknoglobals // Closed provider table.
	Agy:          secret.AgyLogin,
	AnthropicAPI: secret.AnthropicAPIKey,
	ClaudeCode:   secret.ClaudeCodeOAuthToken,
	Codex:        secret.CodexLogin,
	GeminiAPI:    secret.GeminiAPIKey,
	OpenAIAPI:    secret.OpenAIAPIKey,
}

// Providers returns every supported provider in lexical order.
func Providers() []Provider { return slices.Sorted(maps.Keys(secretTypes)) }

// ParseProvider validates an LLM provider name.
func ParseProvider(value string) (Provider, error) {
	provider := Provider(value)
	if _, ok := secretTypes[provider]; !ok {
		return "", ErrUnknownProvider
	}

	return provider, nil
}

// SecretType returns the secret type paired with the provider, or empty for an unknown provider.
func (p Provider) SecretType() secret.Type { return secretTypes[p] }

// State reports whether a profile's secret can be used.
type State string

// Profile states.
const (
	StateReady         State = "ready"
	StateNotLoaded     State = "not-loaded"
	StateUnavailable   State = "unavailable"
	StateNeedsRotation State = "needs-rotation"
	StateSecretDeleted State = "secret-deleted"
)

// Ready says whether an agent can start with the profile now.
func (s State) Ready() bool { return s == StateReady }

// Reason explains a profile's state, or what's wrong with a secret that's still in use.
type Reason string

// Profile state reasons.
const (
	ReasonSecretStoreLocked      Reason = "secret-store-locked"
	ReasonSecretStoreDenied      Reason = "secret-store-denied"
	ReasonSecretStoreUnanswered  Reason = "secret-store-unanswered"
	ReasonSecretStoreUnavailable Reason = "secret-store-unavailable"
	ReasonAuditUnavailable       Reason = "audit-unavailable"
	ReasonSecretNeedsRotation    Reason = "secret-needs-rotation"
	ReasonSecretMissing          Reason = "secret-missing"
	ReasonSecretDeleted          Reason = "secret-deleted"
	// ReasonSecretRefused comes with a usable state, because one refusal proves little.
	ReasonSecretRefused Reason = "secret-refused"
)

// Errors from LLM profile validation and storage.
var (
	ErrNotFound            = errors.New("LLM profile not found")
	ErrExists              = errors.New("LLM profile already exists in the project")
	ErrNotReady            = errors.New("LLM profile is not ready")
	ErrStale               = errors.New("the LLM profile changed or was deleted")
	ErrUnknownProvider     = errors.New("unknown LLM provider")
	ErrInvalidName         = errors.New("invalid LLM profile name")
	ErrInvalidRef          = errors.New("invalid LLM profile reference")
	ErrInvalidID           = errors.New("invalid LLM profile ID")
	ErrSecretTypeMismatch  = errors.New("secret type does not match LLM provider")
	ErrSecretDeleted       = errors.New("profile secret has been deleted")
	ErrSecretNeedsRotation = errors.New("profile secret needs rotation")
	ErrSecretMissing       = errors.New("profile secret value is missing")
)

// NewID creates an LLM profile TypeID over a UUIDv7 of the supplied time and random bytes.
func NewID(now time.Time, random [10]byte) string { return typeid.New(idPrefix, now, random) }

// CheckName validates a profile name against the secret naming rule.
func CheckName(name string) error {
	if !namePattern.MatchString(name) {
		return ErrInvalidName
	}

	return nil
}

// Ref names a profile within a project as PROVIDER:NAME.
type Ref struct {
	Provider Provider
	Name     string
}

// String formats the reference as PROVIDER:NAME.
func (r Ref) String() string { return string(r.Provider) + ":" + r.Name }

// ParseRef parses a PROVIDER:NAME profile reference.
func ParseRef(value string) (Ref, error) {
	providerText, name, ok := strings.Cut(value, ":")
	if !ok {
		return Ref{}, ErrInvalidRef
	}

	provider, err := ParseProvider(providerText)
	if err != nil {
		return Ref{}, fmt.Errorf("%w: %w", ErrInvalidRef, err)
	}

	err = CheckName(name)
	if err != nil {
		return Ref{}, fmt.Errorf("%w: %w", ErrInvalidRef, err)
	}

	return Ref{Provider: provider, Name: name}, nil
}

// Lookup identifies a profile by ID or by Ref, with exactly one set.
type Lookup struct {
	ID  string
	Ref Ref
}

// ParseLookup parses a profile lookup key. Text containing a colon is parsed as
// a Ref; any other text must be an llm_profile TypeID.
func ParseLookup(value string) (Lookup, error) {
	if strings.Contains(value, ":") {
		ref, err := ParseRef(value)
		if err != nil {
			return Lookup{}, err
		}

		var lookup Lookup

		lookup.Ref = ref

		return lookup, nil
	}

	profileID, err := typeid.Parse(idPrefix, value)
	if err != nil {
		return Lookup{}, fmt.Errorf("%w: %w", ErrInvalidID, err)
	}

	var lookup Lookup

	lookup.ID = profileID

	return lookup, nil
}

// Profile is the stored pairing of a provider and name with a secret.
type Profile struct {
	ID, ProjectID        string
	Ref                  Ref
	SecretID             string
	Revision             uint64
	CreatedAt, UpdatedAt time.Time
}

// Record pairs a profile with what the database knows about its secret.
type Record struct {
	Profile       Profile
	SecretName    string
	SecretState   secret.State
	SecretVersion uint64
}

// CheckSecret reports whether the profile's secret can be used.
func (r Record) CheckSecret() error {
	switch r.SecretState {
	case secret.Ready, secret.Unchecked:
		return nil
	case secret.Deleted:
		return ErrSecretDeleted
	case secret.NeedsRotation:
		return ErrSecretNeedsRotation
	case secret.Missing:
		return ErrSecretMissing
	}

	return ErrSecretMissing
}

// View combines a profile record with its derived state and optional reason.
type View struct {
	Record Record
	State  State
	Reason Reason
}
