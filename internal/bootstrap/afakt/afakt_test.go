// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/bootstrap/afakt"
)

func TestServerSocket(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afakt.toml")
	t.Setenv("AFAKT_CONFIG", file)

	_, client := afakt.New("dev", os.LookupEnv, nil, false)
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

	_, client = afakt.New("dev", os.LookupEnv, nil, false)

	_, err := client.LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}
}
