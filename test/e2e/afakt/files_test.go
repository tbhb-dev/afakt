// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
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
	t.Cleanup(func() { cancel(); _ = cmd.Wait(); _ = log.Close() }) // Wait reports the kill.

	address := awaitLog(ctx, t, log.Name(), `"address":"(127\.0\.0\.1:\d+)"`)
	healthy, lost = addModelSocket(t, folder, healthy, lost)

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

		requireOK(t, os.Rename(path, path+".away"))

		if index == 0 {
			awaitLog(ctx, t, log.Name(), `"subject":"`+name+`".*(stop the server and start it)`)
		}

		expect("without "+name, file[1])
		requireOK(t, os.Rename(path+".away", path))
		expect("with "+name, healthy)
	}
}

// awaitLog returns what the pattern's group matches in the log, once it's there.
func awaitLog(ctx context.Context, t *testing.T, path, pattern string) string {
	t.Helper()

	for ctx.Err() == nil {
		text, _ := os.ReadFile(path) // #nosec G304 -- The test's own.

		if found := regexp.MustCompile(pattern).FindSubmatch(text); found != nil {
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

	config, socket := filepath.Join(folder, "afakt.toml"), filepath.Join(folder, "s")

	requireOK(t, os.WriteFile(config, fmt.Appendf(nil, "[server]\nsocket = %q\n", socket), 0o600))

	cmd.Env = append(cmd.Env, "AFAKT_CONFIG="+config)

	const noDatabase = `{"database":false,"socket":true}`

	return `{"database":true,"socket":true}`, [][2]string{
		{database + ".lock", noDatabase},
		{database, noDatabase},
		{socket, `{"database":true,"socket":false}`},
	}
}

func addModelSocket(
	t *testing.T, folder, healthy string, lost [][2]string,
) (string, [][2]string) {
	t.Helper()

	if isWindows {
		return healthy, lost
	}

	link := filepath.Join(folder, "run", "link.sock")

	_, err := os.Stat(link)
	if isDarwin {
		requireOK(t, err)
	}

	if err != nil {
		return healthy, lost
	}

	healthy = `{"database":true,"model_socket":true,"socket":true}`

	for i := range lost {
		lost[i][1] = strings.Replace(
			lost[i][1], `"socket":`, `"model_socket":true,"socket":`, 1,
		)
	}

	return healthy, append(lost, [2]string{
		link, `{"database":true,"model_socket":false,"socket":true}`,
	})
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}
