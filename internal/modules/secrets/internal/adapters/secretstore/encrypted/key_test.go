// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package encrypted_test

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/secretstore/encrypted"
)

func TestReadKeyErrorNamesServerNextSetting(t *testing.T) {
	t.Parallel()

	const shortKeySize = 16

	dir := t.TempDir()
	missingPath := filepath.Join(dir, "missing.key")

	badBase64Path := filepath.Join(dir, "bad-base64.key")
	badContent := "not-valid-base64!!!"

	err := os.WriteFile(badBase64Path, []byte(badContent), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	shortKeyPath := filepath.Join(dir, "short.key")
	shortKey := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("a"), shortKeySize))

	err = os.WriteFile(shortKeyPath, []byte(shortKey), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		path string
		leak string
	}{
		{name: "missing file", path: missingPath, leak: ""},
		{name: "invalid base64", path: badBase64Path, leak: badContent},
		{name: "wrong length", path: shortKeyPath, leak: shortKey},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			checkKeyError(t, testCase.path, testCase.leak)
		})
	}
}

func checkKeyError(t *testing.T, path, leak string) {
	t.Helper()

	const (
		expectedEnv  = "AFAKT_NEXT_SECRETS_KEY_FILE"
		expectedFlag = "--secrets-key-file"
		oldEnv       = "AFAKT_SECRET_KEY_FILE"
	)

	_, readErr := encrypted.ReadKey(path)
	if readErr == nil {
		t.Fatalf("ReadKey(%q) succeeded; want error", path)
	}

	msg := readErr.Error()
	for _, want := range []string{expectedEnv, expectedFlag, path} {
		if !strings.Contains(msg, want) {
			t.Errorf("ReadKey(%q) error = %q; want substring %q", path, msg, want)
		}
	}

	if strings.Contains(msg, oldEnv) {
		t.Errorf("ReadKey(%q) error = %q; must not contain %q", path, msg, oldEnv)
	}

	if leak != "" && strings.Contains(msg, leak) {
		t.Errorf("ReadKey(%q) error leaked file content", path)
	}
}

func TestReadKeyValid(t *testing.T) {
	t.Parallel()

	const keySize = 32

	path := filepath.Join(t.TempDir(), "valid.key")
	encoded := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("k"), keySize))

	err := os.WriteFile(path, []byte(encoded+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = encrypted.ReadKey(path)
	if err != nil {
		t.Fatalf("ReadKey(%q) unexpected error: %v", path, err)
	}
}
