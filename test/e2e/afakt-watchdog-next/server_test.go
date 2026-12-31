// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdognext_test

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"syscall"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/platform/stackdump"
	"go.tbhb.dev/afakt/internal/platform/testutil"
)

// Far more than a dump takes, for a busy machine.
const dumpLimit = time.Minute

// newServer gives the scripts the new server: the built program in SERVER, a data folder
// for it in DATA, and commands that ask the one that runs in the background.
func newServer(t *testing.T, params *testscript.Params) {
	t.Helper()

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BINARY"))
	setup := params.Setup
	params.Setup = func(env *testscript.Env) error {
		folder, err := dataFolder()
		if err != nil {
			return err
		}

		env.Defer(func() { _ = os.RemoveAll(folder) })
		env.Setenv("SERVER", binary)
		env.Setenv("DATA", folder)

		return setup(env)
	}

	params.Cmds["health"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 1 {
			script.Fatalf("usage: health address")

			return // For the nil analyzer.
		}

		pid := strconv.Itoa(background(script).Pid)
		script.Setenv("PID", pid)

		answer, err := testutil.Get(t.Context(), args[0], "/healthz")
		script.Check(err)

		_, err = fmt.Fprint(script.Stdout(), answer)
		script.Check(err)
	}
	params.Cmds["quit"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 0 {
			script.Fatalf("usage: quit")
		}

		script.Check(background(script).Signal(syscall.SIGQUIT))
	}
	params.Cmds["awaitdump"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 1 {
			script.Fatalf("usage: awaitdump folder")

			return // For the nil analyzer.
		}

		script.Setenv("DUMP", awaitDump(script, script.MkAbs(args[0])))
	}
}

// dataFolder returns a new folder whose path is short enough for the server's sockets,
// which a path below the test's temp folder isn't on every system.
func dataFolder() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "wd")
	if errors.Is(err, os.ErrNotExist) { // Windows has no such folder of its own.
		folder, err = os.MkdirTemp(os.TempDir(), "wd")
	}

	return folder, errors.Join(err)
}

// background returns the process that the script started in the background.
func background(script *testscript.TestScript) *os.Process {
	commands := script.BackgroundCmds()
	if len(commands) != 1 || commands[0].Process == nil {
		script.Fatalf("no server runs in the background")

		return nil // For the nil analyzer.
	}

	return commands[0].Process
}

// awaitDump waits until the folder has a stack dump, and returns its name.
func awaitDump(script *testscript.TestScript, folder string) string {
	for start := time.Now(); ; <-time.After(10 * time.Millisecond) {
		name := stackdump.Folder(folder).Newest(time.Time{})
		if name != "" {
			return name
		}

		if time.Since(start) > dumpLimit {
			script.Fatalf("no stack dump")
		}
	}
}
