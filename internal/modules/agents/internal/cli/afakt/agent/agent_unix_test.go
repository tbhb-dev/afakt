// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

package agent_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/creack/pty"
)

// A terminal shows what it would obey as text, from both streams of the agent and with
// both commands.
func TestTerminal(t *testing.T) {
	t.Parallel()

	const (
		hostile = "\x1b]52;c;aGk=\a\x1b[31mred\x1b[0m \u202etext\n"
		visible = `\x1b]52;c;aGk=\a` + "\x1b[31mred\x1b[0m " + `\u202etext` + "\r\n"
	)

	server := new(standIn)
	server.read = func(writer http.ResponseWriter, _ int) {
		ended(writer, succeeded, "out "+hostile, "err "+hostile)
	}
	address := serve(t, server)

	for _, args := range [][]string{
		launch("--wait", "--plain", "-p", "x"), asks(launchID, "--plain"),
	} {
		terminal, user, err := pty.Open()
		if err != nil {
			t.Fatal(err)
		}

		got := make(chan string, 1)

		go func() {
			data, _ := io.ReadAll(terminal)
			got <- string(data)
		}()

		command := line{
			address: address, stdin: strings.NewReader(""), out: user, errOut: user, env: nil,
		}.root(args)
		code := status(t.Context(), command)

		err = user.Close()
		if err != nil {
			t.Fatal(err)
		}

		shown := <-got
		_ = terminal.Close()

		if code != 0 || !strings.Contains(shown, "out "+visible+"err "+visible) ||
			strings.Contains(shown, "\x1b]52") || strings.ContainsRune(shown, '\u202e') {
			t.Errorf(
				"%v: status %d, %q, want %q",
				args,
				code,
				shown,
				"out "+visible+"err "+visible,
			)
		}
	}
}
