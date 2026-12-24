// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle_test

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasebundle"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

// testdata/mirror is a TUF repository with an empty trusted root, signed once
// with a key that was thrown away. It expires in 2098, and
// testdata/expired-timestamp.json did in 2020.
func TestTrustedRoot(t *testing.T) {
	t.Parallel()

	anchor := must(os.ReadFile("testdata/mirror/root.json"))

	for title, test := range map[string]struct {
		saved, expired, want bool
	}{
		"unreachable, saved":   {saved: true, expired: false, want: true},
		"unreachable, expired": {saved: true, expired: true, want: false},
		"unreachable, none":    {saved: false, expired: false, want: false},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(testkit.FileServer("testdata/mirror"))
			t.Cleanup(server.Close)

			dir := t.TempDir()

			if test.saved {
				_, err := releasebundle.TrustedRoot(t.Context(), dir, server.URL, anchor)
				check(t, err)
			}

			server.Close()

			if test.expired {
				// The client saves each mirror in a folder named after its address.
				saved := strings.NewReplacer("http://", "", ":", "-").Replace(server.URL)
				old := must(os.ReadFile("testdata/expired-timestamp.json"))
				//nolint:gosec // The path is in the test's own folder.
				check(t, os.WriteFile(filepath.Join(dir, saved, "timestamp.json"), old, 0o600))
			}

			_, err := releasebundle.TrustedRoot(t.Context(), dir, server.URL, anchor)
			if (err == nil) != test.want {
				t.Fatalf("got %v, want success %v", err, test.want)
			}
		})
	}
}
