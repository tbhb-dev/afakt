// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/afakt"
)

func TestServerSocket(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afakt.toml")
	t.Setenv("AFAKT_CONFIG", file)

	_, client := afakt.New("dev", os.LookupEnv, nil)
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

	_, client = afakt.New("dev", os.LookupEnv, nil)

	_, err := client.LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}
}

// The server's variables don't change what a client does. Only macOS has a default
// socket, which the allowlist in one of them would take away.
func TestServerVariablesLeaveTheClient(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afakt.toml")

	err := os.WriteFile(file, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("AFAKT_CONFIG", file)
	t.Setenv("HOME", "/nobody") // Nothing listens below it.

	ask := func() string {
		_, client := afakt.New("dev", os.LookupEnv, nil)
		_, err := client.LLMProfiles(t.Context())

		return fmt.Sprint(err)
	}
	plain := ask()

	t.Setenv("AFAKT_SERVER_UNAUTHENTICATED_BINDS", "loopback")

	if got := ask(); got != plain {
		t.Errorf("got %q, want %q", got, plain)
	}
}
