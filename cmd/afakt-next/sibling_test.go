// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

func TestMain(m *testing.M) { testutil.ProgramMain(m, main) }

// The hint about a lost secret names the af-next beside the running afakt-next, quoted, so
// that a pasted one runs without that program on the path.
func TestWorkloadHintNamesTheSibling(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	own, sibling := testutil.InstallTestProgram(t, e2eProgram, "af-next")

	for _, format := range []string{"--plain", "--json"} {
		standIn := new(standInServer)
		standIn.loseAnswer = true
		socket := serve(t, shortName, standIn)
		hint := shellword.Program(sibling) + " --socket " + shellword.Quote(socket) +
			" workload create --image IMAGE --github-token work"

		_, stderr := testutil.FailTestProgram(t, "made-up-value", own,
			socketOption, socket, "secret", "create", "github-token", "work", format)

		if format == "--plain" {
			if !strings.HasSuffix(stderr, "use the secret: "+hint+"\n") {
				t.Errorf("text %q lacks %q", stderr, hint)
			}

			continue
		}

		var failure struct {
			Message string `json:"message"`
			Hint    string `json:"hint"`
		}

		err := json.Unmarshal([]byte(stderr), &failure)
		if err != nil {
			t.Fatalf("%v in %q", err, stderr)
		}

		if !strings.HasSuffix(failure.Message, "use the secret: "+hint) || failure.Hint != hint {
			t.Errorf("message %q, hint %q, want %q", failure.Message, failure.Hint, hint)
		}
	}
}
