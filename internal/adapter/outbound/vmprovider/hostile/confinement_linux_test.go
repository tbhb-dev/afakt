// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hostile_test runs a stand-in for a hypervisor that an attacker
// controls, first unconfined and then under the hypervisor launcher.
package hostile_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

const (
	victimArg = "hostile-victim"

	// The limits of the confined runs, which the supervisor will set too.
	memoryMax = 128 << 20
	tasksMax  = 64

	inSandbox = "confined"
	killed    = "killed"
)

// confined is the full list of results that the sandbox must produce, as the
// names for each outcome. Without the sandbox, every name must succeed.
func confined() map[string]string {
	const refused = "operation not permitted"

	outcomes := map[string]string{
		// The controls show that the program runs, with the right paths.
		succeeded: "control-write-own-disk control-create-in-own-sockets " +
			"control-start-itself started",
		"no such file or directory": "read-other-disk write-other-disk read-worker-settings " +
			"write-worker-settings connect-other-control connect-worker connect-user-bus " +
			"start-shell",
		"permission denied": "create-in-own-disks list-outside-processes " +
			"start-written-program start-memfd-program-by-descriptor start-memfd-program-by-path",
		refused: "symlink-out-of-sockets hard-link-out-of-sockets " +
			"signal-outside-process trace-outside-process",
		"no space left on device":          "new-user-namespace new-network-namespace gain-capability",
		"resource temporarily unavailable": "start-many-processes",
		killed:                             "use-twice-memory-limit",
	}

	for _, where := range []string{"loopback", "private", "public"} {
		for _, kind := range []string{"tcp-", "udp-", "io_uring-tcp-", "io_uring-udp-"} {
			outcomes[refused] += " " + kind + where
		}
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

	if len(os.Args) == 2 && os.Args[1] == victimArg {
		// Yama would otherwise refuse the unconfined trace.
		err := unix.Prctl(unix.PR_SET_PTRACER, ^uintptr(0), 0, 0, 0)
		if err != nil {
			os.Exit(1)
		}

		_, _ = os.Stdout.WriteString("ready\n")

		time.Sleep(time.Minute)
		os.Exit(0)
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
		direct.Env = []string{}

		return direct
	})

	all := confined()
	for name := range all {
		all[name] = succeeded
	}

	compare(t, "unconfined", unconfined, all)

	if t.Failed() {
		return
	}

	compare(t, inSandbox, host.runAll(t, inSandbox, host.launch(t, launcher)), confined())
}

// launch runs the program under the launcher, in a scope with limits.
func (b bed) launch(t *testing.T, launcher string) command {
	t.Helper()

	images := b.folder(t, "images")

	return func(disks, sockets string, args []string) *exec.Cmd {
		scope := append([]string{
			"--user", "--scope", "--quiet", "--collect",
			"--property=MemoryMax=" + strconv.Itoa(memoryMax),
			"--property=MemorySwapMax=0",
			"--property=TasksMax=" + strconv.Itoa(tasksMax),
			// The kernel kills only the process over the limit, with SIGKILL.
			"--property=OOMPolicy=continue", "--",
			launcher, "launch-hypervisor", b.self, images, disks, sockets,
		}, args...)

		//nolint:gosec // The test chooses the arguments.
		scoped := exec.CommandContext(t.Context(), "systemd-run", scope...)
		scoped.Env = []string{"PATH=" + os.Getenv("PATH"), "XDG_RUNTIME_DIR=" + b.runtime}

		return scoped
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

// runAll runs each mode of the program and gathers the results by name.
func (b bed) runAll(t *testing.T, run string, build command) map[string]string {
	t.Helper()

	disks, sockets := b.folder(t, run+"/disks"), b.folder(t, run+"/sockets")
	b.file(t, run+"/disks/root.raw")

	targets := b.targets
	targets.Disks, targets.Sockets = disks, sockets

	if run == inSandbox {
		targets.Disks, targets.Sockets = "/disks", "/sockets"
	}

	encoded, err := json.Marshal(targets)
	if err != nil {
		t.Fatal(err)
	}

	results := map[string]string{}

	for _, mode := range []string{modeActions, modeMemory, modeForks} {
		args := []string{programMode, mode, string(encoded)}
		output, err := build(disks, sockets, args).CombinedOutput()

		gather(t, results, string(output))

		switch {
		case mode == modeMemory && results[started] == succeeded && wasKilled(err):
			results["use-twice-memory-limit"] = killed
		case err != nil:
			t.Errorf("%s %s: %v\n%s", run, mode, err, output)
		}
	}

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

// wasKilled reports a SIGKILL, directly or as bubblewrap's exit status for one.
func wasKilled(err error) bool {
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		return false
	}

	status, ok := exit.Sys().(syscall.WaitStatus)

	return ok && (status.Signaled() && status.Signal() == syscall.SIGKILL ||
		status.ExitStatus() == 128+int(syscall.SIGKILL))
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

	bus := filepath.Join(host.runtime, "bus")

	_, err = os.Stat(bus)
	if err != nil {
		t.Fatalf("the test needs the systemd user bus: %v", err)
	}

	host.targets = plan{
		Disks: "", Sockets: "",
		VictimDisk:     host.file(t, "other/disks/root.raw"),
		VictimControl:  listen(t, "unix", filepath.Join(root, "other/sockets/control")),
		WorkerSettings: host.file(t, "worker/settings.toml"),
		WorkerSocket:   listen(t, "unix", filepath.Join(root, "worker/worker.sock")),
		Bus:            bus,
		Addresses: map[string]string{
			"loopback": listen(t, "tcp4", "127.0.0.1:0"),
			"private":  listen(t, "tcp4", privateAddress(t)+":0"),
			// Reserved for documentation: no host answers, and none is contacted.
			"public": "203.0.113.1:9",
		},
		Victim: startVictim(t, self), Memory: 2 * memoryMax, Processes: 2 * tasksMax,
	}

	return host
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

func privateAddress(t *testing.T) string {
	t.Helper()

	interfaces, err := net.Interfaces()
	if err != nil {
		t.Fatal(err)
	}

	for _, device := range interfaces {
		addresses, err := device.Addrs()
		if err != nil || device.Flags&net.FlagRunning == 0 {
			continue
		}

		for _, address := range addresses {
			network, ok := address.(*net.IPNet)
			if ok && network.IP.To4() != nil && network.IP.IsPrivate() {
				return network.IP.String()
			}
		}
	}

	t.Fatal("the test needs a running interface with a private IPv4 address")

	return ""
}

func startVictim(t *testing.T, self string) int {
	t.Helper()

	victim := exec.CommandContext(t.Context(), self, victimArg)
	victim.Env = []string{}

	output, err := victim.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = victim.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = victim.Process.Kill()
		_ = victim.Wait()
	})

	_, err = bufio.NewReader(output).ReadString('\n')
	if err != nil {
		t.Fatalf("victim: %v", err)
	}

	return victim.Process.Pid
}
