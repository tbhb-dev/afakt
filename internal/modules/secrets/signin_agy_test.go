// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// agyFile is a sign-in with these tokens, spoiled in one way, or not if spoil is empty.
func agyFile(run *rapid.T, access, refresh, bad, spoil string) []byte {
	const expiry = "expiry"

	token := map[string]any{
		"access_token": access, "refresh_token": refresh,
		expiry: "2026-12-25T16:34:31.99+02:00", "unknown": 1,
	}

	switch spoil {
	case "access", "refresh": // An empty bad character stands for an empty token.
		token[spoil+"_token"] = strings.Repeat(access+bad+refresh, min(len(bad), 1))
	case "missing":
		delete(token, expiry)
	case "type":
		token[expiry] = access
	}

	file := map[string]any{"token": token, "auth_method": "consumer", "unified": true}

	switch spoil {
	case "unmarked":
		delete(file, "unified")
	case "mismarked":
		file["unified"] = rapid.SampledFrom([]any{false, nil, "true", 1}).Draw(run, "mark")
	}

	value, err := json.Marshal(file)
	// A failed encoding leaves no value, which then fails the case that wants a sign-in.
	if spoil == "cut" && err == nil && len(value) > 0 {
		return value[:rapid.IntRange(0, len(value)-1).Draw(run, "length")]
	}

	return value
}

// A token that would split a header line is never accepted, and a refusal quotes nothing.
func TestParseAgySignIn(t *testing.T) {
	t.Parallel()

	visible := rapid.StringMatching(`[!-~]{1,20}`)
	bads := rapid.SampledFrom([]string{"", "\x00", "\t", "\n", "\r", " ", "\x7f", "\u0085", "é"})
	spoils := rapid.SampledFrom([]string{
		"", "access", "refresh", "missing", "cut", "type", "unmarked", "mismarked",
	})

	rapid.Check(t, func(run *rapid.T) {
		access, refresh := visible.Draw(run, "access"), visible.Draw(run, "refresh")
		spoil := spoils.Draw(run, "spoil")
		value := agyFile(run, access, refresh, bads.Draw(run, "bad"), spoil)

		got, err := secrets.ParseAgySignIn(value)
		ends := time.Date(2026, 12, 25, 14, 34, 31, 990_000_000, time.UTC)

		want := fmt.Sprint(access, refresh, ends, false, nil)
		if spoil != "" {
			want = fmt.Sprint("", "", time.Time{}, true, secrets.ErrInvalidSignIn)
		}

		have := fmt.Sprint(got.AccessToken, got.RefreshToken, got.Expiry.UTC(),
			errors.Is(err, secrets.ErrInvalidSignIn), err)
		if have != want {
			run.Fatalf("%q: %q, want %q", value, have, want)
		}

		early := ends.Add(-4 * time.Minute)
		if spoil == "" && (secrets.Due(got.Expiry, early) || !secrets.Due(got.Expiry, ends)) {
			run.Fatal("renewal must start below four minutes")
		}
	})

	// The draws above can miss an empty token.
	const empty = `{"token":{"refresh_token":"r","expiry":"2026-12-25T16:34:31Z"},"unified":true}`

	_, err := secrets.ParseAgySignIn([]byte(empty))
	if !errors.Is(err, secrets.ErrInvalidSignIn) {
		t.Errorf("an empty token: %v", err)
	}
}

func TestAgySignInStaysHidden(t *testing.T) {
	t.Parallel()

	signIn := secrets.AgySignIn{
		AccessToken: "marker-a", RefreshToken: "marker-r", Expiry: time.Unix(0, 0),
	}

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
	fmt.Fprint(&out, &signIn, []secrets.AgySignIn{signIn}, struct{ In secrets.AgySignIn }{signIn})

	if err != nil || strings.Contains(out.String(), "marker") {
		t.Errorf("%s: %v", out.String(), err)
	}
}
