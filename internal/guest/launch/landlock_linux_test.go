// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/launch"
)

// probeEnv makes the test binary the command that the launcher starts.
const probeEnv = "AFAKT_PROBE"

func TestMain(m *testing.M) {
	if os.Getenv(probeEnv) == "" {
		os.Exit(m.Run())
	}

	for _, step := range os.Args[1:] {
		verb, object, _ := strings.Cut(step, " ")

		result := "allowed"
		// Any other error means that Landlock let the call through.
		err := attempt(verb, object)
		if errors.Is(err, syscall.EACCES) ||
			errors.Is(err, syscall.EPERM) {
			result = "refused"
		}

		fmt.Println(step+":", result)
	}

	os.Exit(0)
}

func attempt(verb, object string) error {
	var err error

	switch verb {
	case "read":
		_, err = os.ReadDir(object)
	case "write":
		//nolint:gosec // The test's own path.
		err = os.WriteFile(object, nil, 0o600)
	case "signal":
		err = syscall.Kill(os.Getppid(), 0) // The test, outside the rules.
	// The probe ends at once, which closes both.
	case "connect":
		_, err = new(net.Dialer).DialContext(context.Background(), "tcp4", "127.0.0.1:"+object)
	case "listen":
		_, err = new(net.ListenConfig).Listen(context.Background(), "tcp4", "127.0.0.1:"+object)
	}

	return err //nolint:wrapcheck // The caller looks at the number alone.
}

func TestLandlock(t *testing.T) {
	t.Parallel()

	for _, rules := range []string{launch.RulesLaunch, launch.RulesWide} {
		t.Run(rules, func(t *testing.T) {
			t.Parallel()
			testRules(t, rules)
		})
	}
}

func testRules(t *testing.T, rules string) {
	t.Helper()

	self, err := os.Executable()
	if err == nil {
		self, err = filepath.EvalSymlinks(self)
	}

	home, homeErr := filepath.EvalSymlinks(t.TempDir())
	linked := home + "-link"

	err = errors.Join(err, homeErr, os.Symlink("/var/log", linked))
	if err != nil {
		t.Fatal(err)
	}

	// Each step with what the rules make of it. The guest listens on 15001.
	want := []string{
		"write " + home + "/file: allowed",
		"write /tmp/afakt-" + filepath.Base(home) + ": allowed",
		"write /dev/null: allowed",
		"read /usr: allowed",
		map[string]string{
			launch.RulesLaunch: "read /var/log: refused",
			launch.RulesWide:   "read /var/log: allowed",
		}[rules],
		"signal parent: refused",
		"connect 443: allowed",
		"connect 1234: refused",
		"connect 15001: refused",
		"listen 0: allowed",
		"listen 9229: allowed",
		"listen 6006: refused",
	}
	command := append(make([]string, 0, len(want)+1), self)

	for _, line := range want {
		step, _, _ := strings.Cut(line, ":")
		command = append(command, step)
	}

	var limits launch.Landlock

	// A link only takes away the rule of a folder that is read.
	limits.Rules, limits.Home = rules, home
	limits.ReadPaths = []string{filepath.Dir(self), linked, "/none"}

	data, err := json.Marshal(launch.Request{Dir: "/", Command: command, Landlock: &limits})
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), launcher(), string(data)) //nolint:gosec // Built here.
	// Go listens with MPTCP where the kernel has it, and Landlock's port rules
	// cover TCP only, which is all that the guest's kernel has.
	cmd.Env = []string{probeEnv + "=1", "GODEBUG=multipathtcp=0"}

	code, stdout, stderr := run(t, cmd)
	if code != 0 || stdout != strings.Join(want, "\n")+"\n" {
		t.Errorf("exit code %d with %q and\n%s\nwant %q", code, stderr, stdout, want)
	}
}
