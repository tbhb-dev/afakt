// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/releasebundle"
	"go.tbhb.dev/afakt/internal/platform/testutil"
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

			server := httptest.NewServer(testutil.FileServer("testdata/mirror"))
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

// A download that fails names its server, and nothing of a redirect's query.
func TestTrustedRootNamesHost(t *testing.T) {
	t.Parallel()

	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()

	for want, handler := range map[string]http.HandlerFunc{
		"": func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set("Content-Length", "100")
			_, _ = io.WriteString(writer, "x")
		},
		`Get "` + strings.TrimPrefix(gone.URL, "http://") + `"`: http.RedirectHandler(
			gone.URL+"/path?sig=secret", http.StatusFound,
		).ServeHTTP,
	} {
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)

		if want == "" {
			want = strings.TrimPrefix(server.URL, "http://") + ": unexpected EOF"
		}

		anchor := must(os.ReadFile("testdata/mirror/root.json"))

		_, err := releasebundle.TrustedRoot(t.Context(), t.TempDir(), server.URL, anchor)
		if err == nil || !strings.Contains(err.Error(), want) ||
			strings.Contains(err.Error(), "secret") {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}
