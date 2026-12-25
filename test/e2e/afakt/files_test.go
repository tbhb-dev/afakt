// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Somebody moves each of the server's files away and back. The server goes on all the time,
// and says whether it has its files. Only the real timer shows that the log needs no
// request, so the test takes 15 seconds.
func TestServerMissesFiles(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	folder := shortFolder(t)
	binary := testkit.Binary(t, os.Getenv("AFAKT_SERVER_TEST_BINARY"))
	cmd := serverCommand(ctx, binary, folder, "0")
	healthy, lost := serverFiles(t, cmd, folder)

	log, err := os.Create(filepath.Join(folder, "log")) // #nosec G304 -- The test's own.
	requireOK(t, err)

	cmd.Stderr = log
	requireOK(t, cmd.Start())
	t.Cleanup(func() {
		cancel()

		_ = cmd.Wait() // It reports the kill.
		_ = log.Close()
	})

	address := awaitLog(ctx, t, log.Name(), `"address":"(127\.0\.0\.1:\d+)"`)
	expect := func(when, want string) {
		t.Helper()

		body, err := testkit.Get(ctx, address, "/readyz")
		notReady := err != nil && strings.Contains(err.Error(), " 503 ")

		if body != want || notReady != (want != healthy) {
			t.Errorf("%s: want %s, got %s, %v", when, want, body, err)
		}
	}

	for index, file := range lost {
		path, name := file[0], filepath.Base(file[0])

		expect("with "+name, healthy)
		requireOK(t, os.Rename(path, path+".away"))

		if index == 0 {
			awaitLog(ctx, t, log.Name(), `"fault":"(server-folder-deleted)","subject":"`+name+
				`".*so stop the server and start it again"`)
		}

		expect("without "+name, file[1])
		requireOK(t, os.Rename(path+".away", path))
		expect("again with "+name, healthy)
	}
}

// awaitLog returns what the pattern's group matches in the log, once it's there.
func awaitLog(ctx context.Context, t *testing.T, path, pattern string) string {
	t.Helper()

	for ctx.Err() == nil {
		text, _ := os.ReadFile(path) // #nosec G304 -- The test's own.

		found := regexp.MustCompile(pattern).FindSubmatch(text)
		if found != nil {
			return string(found[1])
		}

		<-time.After(10 * time.Millisecond) // Only the file says that it's there.
	}

	t.Fatalf("the log never had %s", pattern)

	return ""
}

// serverFiles returns what /readyz answers when all is well, and what it answers without each
// of the files. The first one is a file that every system can move.
func serverFiles(t *testing.T, cmd *exec.Cmd, folder string) (string, [][2]string) {
	t.Helper()

	database := filepath.Join(folder, "run", "server.db")

	// Nobody can move an open database there, and the test's folder is too long for a socket.
	if isWindows {
		return `{"database":true}`, [][2]string{{database + ".lock", `{"database":false}`}}
	}

	const noDatabase = `{"database":false,"socket":true}`

	config, socket := filepath.Join(folder, "afakt.toml"), filepath.Join(folder, "s")
	text := "[server]\nsocket = " + strconv.Quote(socket) + "\n"

	requireOK(t, os.WriteFile(config, []byte(text), 0o600))

	cmd.Env = append(cmd.Env, "AFAKT_CONFIG="+config)

	return `{"database":true,"socket":true}`, [][2]string{
		{database + ".lock", noDatabase},
		{database, noDatabase},
		{socket, `{"database":true,"socket":false}`},
	}
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
