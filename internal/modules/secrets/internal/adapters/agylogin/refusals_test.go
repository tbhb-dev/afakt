// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agylogin_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/agylogin"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/app"
)

// wholeFile is a made-up file of agy's sign-in.
const wholeFile = `{"token":{"access_token":"marker-a","token_type":"Bearer",` +
	`"refresh_token":"marker-r","expiry":"2026-12-25T16:34:31.99Z","expires_in":3599},` +
	`"auth_method":"consumer","unified":true}`

func detail(t *testing.T, err error, code secrets.Code) string {
	t.Helper()

	failed, ok := errors.AsType[*secrets.Error](err)
	if !ok || failed.Code != code {
		t.Fatalf("want %s, got %v", code, err)

		return ""
	}

	return failed.Detail
}

// A half of the file, or one without "unified", gets the way to sign in again. The text
// names the command and the file, and never repeats the value.
func TestCompleteRefuses(t *testing.T) {
	t.Parallel()

	provider := agylogin.New(agylogin.Agy(""))

	for name, file := range map[string]string{
		"cut":         wholeFile[:len(wholeFile)-30],
		"not unified": strings.Replace(wholeFile, `,"unified":true`, "", 1),
		"empty":       "",
	} {
		_, err := provider.Complete(secrets.TextData("signIn", file))
		text := detail(t, err, secrets.ValueInvalid)

		for _, part := range []string{
			"sign in again with the command in afakt-llm-profile-create(1)",
			"antigravity-oauth-token-unified",
		} {
			if !strings.Contains(text, part) || strings.Contains(text, "marker-") {
				t.Errorf("%s: %q lacks %q or has the value", name, text, part)
			}
		}
	}

	cleaned, err := provider.Complete(secrets.TextData("signIn", "\n"+wholeFile+"\n"))
	if err != nil || cleaned.Data.Text("signIn") != wholeFile {
		t.Errorf("a whole file: %v", err)
	}
}

// A check always fails, because afakt can't check an agy sign-in yet. Only a request that
// skips the check saves one, and a dry run with a check says so before anybody signs in.
func TestCheckFails(t *testing.T) {
	t.Parallel()

	file := secrets.TextData("signIn", wholeFile)
	provider := agylogin.New(agylogin.Agy(""))

	_, err := provider.Check(t.Context(), "", file)
	text := detail(t, err, secrets.CheckFailed)

	if text != "afakt can't check an agy sign-in yet" {
		t.Errorf("the check says %q", text)
	}

	_, err = app.Prepare(t.Context(), provider, "")
	if before := detail(t, err, secrets.CheckFailed); before != text {
		t.Errorf("before the sign-in, the server says %q", before)
	}
}
