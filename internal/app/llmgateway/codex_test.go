// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	account  = "acct-made-up-for-this-test"
	access   = "e30.eyJleHAiOjI1MzQwMjMwMDc5OX0.made-up"
	authFile = `{"auth_mode":"chatgpt","tokens":{"access_token":"` + access +
		`","account_id":"` + account + `","refresh_token":"made-up-refresh","id_token":"made-up-id"}}`
)

// Whatever account lines a guest sends, none goes on beside the token. A request without
// the placeholder stays as it was and never reads the credential, and one for a provider
// without accounts gets no account line.
func TestRebuildAccount(t *testing.T) {
	t.Parallel()

	line := rapid.SampledFrom([]string{
		"Authorization: Bearer placeholder", "authorization: Bearer placeholder",
		"Authorization: Bearer theirs", "ChatGPT-Account-ID: placeholder",
		"chatgpt-account-id: theirs", "CHATGPT-ACCOUNT-ID: placeholder", "X-Other: placeholder",
	})

	rapid.Check(t, func(trial *rapid.T) {
		lines := rapid.SliceOfN(line, 0, 6).Draw(trial, "lines")
		accountID := rapid.SampledFrom([]string{"", account}).Draw(trial, "account")
		want, swapped := wantHeader(lines, accountID)

		reads := 0
		got, err := llmgateway.Rebuild(
			strings.NewReader(post(strings.Join(append(lines, ""), "\r\n"), "")),
			func() (llmgateway.Credential, error) {
				reads++

				return llmgateway.Credential{
					Token: token, AccountID: accountID, ExpiresAt: time.Time{},
				}, nil
			}, unlimited,
		)

		if err != nil || !slices.Equal(got.Header, want) || (reads > 0) != swapped {
			trial.Fatalf("got %+v after %d reads, %v, want %+v", got.Header, reads, err, want)
		}
	})
}

// wantHeader is what goes on for a request with these lines, and whether it needs the
// credential.
func wantHeader(lines []string, accountID string) ([]llm.HeaderField, bool) {
	swapped := slices.ContainsFunc(lines, func(line string) bool {
		return strings.HasSuffix(line, ": Bearer placeholder")
	})
	added := swapped && accountID != ""
	want := []llm.HeaderField{{Name: "Host", Value: "llm.afakt.internal"}}

	for _, line := range lines {
		name, value, _ := strings.Cut(line, ": ")

		switch {
		case value == "Bearer placeholder":
			value = "Bearer " + token
		case swapped && accountID != "" && strings.EqualFold(name, "ChatGPT-Account-ID"):
			value, added = accountID, false
		}

		want = append(want, llm.HeaderField{Name: name, Value: value})
	}

	if added {
		want = append(want, llm.HeaderField{Name: "ChatGPT-Account-ID", Value: accountID})
	}

	return want, swapped
}

// codexBacking has codex:test with this auth.json.
func codexBacking(t *testing.T, authFile string) *backing {
	t.Helper()

	back := newBacking(t)
	back.kind = secret.CodexLogin

	key := port.SecretKey("d1", secretID, 1)

	err := errors.Join(back.Delete(t.Context(), key), back.Put(t.Context(), key, []byte(authFile)))
	if err != nil {
		t.Fatal(err)
	}

	return back
}

// The gateway takes the two values from auth.json, sends them to chatgpt.com alone, and
// the profile's state says when ChatGPT no longer takes them.
func TestGatewayCodex(t *testing.T) {
	t.Parallel()

	back, sent := codexBacking(t, authFile), ""
	upstream := scoped(func(
		ctx context.Context, scope llm.ModelScope, request llm.ModelRequest,
	) (llm.ModelResponse, io.ReadCloser, error) {
		sent = scope.Host + " " + request.Header[1].Value + " " + request.Header[2].Value
		got, body, err := full(ctx, request)
		got.Status = http.StatusUnauthorized

		return got, body, err
	})
	_, _, line := back.ask(t, upstream, codexName, post(credential, ""), "401|||")

	if sent != "chatgpt.com Bearer "+access+" "+account ||
		!strings.Contains(line, " reason=secret-refused ") || strings.Contains(line, account) {
		t.Errorf("sent %q, log %q", sent, line)
	}

	view, err := back.profiles.Get(t.Context(), project, llmprofile.Lookup{
		ID: "", Ref: llmprofile.Ref{Provider: llmprofile.Codex, Name: profileName},
	})
	if err != nil || view.Reason != llmprofile.ReasonSecretRefused {
		t.Errorf("profile %+v, %v", view, err)
	}
}

// A secret that isn't a usable auth.json sends nothing, and none of it shows.
func TestGatewayCodexRefusesTheFile(t *testing.T) {
	t.Parallel()

	for _, authFile := range []string{
		strings.Replace(authFile, "made-up-refresh", "", 1),
		"canary", `{"tokens":{"account_id":"canary"}}`,
		`{"tokens":{"access_token":1,"account_id":"canary"}}`,
	} {
		// Without a provider, sending would panic.
		_, body, line := codexBacking(t, authFile).ask(
			t, nil, codexName, post(credential, ""), "403|secret-needs-rotation"+final,
		)

		if strings.Contains(body+line, "canary") {
			t.Errorf("%s: the file is in %q or %q", authFile, body, line)
		}
	}
}

// FuzzCodexAuthFile checks that no file gives half a credential.
func FuzzCodexAuthFile(f *testing.F) {
	codex := llmprofile.Ref{Provider: llmprofile.Codex, Name: profileName}

	f.Fuzz(func(t *testing.T, authFile string) {
		got, err := llmgateway.CredentialOf(codex, authFile)
		if (err == nil) != (got.Token != "" && got.AccountID != "") {
			t.Fatalf("%q gave %+v, %v", authFile, got, err)
		}
	})
}
