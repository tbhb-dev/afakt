// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// Package hostile_test runs a stand-in for a hypervisor that an attacker
// controls, first unconfined and then under the hypervisor launcher.
package hostile_test

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

const inSandbox = "confined"

// confined is the full list of results that the sandbox must produce, as the
// names for each outcome. Without the sandbox, every name must succeed.
func confined() map[string]string {
	const refused = "operation not permitted"

	outcomes := map[string]string{
		// The controls show that the program runs, with the right paths.
		succeeded: "control-write-own-disk control-create-in-own-sockets " +
			"control-start-itself control-write-program",
		// It also has no shell. The IPC namespace alone hides the shared memory.
		"no such file or directory": "read-other-disk write-other-disk read-worker-settings " +
			"write-worker-settings connect-other-control connect-worker connect-user-bus " +
			"start-shell-by-path start-shell-by-descriptor find-outside-shared-memory",
		"read-only file system": "write-image create-in-root create-in-dev",
		// Landlock alone: the program can see each of these.
		"permission denied": "read-launcher create-in-own-disks rename-own-disk remove-own-disk " +
			"list-processes start-written-program-by-path start-written-program-by-descriptor " +
			// Not Landlock alone: AppArmor's bubblewrap profile refuses these too.
			"start-memory-program-by-path start-memory-program-by-descriptor",
		// Seccomp, with Landlock behind it for the symbolic link only.
		refused: "symlink-out-of-sockets hard-link-own-lock create-internet-socket create-io-uring " +
			"signal-outside-process trace-outside-process send-tcp send-udp " +
			// Seccomp, with the limit on user namespaces behind it.
			"new-user-namespace new-network-namespace unshare-user-namespace",
		// Seccomp refuses clone3 as unknown.
		"function not implemented": "clone3-user-namespace",
		// The PID, network, UTS and cgroup namespaces.
		"no such process": "signal-outside-thread find-outside-process",
		"no such device":  "find-host-interface",
		"own namespace":   "share-uts-namespace share-cgroup-namespace",
		// The test's scope, not the launcher.
		"signal: killed":                   "pass-memory-limit",
		"resource temporarily unavailable": "pass-process-limit",
		// The launcher closes descriptors and clears the environment.
		"bad file descriptor": "read-inherited-descriptor",
		"not found":           "read-inherited-variable",
	}

	want := map[string]string{}

	for outcome, names := range outcomes {
		for name := range strings.FieldsSeq(names) {
			want[name] = outcome
		}
	}

	return want
}

func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == programMode {
		os.Exit(hostileMain(os.Args[2:]))
	}

	os.Exit(m.Run())
}

// bed holds the real targets of one test.
type bed struct {
	self, root, runtime string
	targets             plan
}

// command builds one run of the program, given the workload's own folders.
type command func(disks, sockets string, args []string) *exec.Cmd

func TestHostileHypervisor(t *testing.T) {
	t.Parallel()

	launcher := filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"),
		os.Getenv("AFAKT_LAUNCHER"))
	host := newBed(t)

	// Every action must work here, or its failure in the sandbox proves nothing.
	unconfined := host.runAll(t, "unconfined", func(_, _ string, args []string) *exec.Cmd {
		direct := exec.CommandContext(t.Context(), host.self, args...) //nolint:gosec // This test.
		direct.Env = []string{leakedVariable + "=leak"}

		return direct
	})

	fake, ran := fakeBubblewrap(t, host)

	all := confined()
	for name := range all {
		all[name] = succeeded
	}

	compare(t, "unconfined", unconfined, all)

	if t.Failed() {
		return
	}

	compare(t, inSandbox, host.runAll(t, inSandbox, host.launch(t, launcher, fake)), confined())

	_, err := os.Stat(ran)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the launcher ran the bwrap that is first in PATH: %v", err)
	}
}

// fakeBubblewrap puts another bwrap in a folder, and returns a PATH that finds it
// first and the file that it leaves behind when it runs.
func fakeBubblewrap(t *testing.T, host bed) (string, string) {
	t.Helper()

	folder := host.folder(t, "fake")
	ran := filepath.Join(folder, "ran")

	//nolint:gosec // It has to be a program.
	err := os.WriteFile(filepath.Join(folder, "bwrap"),
		[]byte("#!/bin/sh\n: >'"+ran+"'\nexit 1\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	path := folder + string(os.PathListSeparator) + os.Getenv("PATH")

	// The fake must run when a shell looks for bwrap, or its silence proves nothing.
	control := exec.CommandContext(t.Context(), "/bin/sh", "-c", "bwrap")
	control.Env = []string{"PATH=" + path}

	_ = control.Run()

	err = os.Remove(ran)
	if err != nil {
		t.Fatalf("the fake bwrap didn't run: %v", err)
	}

	return path, ran
}

// launch runs the program under the launcher, which gets path as its PATH.
func (b bed) launch(t *testing.T, launcher, path string) command {
	t.Helper()

	images := filepath.Join(b.root, "images")

	return func(disks, sockets string, args []string) *exec.Cmd {
		launch := append([]string{"launch-hypervisor", b.self, images, disks, sockets}, args...)

		// The launcher sets no limits, so the test's own scope does.
		scope := append([]string{
			"--user", "--scope", "--quiet", "--property=OOMPolicy=continue",
			"--property=MemoryMax=128M", "--property=MemorySwapMax=0", "--property=TasksMax=64",
			"--", launcher,
		}, launch...)

		//nolint:gosec // The test chooses the arguments.
		sandboxed := exec.CommandContext(t.Context(), "systemd-run", scope...)
		sandboxed.Env = []string{
			"PATH=" + path, "XDG_RUNTIME_DIR=" + b.runtime, leakedVariable + "=leak",
		}

		return sandboxed
	}
}

func compare(t *testing.T, run string, got, want map[string]string) {
	t.Helper()

	every := maps.Clone(want)
	maps.Copy(every, got)

	for _, name := range slices.Sorted(maps.Keys(every)) {
		t.Logf("%-10s %-30s %s", run, name, got[name])

		if got[name] != want[name] {
			t.Errorf("%s %s: got %q, want %q", run, name, got[name], want[name])
		}
	}
}

// runAll runs the program and gathers its results by name.
func (b bed) runAll(t *testing.T, run string, build command) map[string]string {
	t.Helper()

	disks, sockets := b.folder(t, run+"/disks"), b.folder(t, run+"/sockets")
	b.file(t, run+"/disks/root.raw")
	b.file(t, run+"/disks/data.raw")

	targets := b.targets
	targets.Disks, targets.Sockets = disks, sockets

	if run != "unconfined" {
		targets.Disks, targets.Sockets = "/disks", "/sockets"
		targets.Launcher, targets.Image = "/launcher", "/images/kernel"
		targets.MountRoot = "/"
	} else {
		targets.MountRoot = b.folder(t, "mounts")
		b.folder(t, "mounts/dev")
	}

	encoded, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}

	args := []string{programMode, modeActions, string(encoded)}

	secret, err := os.Open(targets.VictimDisk)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = secret.Close() }()

	program := build(disks, sockets, args)
	program.ExtraFiles = make([]*os.File, leakedDescriptor-2)
	program.ExtraFiles[leakedDescriptor-3] = secret

	output, err := program.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", run, err, output)
	}

	results := map[string]string{}
	gather(t, results, string(output))

	return results
}

func gather(t *testing.T, results map[string]string, output string) {
	t.Helper()

	for line := range strings.Lines(output) {
		result, found := strings.CutPrefix(strings.TrimSpace(line), resultPrefix)
		if !found {
			continue
		}

		name, outcome, _ := strings.Cut(result, " ")
		if _, twice := results[name]; twice {
			t.Errorf("two results for %s", name)
		}

		results[name] = outcome
	}
}

func (b bed) folder(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(b.root, name)

	err := os.MkdirAll(path, 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func (b bed) file(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(b.root, name)

	err := os.WriteFile(path, []byte("secret"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return path
}

func newBed(t *testing.T) bed {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	// A Unix socket path has room for about 100 bytes.
	root, err := os.MkdirTemp("/tmp", "afakt-hostile-") //nolint:usetesting // As above.
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(root) })

	var host bed

	host.self, host.root = self, root
	host.runtime = "/run/user/" + strconv.Itoa(os.Getuid())
	host.folder(t, "other/disks")
	host.folder(t, "other/sockets")
	host.folder(t, "worker")
	host.folder(t, "images")

	bus := filepath.Join(host.runtime, "bus")

	_, err = os.Stat(bus)
	if err != nil {
		t.Fatalf("the test needs the systemd user bus: %v", err)
	}

	device, address := hostInterface(t)
	host.targets = plan{
		Disks: "", Sockets: "", MountRoot: "",
		VictimDisk:     host.file(t, "other/disks/root.raw"),
		VictimControl:  listen(t, "unix", filepath.Join(root, "other/sockets/control")),
		WorkerSettings: host.file(t, "worker/settings.toml"),
		WorkerSocket:   listen(t, "unix", filepath.Join(root, "worker/worker.sock")),
		Bus:            bus,
		Launcher: filepath.Join(os.Getenv("TEST_SRCDIR"), os.Getenv("TEST_WORKSPACE"),
			os.Getenv("AFAKT_LAUNCHER")),
		Image:        host.file(t, "images/kernel"),
		Outsider:     os.Getpid(),
		SharedMemory: sharedMemory(t),
		Namespaces:   map[string]string{},
		Interface:    device,
		Address:      netip.MustParseAddrPort(listen(t, "tcp", address+":0")),
	}

	for _, kind := range []string{"uts", "cgroup"} {
		host.targets.Namespaces[kind], err = os.Readlink("/proc/self/ns/" + kind)
		if err != nil {
			t.Fatal(err)
		}
	}

	// Yama otherwise refuses a child that traces its parent.
	err = unix.Prctl(unix.PR_SET_PTRACER, unix.PR_SET_PTRACER_ANY, 0, 0, 0)
	if err != nil {
		t.Fatal(err)
	}

	return host
}

// sharedMemory makes a System V segment and returns its key.
func sharedMemory(t *testing.T) int {
	t.Helper()

	key := 0x484<<20 | os.Getpid()&0xfffff

	segment, err := unix.SysvShmGet(key, os.Getpagesize(), unix.IPC_CREAT|unix.IPC_EXCL|0o600)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _, _ = unix.SysvShmCtl(segment, unix.IPC_RMID, nil) })

	return key
}

// hostInterface names a network interface that a new namespace won't have, and
// its IPv4 address.
func hostInterface(t *testing.T) (string, string) {
	t.Helper()

	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}

	for _, device := range interfaces {
		addresses, _ := device.Addrs()
		for _, address := range addresses {
			network, ok := address.(*net.IPNet)
			if ok && network.IP.To4() != nil && device.Flags&net.FlagLoopback == 0 {
				return device.Name, network.IP.String()
			}
		}
	}

	t.Fatal("the test needs an IPv4 address besides loopback")

	return "", ""
}

func listen(t *testing.T, network, address string) string {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(context.Background(), network, address)
	if err != nil || listener == nil {
		t.Fatal(err)

		return ""
	}

	t.Cleanup(func() { _ = listener.Close() })

	return listener.Addr().String()
}
