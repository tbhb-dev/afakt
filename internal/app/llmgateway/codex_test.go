// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/llmgateway"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const account = "acct-made-up-for-this-test"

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

	rapid.Check(t, func(t *rapid.T) {
		lines := rapid.SliceOfN(line, 0, 6).Draw(t, "lines")
		id := rapid.SampledFrom([]string{"", account}).Draw(t, "account")
		swapped := slices.ContainsFunc(lines, func(line string) bool {
			return strings.HasSuffix(line, ": Bearer placeholder")
		})
		want, named := []port.HeaderField{{Name: "Host", Value: "llm.afakt.internal"}}, false

		for _, line := range lines {
			name, value, _ := strings.Cut(line, ": ")
			isAccount := strings.EqualFold(name, "ChatGPT-Account-ID")
			named = named || isAccount

			switch {
			case value == "Bearer placeholder":
				value = "Bearer " + token
			case isAccount && swapped && id != "":
				value = id
			}

			want = append(want, port.HeaderField{Name: name, Value: value})
		}

		if swapped && id != "" && !named {
			want = append(want, port.HeaderField{Name: "ChatGPT-Account-ID", Value: id})
		}

		reads := 0
		got, err := llmgateway.Rebuild(
			strings.NewReader(post(strings.Join(append(lines, ""), "\r\n"), "")),
			func() (llmgateway.Credential, error) {
				reads++

				return llmgateway.Credential{Token: token, AccountID: id}, nil
			}, unlimited,
		)

		if err != nil || !slices.Equal(got.Header, want) || (reads > 0) != swapped {
			t.Fatalf("got %+v after %d reads, %v, want %+v", got.Header, reads, err, want)
		}
	})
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

	const authFile = `{"auth_mode":"chatgpt","tokens":{"access_token":"` + token +
		`","account_id":"` + account + `"}}`

	back, sent := codexBacking(t, authFile), ""
	upstream := scoped(func(
		ctx context.Context, scope port.ModelScope, request port.ModelRequest,
	) (port.ModelResponse, error) {
		sent = scope.Host + " " + request.Header[1].Value + " " + request.Header[2].Value
		got, err := full(ctx, request)
		got.Status = http.StatusUnauthorized

		return got, err
	})
	_, _, line := back.ask(t, upstream, "codex:test", post(credential, ""), "401|||")

	if sent != "chatgpt.com Bearer "+token+" "+account ||
		!strings.Contains(line, " reason=secret-refused ") || strings.Contains(line, account) {
		t.Errorf("sent %q, log %q", sent, line)
	}

	view, err := back.profiles.Get(t.Context(), project, llmprofile.Lookup{
		ID: "", Ref: llmprofile.Ref{Provider: llmprofile.Codex, Name: "test"},
	})
	if err != nil || view.Reason != llmprofile.ReasonSecretRefused {
		t.Errorf("profile %+v, %v", view, err)
	}
}

// A secret that isn't a usable auth.json sends nothing, and none of it shows.
func TestGatewayCodexRefusesTheFile(t *testing.T) {
	t.Parallel()

	for _, authFile := range []string{
		"canary", `{"tokens":{"access_token":"canary"}}`, `{"tokens":{"account_id":"canary"}}`,
		`{"tokens":{"access_token":1,"account_id":"canary"}}`,
	} {
		// Without a provider, sending would panic.
		_, body, line := codexBacking(t, authFile).ask(
			t, nil, "codex:test", post(credential, ""), "403|secret-needs-rotation"+final,
		)

		if strings.Contains(body+line, "canary") {
			t.Errorf("%s: the file is in %q or %q", authFile, body, line)
		}
	}
}

// FuzzCodexAuthFile checks that no file gives half a credential.
func FuzzCodexAuthFile(f *testing.F) {
	codex := llmprofile.Ref{Provider: llmprofile.Codex, Name: "test"}

	f.Fuzz(func(t *testing.T, authFile string) {
		got, err := llmgateway.CredentialOf(codex, authFile)
		if (err == nil) != (got.Token != "" && got.AccountID != "") {
			t.Fatalf("%q gave %+v, %v", authFile, got, err)
		}
	})
}
