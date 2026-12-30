// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubwebhook_test

import (
	"strings"
	"testing"

	serversecretsv1 "go.tbhb.dev/afakt/api/server/secrets/v1"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/githubwebhook"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// The schema and then the provider see a new secret, as in the server. 32 characters pass,
// and fewer don't, also with a line break after them. Nothing trims, and a refusal doesn't
// repeat the value.
func TestSecretForm(t *testing.T) {
	t.Parallel()

	file, err := serversecretsv1.Schemas.ReadFile("github-webhook-secret.json")
	if err != nil {
		t.Fatal(err)
	}

	schema, err := secret.ParseSchema(file)
	if err != nil {
		t.Fatal(err)
	}

	whole := "made-up-webhook-key-of-the-tests" // 32 characters.
	short := whole[1:]

	for value, fits := range map[string]bool{
		whole: true, short: false, short + "\n": false, whole + "\n": false,
		whole + "\r\n": false, " " + whole: false, whole + "\t": false,
	} {
		data := secret.TextData("secret", value)

		var result secret.Result

		err := schema.Check(data)
		if err == nil {
			result, err = githubwebhook.Provider{}.Complete(data)
		}

		if (err == nil) != fits || err != nil && strings.Contains(err.Error(), short) {
			t.Errorf("%q: %v", value, err)
		}

		if fits && result.Data.Text("secret") != value {
			t.Errorf("%q changed to %q", value, result.Data.Text("secret"))
		}
	}
}

// No vendor can check the secret, so each one passes.
func TestCheck(t *testing.T) {
	t.Parallel()

	_, err := githubwebhook.Provider{}.Check(t.Context(), "", secret.TextData("secret", "any"))
	if err != nil {
		t.Error("check:", err)
	}
}
