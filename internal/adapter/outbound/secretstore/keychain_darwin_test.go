// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

//nolint:testpackage // One test writes an item that Put can't, and reads statuses.
package secretstore

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/domain/port"
)

const (
	// canaryEnv names, inside the sandbox, a file that the sandbox refuses.
	canaryEnv = "AFAKT_KEYCHAIN_CANARY"
	// emptyHomeEnv marks a process that runs without test.keychain.
	emptyHomeEnv = "AFAKT_KEYCHAIN_EMPTY_HOME"
	password     = "made-up"
)

// errortype can't tell how these two are used otherwise.
var (
	_ error = syscall.Errno(0)
	_ error = (*exec.ExitError)(nil)
)

// testKeychain is the path of the keychain that the tests share.
var testKeychain string //nolint:gochecknoglobals // TestMain sets it once.

// TestMain keeps the tests away from the person's keychains. It runs this binary
// again in a sandbox that refuses them, with a home folder of its own, where
// macOS keeps the search list and the default keychain.
func TestMain(m *testing.M) {
	code, err := protected(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "keychain tests:", err)

		code = 1
	}

	os.Exit(code)
}

// protected runs the tests if this process is in the sandbox, and otherwise
// starts one that is. It returns the exit status.
func protected(m *testing.M) (int, error) {
	canary := os.Getenv(canaryEnv)
	if canary == "" {
		return sandboxed()
	}

	// Nothing touches a keychain before the sandbox proves that it's there.
	_, err := os.Open(canary) // #nosec G304 G703 -- The parent's own file.
	if !errors.Is(err, syscall.EPERM) {
		return 0, fmt.Errorf("the sandbox doesn't refuse %s: %v", canary, err)
	}

	if os.Getenv(emptyHomeEnv) != "" {
		return m.Run(), nil
	}

	err = setUp()
	if err != nil {
		return 0, err
	}

	code := m.Run()
	_, err = security(context.Background(), "delete-keychain", testKeychain)

	return code, err
}

// sandboxed runs this binary again below sandbox-exec, which its own children
// inherit. The sandbox refuses the keychains and the keychain settings of every
// real home, and kills a process that reaches for the data protection keychain.
func sandboxed() (int, error) {
	homes, err := realHomes()
	if err != nil {
		return 0, err
	}

	// TMPDIR can be inside a real home, as Bazel's is.
	root, err := os.MkdirTemp("/tmp", "afakt-keychain-") //nolint:usetesting // See above.
	if err != nil {
		return 0, err
	}

	defer func() { _ = os.RemoveAll(root) }()

	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return 0, err
	}

	temporary, canary := filepath.Join(root, "home"), filepath.Join(root, "canary")
	profile := `(version 1)
(allow default)
(deny mach-lookup (global-name "com.apple.securityd.xpc") (with send-signal SIGKILL))
(deny file* (literal (param "CANARY")))
`
	args := []string{"-D", "CANARY=" + canary}

	for i, home := range homes {
		if rel, err := filepath.Rel(home, root); err == nil && filepath.IsLocal(rel) {
			return 0, fmt.Errorf("the temporary folder %s is inside the home folder %s", root, home)
		}

		keychains, settings := fmt.Sprintf("KEYCHAINS%d", i), fmt.Sprintf("SETTINGS%d", i)
		profile += fmt.Sprintf(
			"(deny file* (subpath (param %q)) (literal (param %q)))\n",
			keychains,
			settings,
		)
		library := filepath.Join(home, "Library")
		args = append(args,
			"-D", keychains+"="+filepath.Join(library, "Keychains"),
			"-D", settings+"="+filepath.Join(library, "Preferences", "com.apple.security.plist"))
	}

	self, err := os.Executable()
	if err != nil {
		return 0, err
	}

	err = errors.Join(
		os.MkdirAll(filepath.Join(temporary, "Library", "Preferences"), 0o700),
		os.WriteFile(canary, nil, 0o600),
	)
	if err != nil {
		return 0, err
	}

	args = append(append(args, "-p", profile, self), os.Args[1:]...)
	// #nosec G204 G702 -- This test binary, with its own arguments.
	cmd := exec.CommandContext(context.Background(), "/usr/bin/sandbox-exec", args...)
	cmd.Env = append(os.Environ(), "HOME="+temporary, canaryEnv+"="+canary)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()

	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.Exited() {
		return exit.ExitCode(), nil
	}

	return 0, err
}

// realHomes returns the account's home folder, and HOME if it differs, both
// without symbolic links.
func realHomes() ([]string, error) {
	account, err := user.Current()
	if err != nil {
		return nil, err
	}

	dirs := []string{account.HomeDir}
	if home := os.Getenv("HOME"); home != "" && home != account.HomeDir {
		dirs = append(dirs, home)
	}

	for i, dir := range dirs {
		dirs[i], err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, err
		}

		if !filepath.IsAbs(dirs[i]) || dirs[i] == "/" {
			return nil, fmt.Errorf("can't protect the home folder %q", dir)
		}
	}

	return dirs, nil
}

// setUp makes test.keychain the only keychain of the temporary home, turns
// prompts off, and checks that the keychain locks and opens.
func setUp() error {
	ctx := context.Background()
	testKeychain = filepath.Join(os.Getenv("HOME"), "test.keychain")

	for _, args := range [][]string{
		{"create-keychain", "-p", password, testKeychain},
		{"default-keychain", "-d", "user", "-s", testKeychain},
		{"list-keychains", "-d", "user", "-s", testKeychain},
		{"set-keychain-settings", testKeychain}, // no lock on sleep or after a time
	} {
		_, err := security(ctx, args[0], args[1:]...)
		if err != nil {
			return err
		}
	}

	err := forbidPrompts()
	if err != nil {
		return err
	}

	for _, command := range []string{"default-keychain", "list-keychains"} {
		out, err := security(ctx, command, "-d", "user")
		if err != nil || strings.TrimSpace(out) != `"`+testKeychain+`"` {
			return fmt.Errorf("%s = %q, %w", command, out, err)
		}
	}

	store := NewKeychain(testKeychain)

	_, err = security(ctx, "lock-keychain", testKeychain)
	if err != nil {
		return err
	}

	_, err = store.Status(ctx)
	if !errors.Is(err, port.ErrSecretStoreLocked) {
		return fmt.Errorf("status of the locked keychain = %v", err)
	}

	_, err = security(ctx, "unlock-keychain", "-p", password, testKeychain)
	if err != nil {
		return err
	}

	_, err = store.Status(ctx)

	return err
}

// security manages the test's own keychain. It never gets a secret's value.
func security(ctx context.Context, command string, args ...string) (string, error) {
	// #nosec G204 -- The test's own arguments.
	cmd := exec.CommandContext(ctx, "/usr/bin/security", append([]string{command}, args...)...)

	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("security %s: %w: %s", command, err, out)
	}

	return string(out), nil
}

// manage runs security for one case.
func manage(t *testing.T, command string, args ...string) {
	t.Helper()

	// A cleanup runs after t.Context ends.
	_, err := security(context.WithoutCancel(t.Context()), command, args...)
	if err != nil {
		t.Fatal(err)
	}
}

// One keychain for all cases shows that each one deletes its items.
func TestKeychain(t *testing.T) { //nolint:paralleltest // The tests share one keychain.
	secretstoretest.Run(t, func(*testing.T) secretstoretest.Fixture {
		return secretstoretest.Fixture{
			Store: NewKeychain(testKeychain),
			Lock: func(t *testing.T) {
				t.Helper()
				manage(t, "lock-keychain", testKeychain)
			},
			Unlock: func(t *testing.T) {
				t.Helper()
				manage(t, "unlock-keychain", "-p", password, testKeychain)
			},
		}
	})
}

func TestKeychainUnanswered(t *testing.T) { //nolint:paralleltest // The tests share one keychain.
	store := NewKeychain(testKeychain)
	store.limit = 100 * time.Millisecond

	// A call that waits, as one behind a window does.
	release := make(chan struct{})
	defer close(release)

	_, err := call(t.Context(), store, func(keychainRef) (struct{}, error) {
		<-release

		return struct{}{}, nil
	})
	if !errors.Is(err, port.ErrSecretStoreLocked) {
		t.Fatalf("call = %v, want locked", err)
	}
}

func TestKeychainForeignItem(t *testing.T) { //nolint:paralleltest // The tests share one keychain.
	store := NewKeychain(testKeychain)
	key := port.SecretKey("deployment", "secret", 1)
	other := port.SecretKey("deployment", "secret", 2)

	t.Cleanup(func() {
		err := store.Delete(context.WithoutCancel(t.Context()), key)
		if err != nil {
			t.Errorf("Delete = %v", err)
		}
	})

	// The item of one key, stored under another.
	err := store.add(t.Context(), key, []byte(other+"\x00made-up"))
	if err != nil {
		t.Fatal(err)
	}

	value, err := store.Get(t.Context(), key)
	if !errors.Is(err, port.ErrSecretStoreDenied) || value != nil {
		t.Fatalf("Get = %d bytes, %v, want denied", len(value), err)
	}
}

// The case runs in a process of its own, with an empty home folder and without
// test.keychain.
func TestKeychainMissing(t *testing.T) {
	t.Parallel()

	if os.Getenv(emptyHomeEnv) == "" {
		runWithEmptyHome(t)

		return
	}

	err := forbidPrompts()
	if err != nil {
		t.Fatal(err)
	}

	store := NewKeychain(filepath.Join(t.TempDir(), "absent.keychain"))

	_, err = store.Get(t.Context(), port.SecretKey("deployment", "secret", 1))
	if !errors.Is(err, port.ErrSecretStoreUnavailable) {
		t.Fatalf("Get = %v, want unavailable", err)
	}
}

// runWithEmptyHome runs the calling test again in a new process.
func runWithEmptyHome(t *testing.T) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// #nosec G204 G702 -- This test binary.
	cmd := exec.CommandContext(t.Context(), self, "-test.run=^"+t.Name()+"$", "-test.v")
	// Bazel's filter and shards would choose other tests.
	cmd.Env = append(os.Environ(), "HOME="+t.TempDir(), emptyHomeEnv+"=true",
		"TESTBRIDGE_TEST_ONLY=", "TEST_TOTAL_SHARDS=")

	// A name that matches no test exits 0 too.
	out, err := cmd.CombinedOutput()
	if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()+" ") {
		t.Fatalf("%v: %s", err, out)
	}
}

func TestKeychainStatusErrors(t *testing.T) {
	t.Parallel()

	for code, want := range map[int32]error{
		0:      nil,
		-128:   port.ErrSecretStoreDenied,      // errSecUserCanceled
		-25244: port.ErrSecretStoreDenied,      // errSecInvalidOwnerEdit
		-25291: port.ErrSecretStoreUnavailable, // errSecNotAvailable
		-25293: port.ErrSecretStoreDenied,      // errSecAuthFailed
		-25299: port.ErrSecretExists,
		-25300: port.ErrSecretNotFound,
		-25308: port.ErrSecretStoreDenied, // errSecInteractionNotAllowed
	} {
		if err := status(code); !errors.Is(err, want) {
			t.Errorf("status(%d) = %v, want %v", code, err, want)
		}
	}
}
