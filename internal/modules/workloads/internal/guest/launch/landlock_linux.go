// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package launch

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The file rules.
const (
	// RulesLaunch limits files to the folders that a task works with.
	RulesLaunch = "launch"
	// RulesWide opens every folder at the top, apart from /.afakt, /dev, /proc
	// and /sys, which keep the rules of RulesLaunch.
	RulesWide = "wide"
)

// Landlock versions, which the kernel calls ABIs.
const (
	minimumABI    = 6  // Limits signals and abstract Unix sockets.
	unixSocketABI = 9  // Limits connecting to Unix sockets by path.
	udpABI        = 10 // Limits UDP.
)

// Rights on files. writeAll leaves out RESOLVE_UNIX on purpose. The kernel
// lets a task connect to the sockets that it made itself without that right, and
// a rule with it would also open the sockets of other tasks, such as in /tmp.
const (
	read    = unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR
	readRun = read | unix.LANDLOCK_ACCESS_FS_EXECUTE

	writeAll = readRun | unix.LANDLOCK_ACCESS_FS_WRITE_FILE |
		unix.LANDLOCK_ACCESS_FS_TRUNCATE | unix.LANDLOCK_ACCESS_FS_REFER |
		unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG |
		unix.LANDLOCK_ACCESS_FS_MAKE_SOCK | unix.LANDLOCK_ACCESS_FS_MAKE_FIFO |
		unix.LANDLOCK_ACCESS_FS_MAKE_SYM | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV

	device   = unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_WRITE_FILE
	terminal = device | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
)

const ruleNetPort = 2 // LANDLOCK_RULE_NET_PORT, which x/sys lacks.

var (
	// ErrLandlockUnavailable means that the kernel can't apply the rules.
	ErrLandlockUnavailable = errors.New("landlock_unavailable")

	errLink = errors.New("a folder that may be written is a link")
)

// Landlock says what the command and its children may reach. They can connect
// and send to the ports of the list common, and listen on those of its ports
// that are for servers.
type Landlock struct {
	// Rules names the file rules: RulesLaunch or RulesWide.
	Rules string `json:"rules"`
	// Home is the home folder, which may be written.
	Home string `json:"home,omitzero"`
	// RuntimeDir is the folder in XDG_RUNTIME_DIR, which may be written.
	RuntimeDir string `json:"runtimeDir,omitzero"`
	// ReadPaths are more folders to read and run, such as read-only volumes.
	ReadPaths []string `json:"readPaths,omitzero"`
	// WritePaths are more folders that may be written.
	WritePaths []string `json:"writePaths,omitzero"`
}

func (l *Landlock) valid() bool {
	// An empty home or runtime folder is none.
	paths := slices.Concat(l.ReadPaths, l.WritePaths,
		[]string{cmp.Or(l.Home, "/"), cmp.Or(l.RuntimeDir, "/")})
	relative := func(path string) bool { return !filepath.IsAbs(path) }

	known := l.Rules == RulesLaunch || l.Rules == RulesWide

	return known && !slices.ContainsFunc(paths, relative)
}

// CheckLandlock returns the version of the kernel's Landlock, and reports
// whether it's new enough for a task.
func CheckLandlock() (int, error) {
	abi, _, errno := unix.Syscall(
		unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION,
	)
	if errno != 0 {
		return 0, fmt.Errorf("%w: %w", ErrLandlockUnavailable, errno)
	}

	return int(abi), checkABI(int(abi))
}

func checkABI(abi int) error {
	if abi < minimumABI {
		return fmt.Errorf(
			"%w: version %d is older than %d",
			ErrLandlockUnavailable,
			abi,
			minimumABI,
		)
	}

	return nil
}

type ruleset struct {
	fd  int
	net uint64 // The accesses to ports that the kernel's version knows.
}

// restrict limits the calling thread, which must be the one that runs execve.
// The goroutine stays on it.
//
//coverage:ignore Landlock cannot be lifted, so only launcher children apply it.
func (l *Landlock) restrict() error {
	abi, err := CheckLandlock()
	if err != nil {
		return err
	}

	var attr unix.LandlockRulesetAttr

	attr.Handled_access_fs = writeAll
	attr.Handled_access_net = unix.LANDLOCK_ACCESS_NET_BIND_TCP | unix.LANDLOCK_ACCESS_NET_CONNECT_TCP
	attr.Scoped = unix.LANDLOCK_SCOPE_SIGNAL | unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET

	if abi >= unixSocketABI {
		attr.Handled_access_fs |= unix.LANDLOCK_ACCESS_FS_RESOLVE_UNIX
	}

	if abi >= udpABI {
		attr.Handled_access_net |= unix.LANDLOCK_ACCESS_NET_BIND_UDP |
			unix.LANDLOCK_ACCESS_NET_CONNECT_SEND_UDP
	}

	//nolint:gosec // The kernel's struct.
	created, _, errno := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET,
		uintptr(unsafe.Pointer(&attr)), unsafe.Sizeof(attr), 0)
	if errno != 0 {
		return fmt.Errorf("create the Landlock rules: %w", errno)
	}

	rules := ruleset{fd: int(created), net: attr.Handled_access_net}

	err = errors.Join(l.allowFiles(rules), rules.allowPorts())
	if err != nil {
		return err
	}

	runtime.LockOSThread()

	err = unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err != nil {
		return fmt.Errorf("set no_new_privs: %w", err)
	}

	_, _, errno = unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, created, 0, 0)
	if errno != 0 {
		return fmt.Errorf("apply the Landlock rules: %w", errno)
	}

	return nil
}

//coverage:ignore TestLandlock checks these folder rules from below the launcher.
func (l *Landlock) allowFiles(rules ruleset) error {
	paths := []string{"/workspace", "/output", "/tmp", "/var/tmp", "/dev/shm", l.RuntimeDir, l.Home}

	for _, path := range append(paths, l.WritePaths...) {
		// Root in the container could put a link there, which leads anywhere.
		err := rules.allowPath(path, unix.O_DIRECTORY, writeAll)
		if errors.Is(err, unix.ELOOP) {
			return fmt.Errorf("%w: %s", errLink, path)
		}

		if err != nil {
			return err
		}
	}

	folders := map[uint64][]string{
		readRun: append([]string{
			"/usr", "/bin", "/sbin", "/lib", "/lib64", "/etc", "/opt", "/proc",
			"/input", "/context", "/.afakt/bin", "/.afakt/ca", "/.afakt/addons",
		}, l.ReadPaths...),
		read: {"/sys/devices/system/cpu", "/sys/fs/cgroup"},
	}

	// A link only takes away the rule of a folder that is read.
	for access, paths := range folders {
		for _, path := range paths {
			err := rules.allowPath(path, unix.O_DIRECTORY, access)
			if err != nil && !errors.Is(err, unix.ELOOP) {
				return err
			}
		}
	}

	//coverage:ignore TestLandlock/wide runs the launcher in a child process.
	if l.Rules == RulesWide {
		err := rules.allowTop()
		if err != nil {
			return err
		}
	}

	return rules.allowDevices()
}

// allowTop opens the folders at the top. Rules only add rights, so one for "/"
// couldn't leave a folder out.
//
//coverage:ignore TestLandlock/wide runs the launcher in a child process.
func (r ruleset) allowTop() error {
	entries, err := os.ReadDir("/")
	if err != nil {
		return fmt.Errorf("list the top folders: %w", err)
	}

	narrow := []string{".afakt", "dev", "proc", "sys"}

	for _, entry := range entries {
		// The folder behind a link has a rule of its own.
		if !entry.IsDir() || slices.Contains(narrow, entry.Name()) {
			continue
		}

		err = r.allowPath("/"+entry.Name(), unix.O_DIRECTORY, writeAll)
		if err != nil && !errors.Is(err, unix.ELOOP) {
			return err
		}
	}

	return nil
}

//coverage:ignore TestLandlock opens these devices from a command below the launcher.
func (r ruleset) allowDevices() error {
	for path, access := range map[string]uint64{
		"/dev/null": device, "/dev/zero": device, "/dev/full": device,
		"/dev/random":  unix.LANDLOCK_ACCESS_FS_READ_FILE,
		"/dev/urandom": unix.LANDLOCK_ACCESS_FS_READ_FILE,
		// /dev/ptmx is a link to the second one in a container.
		"/dev/tty": terminal, "/dev/ptmx": terminal, "/dev/pts/ptmx": terminal,
	} {
		err := r.allowPath(path, 0, access)
		if err != nil && !errors.Is(err, unix.ELOOP) {
			return err
		}
	}

	// The task's own terminal, and not the others in /dev/pts.
	for _, stream := range []int{unix.Stdin, unix.Stdout, unix.Stderr} {
		_, notTerminal := unix.IoctlGetTermios(stream, unix.TCGETS)
		if notTerminal != nil {
			continue
		}

		err := r.allowFile(stream, terminal)
		if err != nil {
			return err
		}
	}

	return nil
}

// allowPath adds a rule for a path without following any link in it. A path
// that doesn't exist gets no rule.
//
//coverage:ignore Path rules are only built in the launcher that tests start.
func (r ruleset) allowPath(path string, flags, access uint64) error {
	// A user without a home has "/", which would open everything.
	if path == "" || filepath.Clean(path) == "/" {
		return nil
	}

	descriptor, err := unix.Openat2(unix.AT_FDCWD, path, &unix.OpenHow{
		Flags:   unix.O_PATH | unix.O_CLOEXEC | flags,
		Mode:    0,
		Resolve: unix.RESOLVE_NO_SYMLINKS,
	})
	if missing(err) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}

	defer func() { _ = unix.Close(descriptor) }()

	return r.allowFile(descriptor, access)
}

func (r ruleset) allowFile(descriptor int, access uint64) error {
	var attr unix.LandlockPathBeneathAttr

	attr.Allowed_access, attr.Parent_fd = access, int32(descriptor) //nolint:gosec // A descriptor.

	//nolint:gosec // The kernel's struct.
	return r.add(unix.LANDLOCK_RULE_PATH_BENEATH, unsafe.Pointer(&attr))
}

func (r ruleset) add(kind uintptr, attr unsafe.Pointer) error {
	_, _, errno := unix.Syscall6(
		unix.SYS_LANDLOCK_ADD_RULE, uintptr(r.fd), kind, uintptr(attr), 0, 0, 0,
	)
	if errno != 0 {
		return fmt.Errorf("add a Landlock rule: %w", errno)
	}

	return nil
}

// commonPorts is the list common. A task may listen on the first ports, which
// are for debuggers, databases, caches, development, and the guest's ephemeral
// ports. The others are for web, SSH, Git, DNS and mail. The guest's own
// listeners for the network, 14443 and 15001, are in neither.
func commonPorts() ([]uint64, []uint64) {
	servers := []uint64{
		2345, 5678, 9222, 9229, 1433, 1521, 3306, 5432, 9042, 27017, 6379, 11211, 5173,
	}

	for _, span := range [][2]uint64{
		{3000, 3010}, {4000, 4010}, {5000, 5010}, {8000, 8010}, {8080, 8090}, {9000, 9010}, {60000, 61023},
	} {
		for port := span[0]; port <= span[1]; port++ {
			servers = append(servers, port)
		}
	}

	return servers, []uint64{80, 443, 8443, 22, 9418, 53, 853, 25, 465, 587, 110, 995, 143, 993}
}

//coverage:ignore TestLandlock probes the allowed ports from below the launcher.
func (r ruleset) allowPorts() error {
	const connect = unix.LANDLOCK_ACCESS_NET_CONNECT_TCP | unix.LANDLOCK_ACCESS_NET_CONNECT_SEND_UDP

	servers, others := commonPorts()

	// Port 0 lets the kernel pick a port to listen on.
	for _, list := range []struct {
		access uint64
		ports  []uint64
	}{
		{connect, append(others, servers...)},
		{unix.LANDLOCK_ACCESS_NET_BIND_TCP, servers},
		{unix.LANDLOCK_ACCESS_NET_BIND_TCP | unix.LANDLOCK_ACCESS_NET_BIND_UDP, []uint64{0}},
	} {
		for _, port := range list.ports {
			// struct landlock_net_port_attr: the access, then the port.
			attr := [2]uint64{list.access & r.net, port}

			//nolint:gosec // The kernel's struct.
			err := r.add(ruleNetPort, unsafe.Pointer(&attr))
			if err != nil {
				return err
			}
		}
	}

	return nil
}
