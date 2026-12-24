// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, path, content string) {
	t.Helper()

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func TestServerSocket(t *testing.T) {
	dir := t.TempDir()
	socket, file := filepath.Join(dir, "socket"), filepath.Join(dir, "afakt.toml")

	t.Setenv("AFAKT_CONFIG", file)
	write(t, file, "[server]\nsocket = '"+socket+"'\n")
	write(t, socket, "")

	client := newServer()
	// The client refuses a file that isn't a socket, and names its path.
	for range 2 {
		_, err := client.LLMProfiles(t.Context())
		if err == nil || !strings.Contains(err.Error(), socket) {
			t.Fatalf("got %v, want the socket from the first read of the configuration", err)
		}

		write(t, file, "broken")
	}

	_, err := newServer().LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}

	build := BuildInfo{Version: "dev"}
	if code := Main(t.Context(), build, []string{"version"}, io.Discard, io.Discard); code != 0 {
		t.Errorf("afakt version ends with %d for a broken configuration", code)
	}
}
