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

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/encrypted"
)

const wrongLength, notBase64, openToOthers = "32 bytes", "isn't base64", "outside its owner and group"

// madeUpKey returns a made-up key, and the same in base64, as openssl rand -base64 32
// prints one.
func madeUpKey() ([]byte, string) {
	raw := bytes.Repeat([]byte("made-up!"), 4)

	return raw, base64.StdEncoding.EncodeToString(raw)
}

func writeKey(t *testing.T, content string, mode os.FileMode) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "key")

	err := os.WriteFile(path, []byte(content), mode)
	if err == nil {
		err = os.Chmod(path, mode) // The umask took bits away.
	}

	if err != nil {
		t.Fatal(err)
	}

	return path
}

// One line break at the end doesn't count, and a group can read the file.
func TestReadKey(t *testing.T) {
	t.Parallel()

	_, text := madeUpKey()

	for name, content := range map[string]string{
		"no line break": text, "LF": text + "\n", "CRLF": text + "\r\n",
	} {
		_, err := encrypted.ReadKey(writeKey(t, content, 0o440))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}

	link := filepath.Join(t.TempDir(), "link") // Kubernetes mounts a file as a link.

	err := os.Symlink(writeKey(t, text, 0o600), link)
	if err == nil {
		_, err = encrypted.ReadKey(link)
	}

	if err != nil {
		t.Errorf("a link: %v", err)
	}
}

func TestReadKeyRefuses(t *testing.T) {
	t.Parallel()

	madeUp, text := madeUpKey()
	missing := filepath.Join(t.TempDir(), "missing")
	short := base64.StdEncoding.EncodeToString(madeUp[1:])
	long := base64.StdEncoding.EncodeToString(append([]byte("x"), madeUp...))

	for name, test := range map[string]struct{ path, want string }{
		"missing":          {missing, "no such file"},
		"a folder":         {t.TempDir(), "it's a folder"},
		"empty":            {writeKey(t, "", 0o600), wrongLength},
		"31 bytes":         {writeKey(t, short, 0o600), wrongLength},
		"33 bytes":         {writeKey(t, long, 0o600), wrongLength},
		"a long file":      {writeKey(t, strings.Repeat(text, 100), 0o600), wrongLength},
		"not base64":       {writeKey(t, "!"+text[1:], 0o600), notBase64},
		"two line breaks":  {writeKey(t, text+"\n\n", 0o600), notBase64},
		"a split line":     {writeKey(t, text[:8]+"\n"+text[8:], 0o600), notBase64},
		"a space":          {writeKey(t, text+" ", 0o600), notBase64},
		"others can read":  {writeKey(t, text, 0o604), openToOthers},
		"others can write": {writeKey(t, text, 0o602), openToOthers},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := encrypted.ReadKey(test.path)
			if err == nil {
				t.Fatal("read the key")
			}

			message := err.Error()
			if !strings.Contains(message, "AFAKT_SECRET_KEY_FILE: "+test.path+": ") ||
				!strings.Contains(message, test.want) {
				t.Errorf("got %q, want the path and %q", message, test.want)
			}

			if strings.Contains(message, text[1:12]) || strings.Contains(message, "made-up!") {
				t.Errorf("the error has content of the file: %q", message)
			}
		})
	}
}
