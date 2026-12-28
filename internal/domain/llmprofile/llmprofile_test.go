// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmprofile_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

func TestProviders(t *testing.T) {
	t.Parallel()

	want := map[llmprofile.Provider]secret.Type{
		llmprofile.Agy:          secret.AgyLogin,
		llmprofile.AnthropicAPI: secret.AnthropicAPIKey,
		llmprofile.ClaudeCode:   secret.ClaudeCodeOAuthToken,
		llmprofile.Codex:        secret.CodexLogin,
		llmprofile.GeminiAPI:    secret.GeminiAPIKey,
		llmprofile.OpenAIAPI:    secret.OpenAIAPIKey,
	}
	order := []llmprofile.Provider{
		llmprofile.Agy, llmprofile.AnthropicAPI, llmprofile.ClaudeCode,
		llmprofile.Codex, llmprofile.GeminiAPI, llmprofile.OpenAIAPI,
	}

	got := llmprofile.Providers()
	if !slices.Equal(got, order) {
		t.Fatalf("providers: got %v, want %v", got, order)
	}

	got[0] = "changed"

	if !slices.Equal(llmprofile.Providers(), order) {
		t.Error("a caller changed Providers output")
	}

	for _, provider := range order {
		parsed, err := llmprofile.ParseProvider(string(provider))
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
		parsed, err := llmprofile.ParseProvider(bad)
		if !errors.Is(err, llmprofile.ErrUnknownProvider) || parsed != "" {
			t.Errorf("ParseProvider(%q): got %q, %v", bad, parsed, err)
		}
	}

	if got := llmprofile.Provider("unknown").SecretType(); got != "" {
		t.Errorf("unknown SecretType: got %q, want empty", got)
	}
}

func TestCheckName(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"a", "primary", "a0-b9", "a" + strings.Repeat("b", 62)} {
		err := llmprofile.CheckName(name)
		if err != nil {
			t.Errorf("CheckName(%q): unexpected error %v", name, err)
		}
	}

	for _, name := range []string{
		"", "a" + strings.Repeat("b", 63), "0abc", "-abc", "Abc", "a_b", "a b", "a:b", "a\n",
	} {
		err := llmprofile.CheckName(name)
		if !errors.Is(err, llmprofile.ErrInvalidName) {
			t.Errorf("CheckName(%q): got %v, want %v", name, err, llmprofile.ErrInvalidName)
		}
	}
}

func TestParseLookup(t *testing.T) {
	t.Parallel()

	var zeroRef llmprofile.Ref

	id := llmprofile.NewID(time.Unix(1_700_000_000, 0), [10]byte{1})
	suffix := strings.TrimPrefix(id, "llm_profile_")

	for _, input := range []string{id, suffix} {
		got, err := llmprofile.ParseLookup(input)
		if err != nil || got.ID != id || got.Ref != zeroRef {
			t.Errorf("ParseLookup(%q): got %+v, %v", input, got, err)
		}
	}

	refInput := "claude-code:primary"

	gotRef, err := llmprofile.ParseLookup(refInput)
	if err != nil || gotRef.ID != "" || gotRef.Ref.String() != refInput {
		t.Fatalf("ParseLookup(%q): got %+v, %v", refInput, gotRef, err)
	}
}

func TestParseLookupInvalid(t *testing.T) {
	t.Parallel()

	var zeroLookup llmprofile.Lookup

	id := llmprofile.NewID(time.Unix(1_700_000_000, 0), [10]byte{1})
	suffix := strings.TrimPrefix(id, "llm_profile_")

	for _, row := range []struct {
		input string
		want  error
	}{
		{"", llmprofile.ErrInvalidID},
		{"secret_" + suffix, llmprofile.ErrInvalidID},
		{":primary", llmprofile.ErrUnknownProvider},
		{"unknown:primary", llmprofile.ErrUnknownProvider},
		{"claude-code:", llmprofile.ErrInvalidName},
		{"claude-code:Bad", llmprofile.ErrInvalidName},
		{"claude-code:a:b", llmprofile.ErrInvalidName},
	} {
		got, err := llmprofile.ParseLookup(row.input)
		if !errors.Is(err, row.want) || got != zeroLookup {
			t.Errorf("ParseLookup(%q): got %+v, %v; want %v", row.input, got, err, row.want)
		}
	}

	_, err := llmprofile.ParseRef("no-colon")
	if !errors.Is(err, llmprofile.ErrInvalidRef) {
		t.Errorf("ParseRef without colon: got %v, want %v", err, llmprofile.ErrInvalidRef)
	}
}

func TestCheckSecret(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		state secret.State
		want  error
	}{
		{secret.Ready, nil},
		{secret.Unchecked, nil},
		{secret.Deleted, llmprofile.ErrSecretDeleted},
		{secret.NeedsRotation, llmprofile.ErrSecretNeedsRotation},
		{secret.Missing, llmprofile.ErrSecretMissing},
		{"", llmprofile.ErrSecretMissing},
	} {
		var record llmprofile.Record

		record.SecretState = row.state

		err := record.CheckSecret()
		if !errors.Is(err, row.want) {
			t.Errorf("CheckSecret(%q): got %v, want %v", row.state, err, row.want)
		}
	}
}

func FuzzParseLookup(f *testing.F) {
	var zeroRef llmprofile.Ref

	f.Fuzz(func(t *testing.T, input string) {
		got, err := llmprofile.ParseLookup(input)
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

	for state, want := range map[llmprofile.State]bool{
		llmprofile.StateReady: true, llmprofile.StateNotLoaded: false,
		llmprofile.StateUnavailable: false, llmprofile.StateNeedsRotation: false,
		llmprofile.StateSecretDeleted: false, "": false,
	} {
		if state.Ready() != want {
			t.Errorf("%q.Ready() = %t", state, !want)
		}
	}
}
