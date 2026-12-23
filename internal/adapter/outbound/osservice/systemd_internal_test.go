// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package osservice

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fake answers for the user manager and records the commands.
func fake(t *testing.T, fragment, linger string) (*Manager, *[]string) {
	t.Helper()

	calls := new([]string)
	run := func(_ context.Context, program string, args ...string) (string, error) {
		line := program + " " + strings.Join(args, " ")
		*calls = append(*calls, line)

		if strings.Contains(line, "FragmentPath") {
			return fragment, nil
		}

		return linger, nil
	}

	return &Manager{folder: t.TempDir(), run: run}, calls
}

func definition(change func(*Definition)) *Definition {
	base := &Definition{
		Name: "it", Command: []string{"/bin/true", `%"\`},
		EnvironmentFile: "/e%*", StopTimeout: time.Minute,
	}
	change(base)

	return base
}

func unchanged(*Definition) {}

func TestEnableKeepsProtectionsAndReportsLinger(t *testing.T) {
	t.Parallel()

	services, calls := fake(t, "", "no\n")

	err := services.Enable(t.Context(), definition(unchanged))
	if err == nil || !errors.Is(err, ErrNoLinger) || !strings.Contains(err.Error(), "sudo") {
		t.Fatalf("Enable = %v, want the command that turns linger on", err)
	}

	unit, err := os.ReadFile(filepath.Join(services.folder, "it.service"))
	for _, line := range []string{
		"NoNewPrivileges=yes", "PrivateTmp=yes", "ProtectSystem=strict", "Restart=always",
		"RestartSec=10s", "StartLimitIntervalSec=0", "KillMode=process", "TimeoutStopSec=60000ms", `EnvironmentFile=/e%%\*`,
		`ExecStart=:/bin/sh -c "exec \"$0\" \"$@\"" "/bin/true" "%%\"\\"`,
	} {
		if !strings.Contains(string(unit), "\n"+line+"\n") {
			t.Errorf("the unit lacks %s: %v\n%s", line, err, unit)
		}
	}

	if strings.Contains(strings.Join(*calls, "\n"), "\nsudo ") {
		t.Errorf("Enable ran sudo: %v", *calls)
	}
}

func TestForeignUnitsStayUntouched(t *testing.T) {
	t.Parallel()

	for _, other := range []string{"", "/etc/systemd/user/it.service"} {
		services, calls := fake(t, other, "yes")
		path := filepath.Join(services.folder, "it.service")
		written := os.WriteFile(path, []byte("theirs"), 0o600)

		for _, err := range []error{
			services.Enable(t.Context(), definition(unchanged)), services.Disable(t.Context(), "it"),
		} {
			if !errors.Is(err, ErrForeign) || !strings.HasSuffix(err.Error(), cmp.Or(other, path)) {
				t.Errorf("error = %v, want one that names the file", err)
			}
		}

		content, err := os.ReadFile(path) //nolint:gosec // The test wrote it.
		ran := strings.Count(strings.Join(*calls, "\n"), " show ") != len(*calls)

		if written != nil || string(content) != "theirs" || ran {
			t.Errorf("the unit changed to %q, %v, %v, after %v", content, written, err, *calls)
		}
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	services, _ := fake(t, "", "yes")
	for _, change := range []func(*Definition){
		func(d *Definition) { d.Name = "../it" },
		func(d *Definition) { d.Command = []string{"true"} },
		func(d *Definition) { d.EnvironmentFile = "relative" },
		func(d *Definition) { d.Command = []string{"/bin/true", "a\nExecStartPre=/bin/false"} },
		func(d *Definition) { d.StopTimeout = 0 },
	} {
		err := services.Enable(t.Context(), definition(change))
		if !errors.Is(err, ErrDefinition) {
			t.Errorf("Enable = %v, want ErrDefinition", err)
		}
	}

	err := services.Disable(t.Context(), "it")
	if !errors.Is(err, ErrNotInstalled) {
		t.Errorf("Disable = %v, want ErrNotInstalled", err)
	}
}

// Every character here means something in a unit file.
const odd = `%h ${HOME} "'\[1]*? ;`

// userManager returns the real manager, and skips the test where there's none.
func userManager(t *testing.T) (Manager, string) {
	t.Helper()

	created, err := New()
	if err != nil || created == nil {
		t.Skipf("no systemd user manager here: %v", err)

		return Manager{folder: "", run: nil}, ""
	}

	_, err = created.run(t.Context(), "systemctl", "--user", "show-environment")
	home, homeErr := os.UserHomeDir()

	if err != nil || homeErr != nil {
		t.Skipf("no systemd user manager here: %v, %v", err, homeErr)
	}

	return *created, home
}

func TestUserManager(t *testing.T) {
	t.Parallel()

	services, home := userManager(t)
	// Not under /tmp, which PrivateTmp hides from a service.
	folder, err := os.MkdirTemp(home, "osservice "+odd) //nolint:usetesting // As above.
	if err != nil {
		t.Fatal(err)
	}

	name := "osservice-test-" + strings.ToLower(rand.Text())
	path, environment, out := filepath.Join(folder, "program"), filepath.Join(folder, "env"),
		filepath.Join(folder, "out")

	t.Cleanup(func() {
		ctx := context.WithoutCancel(t.Context()) // The test's context has ended.
		_ = services.systemctl(ctx, "disable", "--now", name+".service")
		_ = errors.Join(os.Remove(services.folder+"/"+name+".service"), os.RemoveAll(folder))
		_ = services.systemctl(ctx, "daemon-reload")
	})

	//nolint:gosec // The service manager has to run the program.
	err = errors.Join(os.WriteFile(path, []byte("#!/bin/sh\necho \"$1|$WORD\" >\"$2\"\n"), 0o700),
		os.WriteFile(environment, []byte("WORD=read\n"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	err = services.Enable(t.Context(), &Definition{
		Name: name, Command: []string{path, odd, out}, EnvironmentFile: environment,
		StopTimeout: time.Minute,
	})

	if err != nil && !errors.Is(err, ErrNoLinger) {
		t.Fatal(err)
	}

	err = services.systemctl(t.Context(), "start", name+".service")

	time.Sleep(time.Second) // ast-grep-ignore: go-testing-024 -- The program runs outside the test.

	content, readErr := os.ReadFile(out) //nolint:gosec // The test chose the path.
	if err != nil || string(content) != odd+"|read\n" {
		t.Fatalf("start = %v; the program wrote %q, %v", err, content, readErr)
	}

	err = services.Disable(t.Context(), name)
	if err != nil {
		t.Fatal(err)
	}
}
