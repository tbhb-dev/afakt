// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli/shellword"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

func TestMain(m *testing.M) { testutil.ProgramMain(m, main) }

// The hints about an image token name the afakt-next beside the running af-next, quoted, so
// that a pasted one runs without that program on the path.
func TestImageTokenHintsNameTheSibling(t *testing.T) {
	t.Parallel()
	skipWhileCallersAreRefused(t)

	own, sibling := testutil.InstallTestProgram(t, remoteProgram, "afakt-next")

	for reason, said := range map[string]string{
		"ImageTokenMissing": "the server has no usable token. Store one with ",
		"ImageTokenRefused": "the registry refuses the token. Store another with ",
	} {
		socket := serve(t, http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
			writeJSONResp(writer, http.StatusOK, map[string]any{
				"launchID": e2eLaunchID, "outcome": "Failed", "reason": reason,
				"message": said + "afakt-next secret create github-packages-token NAME",
			})
		}))
		hint := shellword.Program(sibling) + " --socket " + shellword.Quote(socket) +
			" secret create github-packages-token NAME"
		args := []string{socketOption, socket, agentWord, "result", e2eLaunchID}

		_, text := testutil.FailTestProgram(t, "", own, args...)
		if !strings.Contains(text, said+hint+".") {
			t.Errorf("%s: text %q lacks %q", reason, text, hint)
		}

		stdout, stderr := testutil.FailTestProgram(t, "", own, append(args, testJSONFlag)...)

		var (
			result struct {
				Launch struct {
					Message string `json:"message"`
				} `json:"launch"`
			}
			failure struct {
				Message string `json:"message"`
				Hint    string `json:"hint"`
			}
		)

		err := json.Unmarshal([]byte(stdout), &result)
		if err != nil {
			t.Fatalf("%s: %v in %q", reason, err, stdout)
		}

		err = json.Unmarshal([]byte(stderr), &failure)
		if err != nil {
			t.Fatalf("%s: %v in %q", reason, err, stderr)
		}

		if result.Launch.Message != said+hint || !strings.Contains(failure.Message, said+hint) ||
			failure.Hint != hint {
			t.Errorf("%s: launch %q, error %q, hint %q, want %q",
				reason, result.Launch.Message, failure.Message, failure.Hint, hint)
		}
	}
}
