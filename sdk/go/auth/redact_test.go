// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/sdk/go/auth"
)

const pasted = "afakt_af_made-up-string-to-paste"

// answered is the parsed answer to a new token.
func answered(t *testing.T) *auth.CreateAuthTokenResponse {
	t.Helper()

	server := httptest.NewRecorder()
	server.Header().Set("Content-Type", "application/json")
	server.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(server,
		`{"id":"one","expiresAt":"2027-01-01T12:05:00Z","token":"`+pasted+`"}`)

	answer, err := auth.ParseCreateAuthTokenResponse(server.Result())
	if err != nil || answer == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	return answer
}

// printed is what fmt and slog make of the values.
func printed(values []any) string {
	var out strings.Builder

	text := slog.New(slog.NewTextHandler(&out, nil))
	structured := slog.New(slog.NewJSONHandler(&out, nil))

	for _, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
			fmt.Fprintf(&out, verb+"\n", value)
		}

		text.Info("made", "answer", value)
		structured.Info("made", "answer", value)
	}

	return out.String()
}

// The parsed answer and the raw body have the string as plain text, and neither fmt nor
// slog shows it, in any of the forms that a program can give them.
func TestNewTokenDoesNotShow(t *testing.T) {
	t.Parallel()

	answer := answered(t)
	if answer == nil || answer.JSON201 == nil || answer.JSON201.Token != pasted ||
		!strings.Contains(string(answer.Body), pasted) {
		t.Fatal("the answer lacks the string")

		return // For the nil analyzer.
	}

	shown := printed([]any{answer, *answer, answer.JSON201, *answer.JSON201})
	for _, form := range []string{
		pasted, pasted[9:20], fmt.Sprintf("%x", pasted[9:20]),
		base64.StdEncoding.EncodeToString(answer.Body)[:24],
		strings.Trim(fmt.Sprintf("%d", []byte(pasted[9:20])), "[]"),
	} {
		if strings.Contains(shown, form) {
			t.Errorf("%q shows in:\n%s", form, shown)
		}
	}

	// What isn't the secret stays, for a person who reads a log.
	for _, part := range []string{"[secret]", "201 Created", "one", "2027-01-01T12:05:00Z"} {
		if !strings.Contains(shown, part) {
			t.Errorf("no %q in:\n%s", part, shown)
		}
	}
}
