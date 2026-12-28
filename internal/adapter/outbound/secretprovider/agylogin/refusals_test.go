// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agylogin_test

import (
	"errors"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretprovider/agylogin"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// wholeFile is a made-up file of agy's sign-in.
const wholeFile = `{"token":{"access_token":"marker-a","token_type":"Bearer",` +
	`"refresh_token":"marker-r","expiry":"2026-12-25T16:34:31.99Z","expires_in":3599},` +
	`"auth_method":"consumer","unified":true}`

func detail(t *testing.T, err error, code secret.Code) string {
	t.Helper()

	failed, ok := errors.AsType[*secret.Error](err)
	if !ok || failed.Code != code {
		t.Fatalf("want %s, got %v", code, err)

		return ""
	}

	return failed.Detail
}

// A half of the file, or one without "unified", gets the way to sign in again. The text
// names the command and the file, and never repeats the value.
func TestCleanRefuses(t *testing.T) {
	t.Parallel()

	provider := agylogin.New(agylogin.Agy(""))

	for name, file := range map[string]string{
		"cut":         wholeFile[:len(wholeFile)-30],
		"not unified": strings.Replace(wholeFile, `,"unified":true`, "", 1),
		"empty":       "",
	} {
		_, err := provider.Clean(port.NewSecretValue([]byte(file)))
		text := detail(t, err, secret.ValueInvalid)

		for _, part := range []string{
			"sign in again with the command in afakt-llm-profile-create(1)",
			"antigravity-oauth-token-unified",
		} {
			if !strings.Contains(text, part) || strings.Contains(text, "marker-") {
				t.Errorf("%s: %q lacks %q or has the value", name, text, part)
			}
		}
	}

	cleaned, err := provider.Clean(port.NewSecretValue([]byte("\n" + wholeFile + "\n")))
	if err != nil || string(cleaned.Value.Reveal()) != wholeFile {
		t.Errorf("a whole file: %v", err)
	}
}

// A check always fails, because afakt can't check an agy sign-in yet. Only a request that
// skips the check saves one.
func TestCheckFails(t *testing.T) {
	t.Parallel()

	file := port.NewSecretValue([]byte(wholeFile))
	provider := agylogin.New(agylogin.Agy(""))

	_, err := provider.Check(t.Context(), "", file)
	text := detail(t, err, secret.CheckFailed)

	if text != "afakt can't check an agy sign-in yet" {
		t.Errorf("the check says %q", text)
	}
}
