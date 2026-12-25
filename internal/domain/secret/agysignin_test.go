// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// A token that would split a header line is never accepted, and a refusal quotes nothing.
func TestParseAgySignIn(t *testing.T) {
	t.Parallel()

	visible := rapid.StringMatching(`[!-~]{1,20}`)

	rapid.Check(t, func(run *rapid.T) {
		access, refresh := visible.Draw(run, "access"), visible.Draw(run, "refresh")
		bad := rapid.SampledFrom([]string{"", "\x00", "\t", "\n", "\r", " ", "\x7f", "\u0085", "é"}).
			Draw(run, "bad")
		spoil := rapid.SampledFrom([]string{"", "access", "refresh", "expiry", "cut", "type"}).
			Draw(run, "spoil")

		token := map[string]any{
			"access_token": access, "refresh_token": refresh,
			"expiry": "2026-12-25T16:34:31.99+02:00", "unknown": 1,
		}

		switch spoil {
		case "access", "refresh": // An empty bad character stands for an empty token.
			token[spoil+"_token"] = strings.Repeat(access+bad+refresh, min(len(bad), 1))
		case "expiry":
			delete(token, spoil)
		case "type":
			token["expiry"] = access
		}

		value, err := json.Marshal(map[string]any{"token": token, "auth_method": "consumer"})
		if spoil == "cut" {
			value = value[:rapid.IntRange(0, len(value)-1).Draw(run, "length")]
		}

		got, parsed := secret.ParseAgySignIn(value)
		whole := spoil == "" && got.AccessToken == access && got.RefreshToken == refresh &&
			got.Expiry.Equal(time.Date(2026, 12, 25, 14, 34, 31, 990_000_000, time.UTC))
		refused := spoil != "" && errors.Is(parsed, secret.ErrInvalidSignIn) &&
			parsed.Error() == "invalid sign-in" && got == secret.AgySignIn{}

		if err != nil || !whole && !refused {
			run.Fatalf("%q with %q: %v, %v", value, spoil, parsed, err)
		}
	})
}

func TestAgySignInStaysHidden(t *testing.T) {
	t.Parallel()

	signIn := secret.AgySignIn{AccessToken: "marker-a", RefreshToken: "marker-r", Expiry: time.Now()}

	for _, verb := range "vsqxXdtbcoOUeEfFgG" {
		for _, format := range []string{"%", "%+", "%#"} {
			got := fmt.Sprintf(format+string(verb), signIn)
			if got != "[secret]" {
				t.Errorf("%s%c: %s", format, verb, got)
			}
		}
	}

	var out strings.Builder

	slog.New(slog.NewTextHandler(&out, nil)).Info("", "value", signIn, "pointer", &signIn)
	slog.New(slog.NewJSONHandler(&out, nil)).Info("", "value", signIn, "in", []any{signIn})

	encoded, err := json.Marshal([]any{signIn, &signIn})
	out.Write(encoded)
	fmt.Fprint(&out, &signIn, []secret.AgySignIn{signIn}, struct{ In secret.AgySignIn }{signIn})

	if err != nil || strings.Contains(out.String(), "marker") {
		t.Errorf("%s: %v", out.String(), err)
	}
}
