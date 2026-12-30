// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

func TestProviders(t *testing.T) {
	t.Parallel()

	want := map[models.Provider]secrets.Type{
		models.Agy:          secrets.AgyLogin,
		models.AnthropicAPI: secrets.AnthropicAPIKey,
		models.ClaudeCode:   secrets.ClaudeCodeOAuthToken,
		models.Codex:        secrets.CodexLogin,
		models.GeminiAPI:    secrets.GeminiAPIKey,
		models.OpenAIAPI:    secrets.OpenAIAPIKey,
	}
	order := []models.Provider{
		models.Agy, models.AnthropicAPI, models.ClaudeCode,
		models.Codex, models.GeminiAPI, models.OpenAIAPI,
	}

	got := models.Providers()
	if !slices.Equal(got, order) {
		t.Fatalf("providers: got %v, want %v", got, order)
	}

	got[0] = "changed"

	if !slices.Equal(models.Providers(), order) {
		t.Error("a caller changed Providers output")
	}

	for _, provider := range order {
		parsed, err := models.ParseProvider(string(provider))
		if err != nil || parsed != provider {
			t.Errorf("ParseProvider(%q): got %q, %v", provider, parsed, err)
		}

		secretType := provider.SecretType()
		if secretType != want[provider] {
			t.Errorf("%s secret type: got %q, want %q", provider, secretType, want[provider])
		}

		if !secretType.ForGateway() {
			t.Errorf("%s secret type %q is not allowed for the gateway", provider, secretType)
		}
	}
}

func TestUnknownProvider(t *testing.T) {
	t.Parallel()

	for _, bad := range []string{"", "unknown", "Claude-Code", "github-app"} {
		parsed, err := models.ParseProvider(bad)
		if !errors.Is(err, models.ErrUnknownProvider) || parsed != "" {
			t.Errorf("ParseProvider(%q): got %q, %v", bad, parsed, err)
		}
	}

	if got := models.Provider("unknown").SecretType(); got != "" {
		t.Errorf("unknown SecretType: got %q, want empty", got)
	}
}

func TestCheckName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a", "primary", "a0-b9", "a" + strings.Repeat("b", 62)} {
		err := models.CheckName(name)
		if err != nil {
			t.Errorf("CheckName(%q): unexpected error %v", name, err)
		}
	}

	for _, name := range []string{
		"", "a" + strings.Repeat("b", 63), "0abc", "-abc", "Abc", "a_b", "a b", "a:b", "a\n",
	} {
		err := models.CheckName(name)
		if !errors.Is(err, models.ErrInvalidName) {
			t.Errorf("CheckName(%q): got %v, want %v", name, err, models.ErrInvalidName)
		}
	}
}

func TestParseLookup(t *testing.T) {
	t.Parallel()

	var zeroRef models.Ref

	id := models.NewID(time.Unix(1_700_000_000, 0), [10]byte{1})
	suffix := strings.TrimPrefix(id, "llm_profile_")

	for _, input := range []string{id, suffix} {
		got, err := models.ParseLookup(input)
		if err != nil || got.ID != id || got.Ref != zeroRef {
			t.Errorf("ParseLookup(%q): got %+v, %v", input, got, err)
		}
	}

	refInput := "claude-code:primary"

	gotRef, err := models.ParseLookup(refInput)
	if err != nil || gotRef.ID != "" || gotRef.Ref.String() != refInput {
		t.Fatalf("ParseLookup(%q): got %+v, %v", refInput, gotRef, err)
	}
}

func TestParseLookupInvalid(t *testing.T) {
	t.Parallel()

	var zeroLookup models.Lookup

	id := models.NewID(time.Unix(1_700_000_000, 0), [10]byte{1})
	suffix := strings.TrimPrefix(id, "llm_profile_")

	for _, row := range []struct {
		input string
		want  error
	}{
		{"", models.ErrInvalidID},
		{"secret_" + suffix, models.ErrInvalidID},
		{":primary", models.ErrUnknownProvider},
		{"unknown:primary", models.ErrUnknownProvider},
		{"claude-code:", models.ErrInvalidName},
		{"claude-code:Bad", models.ErrInvalidName},
		{"claude-code:a:b", models.ErrInvalidName},
	} {
		got, err := models.ParseLookup(row.input)
		if !errors.Is(err, row.want) || got != zeroLookup {
			t.Errorf("ParseLookup(%q): got %+v, %v; want %v", row.input, got, err, row.want)
		}
	}

	_, err := models.ParseRef("no-colon")
	if !errors.Is(err, models.ErrInvalidRef) {
		t.Errorf("ParseRef without colon: got %v, want %v", err, models.ErrInvalidRef)
	}
}

func TestCheckSecret(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		state secrets.State
		want  error
	}{
		{secrets.Ready, nil},
		{secrets.Unchecked, nil},
		{secrets.Deleted, models.ErrSecretDeleted},
		{secrets.NeedsRotation, models.ErrSecretNeedsRotation},
		{secrets.Missing, models.ErrSecretMissing},
		{"", models.ErrSecretMissing},
	} {
		var record models.Record

		record.SecretState = row.state

		err := record.CheckSecret()
		if !errors.Is(err, row.want) {
			t.Errorf("CheckSecret(%q): got %v, want %v", row.state, err, row.want)
		}
	}
}

func FuzzParseLookup(f *testing.F) {
	var zeroRef models.Ref

	f.Fuzz(func(t *testing.T, input string) {
		got, err := models.ParseLookup(input)
		if err != nil {
			return
		}

		if got.Ref != zeroRef {
			if got.ID != "" || got.Ref.String() != input {
				t.Fatalf("input %q parsed to %+v", input, got)
			}

			return
		}

		if got.ID == "" {
			t.Fatalf("input %q parsed to empty lookup", input)
		}
	})
}

// Only a loaded secret lets an agent start.
func TestStateReady(t *testing.T) {
	t.Parallel()

	for state, want := range map[models.State]bool{
		models.StateReady: true, models.StateNotLoaded: false,
		models.StateUnavailable: false, models.StateNeedsRotation: false,
		models.StateSecretDeleted: false, "": false,
	} {
		if state.Ready() != want {
			t.Errorf("%q.Ready() = %t", state, !want)
		}
	}
}
