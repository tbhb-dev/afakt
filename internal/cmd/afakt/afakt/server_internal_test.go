// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/cliprompt"
)

// Commands end with status 2 after a cancel, and name the limit by its code.
func TestPromptErrors(t *testing.T) {
	t.Parallel()

	_, canceled := errors.AsType[*cmdutil.CancelError](promptError(cliprompt.ErrCanceled))

	code, _ := cmdutil.ErrorCode(promptError(cliprompt.ErrTooLong))
	if !canceled || code != "secret-too-large" || promptError(nil) != nil {
		t.Errorf("canceled %t, code %q", canceled, code)
	}
}

func TestServerSocket(t *testing.T) {
	file := filepath.Join(t.TempDir(), "afakt.toml")
	t.Setenv("AFAKT_CONFIG", file)

	client := newServer()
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

	_, err := newServer().LLMProfiles(t.Context())
	if err == nil || !strings.Contains(err.Error(), "config file") {
		t.Errorf("got %v, want the broken configuration", err)
	}
}
