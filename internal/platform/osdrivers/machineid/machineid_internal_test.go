// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package machineid

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	t.Parallel()

	const source = "/test/source"

	got, err := normalize("  A1B2C3D4-E5F6-7890-ABCD-EF0123456789 \r\n", source)
	if err != nil || got != "a1b2c3d4-e5f6-7890-abcd-ef0123456789" {
		t.Errorf("valid: got (%q, %v)", got, err)
	}

	for name, raw := range map[string]string{
		"empty": "", "whitespace": " \t\n ", "internal space": "abcd ef01",
		"uninitialized": "uninitialized\n", "uninitialized caps": "UNINITIALIZED",
		"all zero hex":  "00000000000000000000000000000000\n",
		"all zero uuid": "00000000-0000-0000-0000-000000000000",
	} {
		value, normErr := normalize(raw, source)
		if value != "" || !errors.Is(normErr, ErrUnavailable) ||
			!strings.Contains(normErr.Error(), source) {
			t.Errorf("%s: got (%q, %v)", name, value, normErr)
		}
	}
}

func writeIDFile(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadFilesFallback(t *testing.T) {
	t.Parallel()

	const want = "abcdef0123456789abcdef0123456789"

	dir := t.TempDir()
	primary, fallback := filepath.Join(dir, "etc"), filepath.Join(dir, "dbus")
	writeIDFile(t, fallback, "  ABCDEF0123456789ABCDEF0123456789 \n")

	for name, bad := range map[string]string{
		"missing": "", "empty": "   \n", "uninitialized": "uninitialized\n",
		"all zeros": "00000000000000000000000000000000\n",
	} {
		if bad == "" {
			_ = os.Remove(primary)
		} else {
			writeIDFile(t, primary, bad)
		}

		got, err := readFiles([]string{primary, fallback})
		if err != nil || got != want {
			t.Errorf("%s primary fallback: got (%q, %v)", name, got, err)
		}
	}

	writeIDFile(t, fallback, "uninitialized\n")

	// One file that can't be read and one that's invalid make both kinds of reason.
	_ = os.Remove(primary)

	got, err := readFiles([]string{primary, fallback})
	if got != "" || !errors.Is(err, ErrUnavailable) {
		t.Fatalf("both invalid: got (%q, %v)", got, err)
	}

	for _, once := range []string{ErrUnavailable.Error(), primary, fallback} {
		if strings.Count(err.Error(), once) != 1 {
			t.Errorf("%q isn't once in %q", once, err)
		}
	}
}
