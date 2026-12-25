// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerSocket(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afakt.toml")
	t.Setenv("AFAKT_CONFIG", file)

	client := newServer("dev")
	// The client names the path that it refuses. It has it from the first read.
	for _, content := range []string{"[server]\nsocket = 'relative'\n", "broken"} {
		err := os.WriteFile(file, []byte(content), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		_, err = client.LLMProfiles(t.Context())
		if err == nil || !strings.Contains(err.Error(), `"relative"`) {
			t.Fatalf("got %v, want the socket of the configuration", err)
		}
	}

	_, err := newServer("dev").LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}
}
