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

func TestServerSocket(t *testing.T) {
	dir := t.TempDir()
	socket, file := filepath.Join(dir, "socket"), filepath.Join(dir, "afakt.toml")

	t.Setenv("AFAKT_CONFIG", file)

	// The client refuses a file that isn't a socket, and names its path.
	for path, content := range map[string]string{
		socket: "", file: "[server]\nsocket = '" + socket + "'\n",
	} {
		err := os.WriteFile(path, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	client := newServer()

	_, err := client.LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), socket) {
		t.Fatalf("got %v, want the socket of the configuration", err)
	}

	err = os.WriteFile(file, []byte("broken"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), socket) {
		t.Errorf("got %v, want the socket from the first read", err)
	}

	_, err = newServer().LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}

	code := Main(t.Context(), BuildInfo{Version: "dev"}, []string{"version"}, io.Discard, io.Discard)
	if code != 0 {
		t.Errorf("afakt version ends with %d for a broken configuration", code)
	}
}
