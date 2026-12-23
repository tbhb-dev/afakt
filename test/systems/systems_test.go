// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package systems_test keeps the code for one operating system in its place: a
// package for that system, or a file beside the same function for the others.
// It reads file names, build constraints and imports, and compiles nothing, so
// that a pull request shows what would fail to compile on another system.
//
// A package needs no entry here. It is for one system, or for two, when each of
// its files with declarations is. In every other package, a file for one system
// needs files of the same name for the others, such as cow_linux.go,
// cow_darwin.go and cow_windows.go.
package systems_test

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

const module = "go.tbhb.dev/afakt/"

// The test's own lists.
//
//nolint:gochecknoglobals // The test reads them in many places.
var (
	systems = []string{"darwin", "linux", "windows"}

	// variant is the part of a file's name that tells the systems apart.
	variant = regexp.MustCompile(`(_(darwin|linux|windows|unix|other|none))?(_test)?\.go$`)

	// skipped folders aren't part of the module's packages. Bazel leaves some of
	// them out of the test's files, and they matter to a run from the source tree.
	skipped = regexp.MustCompile(
		`^(vendor|rules|node_modules|bazel-[^/]*)$|(^|/)(testdata|\.[^/]+)$`,
	)
)

// portable are the names in syscall that darwin, linux and windows all have.
// They are the exported package-level names that Go 1.27.5 declares for each of
// the three on amd64, read from GOROOT/src/syscall with go/build, which picks a
// system's files, and go/parser. A newer Go may share more names: add one here
// when the test reports it and all three declare it.
//
//nolint:gochecknoglobals // Go has no constant lists.
var portable = strings.Fields(`
	AF_INET AF_INET6 AF_UNIX AF_UNSPEC Accept Bind BytePtrFromString ByteSliceFromString
	Chdir Chmod Chown Clearenv Close CloseOnExec Conn Connect E2BIG EACCES EADDRINUSE
	EADDRNOTAVAIL EAFNOSUPPORT EAGAIN EALREADY EBADF EBADMSG EBUSY ECANCELED ECHILD
	ECONNABORTED ECONNREFUSED ECONNRESET EDEADLK EDESTADDRREQ EDOM EDQUOT EEXIST EFAULT EFBIG
	EHOSTDOWN EHOSTUNREACH EIDRM EILSEQ EINPROGRESS EINTR EINVAL EIO EISCONN EISDIR ELOOP
	EMFILE EMLINK EMSGSIZE EMULTIHOP ENAMETOOLONG ENETDOWN ENETRESET ENETUNREACH ENFILE
	ENOBUFS ENODATA ENODEV ENOENT ENOEXEC ENOLCK ENOLINK ENOMEM ENOMSG ENOPROTOOPT ENOSPC
	ENOSR ENOSTR ENOSYS ENOTBLK ENOTCONN ENOTDIR ENOTEMPTY ENOTRECOVERABLE ENOTSOCK ENOTSUP
	ENOTTY ENXIO EOPNOTSUPP EOVERFLOW EOWNERDEAD EPERM EPFNOSUPPORT EPIPE EPROTO
	EPROTONOSUPPORT EPROTOTYPE ERANGE EREMOTE EROFS ESHUTDOWN ESOCKTNOSUPPORT ESPIPE ESRCH
	ESTALE ETIME ETIMEDOUT ETOOMANYREFS ETXTBSY EUSERS EWOULDBLOCK EXDEV Environ Errno Exec
	Exit Fchdir Fchmod Fchown ForkLock Fsync Ftruncate Getegid Getenv Geteuid Getgid
	Getgroups Getpagesize Getpeername Getpid Getppid Getsockname GetsockoptInt Gettimeofday
	Getuid Getwd IFF_BROADCAST IFF_LOOPBACK IFF_MULTICAST IFF_UP IPMreq IPPROTO_IP
	IPPROTO_IPV6 IPPROTO_TCP IPPROTO_UDP IPV6_JOIN_GROUP IPV6_LEAVE_GROUP IPV6_MULTICAST_HOPS
	IPV6_MULTICAST_IF IPV6_MULTICAST_LOOP IPV6_UNICAST_HOPS IPV6_V6ONLY IP_ADD_MEMBERSHIP
	IP_DROP_MEMBERSHIP IP_MULTICAST_IF IP_MULTICAST_LOOP IP_MULTICAST_TTL IP_TOS IP_TTL
	IPv6Mreq ImplementsGetwd Lchown Linger Link Listen Mkdir NsecToTimespec NsecToTimeval
	O_APPEND O_ASYNC O_CLOEXEC O_CREAT O_EXCL O_NOCTTY O_NONBLOCK O_RDONLY O_RDWR O_SYNC
	O_TRUNC O_WRONLY Open Pipe ProcAttr RawConn RawSockaddr RawSockaddrAny RawSockaddrInet4
	RawSockaddrInet6 RawSockaddrUnix Read Readlink Recvfrom Rename Rmdir Rusage SHUT_RD
	SHUT_RDWR SHUT_WR SIGABRT SIGALRM SIGBUS SIGFPE SIGHUP SIGILL SIGINT SIGKILL SIGPIPE
	SIGQUIT SIGSEGV SIGTERM SIGTRAP SOCK_DGRAM SOCK_RAW SOCK_SEQPACKET SOCK_STREAM SOL_SOCKET
	SOMAXCONN SO_BROADCAST SO_DONTROUTE SO_KEEPALIVE SO_LINGER SO_RCVBUF SO_REUSEADDR
	SO_SNDBUF S_IFBLK S_IFCHR S_IFDIR S_IFIFO S_IFLNK S_IFMT S_IFREG S_IFSOCK S_IRUSR S_ISGID
	S_ISUID S_ISVTX S_IWRITE S_IWUSR S_IXUSR Seek Sendto SetNonblock Setenv SetsockoptIPMreq
	SetsockoptIPv6Mreq SetsockoptInet4Addr SetsockoptInt SetsockoptLinger SetsockoptTimeval
	Shutdown Signal Sockaddr SockaddrInet4 SockaddrInet6 SockaddrUnix Socket
	SocketDisableIPv6 StartProcess Stderr Stdin Stdout StringBytePtr StringByteSlice Symlink
	SysProcAttr Syscall Syscall6 TCP_NODELAY Timespec TimespecToNsec Timeval Unlink Unsetenv
	Utimes UtimesNano WaitStatus Write
`)

const (
	hcs = "calls the Host Compute Service, beside vm.go, which every system tests"
	mac = "part of the Mac's VM provider, which unsupported.go stands in for elsewhere"
	img = "the VM provider's images, which also build on Linux so that their tests run there"
)

// exceptions are files that break a rule. Say why. A file that no longer breaks
// one has to leave the list.
//
//nolint:gochecknoglobals // The list that a change to the layout edits.
var exceptions = map[string]string{
	"internal/adapter/outbound/hcs/computecore.go":            hcs,
	"internal/adapter/outbound/hcs/console.go":                hcs,
	"internal/adapter/outbound/hcs/document.go":               hcs,
	"internal/adapter/outbound/hcs/driver.go":                 hcs,
	"internal/adapter/outbound/osservice/systemd_linux.go":    "launchd and Windows service files come next (#575)",
	"internal/adapter/outbound/vmprovider/discover_darwin.go": mac,
	"internal/adapter/outbound/vmprovider/disks_darwin.go":    mac,
	"internal/adapter/outbound/vmprovider/guest_darwin.go":    mac,
	"internal/adapter/outbound/vmprovider/images.go":          img,
	"internal/adapter/outbound/vmprovider/launch_darwin.go":   mac,
	"internal/adapter/outbound/vmprovider/list_darwin.go":     mac,
	"internal/adapter/outbound/vmprovider/lost_darwin.go":     mac,
	"internal/adapter/outbound/vmprovider/main_darwin.go":     mac,
	"internal/adapter/outbound/vmprovider/prepare_darwin.go":  mac,
	"internal/adapter/outbound/vmprovider/provider_darwin.go": mac,
	"internal/adapter/outbound/vmprovider/run_darwin.go":      mac,
	"internal/adapter/outbound/vmprovider/socket_darwin.go":   mac,
	"internal/adapter/outbound/vmprovider/stop_darwin.go":     mac,
	"internal/adapter/outbound/vmprovider/unsupported.go":     "stands in for the Mac's VM provider elsewhere",
	"internal/adapter/outbound/vmprovider/view_darwin.go":     mac,
	"internal/adapter/outbound/vmprovider/vz_darwin.go":       mac,
	"internal/bootstrap/localworkload/shell_darwin.go":        "local_other.go stands in for it elsewhere",
	"internal/guest/capture/setup_linux.go":                   "only the guest calls it",
}

type source struct {
	name    string
	builds  []string // The systems that build the file.
	code    bool     // It declares something, so a system can miss it.
	test    bool
	imports []string
	calls   []string // The names that it takes from syscall and that a system lacks.
	goos    bool     // It reads runtime.GOOS.
}

func TestFilesOfOneSystem(t *testing.T) {
	t.Parallel()

	// Bazel puts the repository's files two folders up.
	repository := os.DirFS("../..")

	packages, err := read(repository)
	if err != nil {
		t.Fatal(err)
	}

	// A test that reads nothing passes, so look for a file that has to be there.
	if len(packages["cmd/afakt"]) == 0 {
		t.Fatal("cmd/afakt has no Go files: the test's data is missing")
	}

	found := check(packages)

	for _, name := range slices.Sorted(maps.Keys(found)) {
		if exceptions[name] == "" {
			t.Errorf("%s %s\n\tIf the file is right as it is, add it to the list of "+
				"exceptions in test/systems/systems_test.go, and say why",
				name, strings.Join(found[name], "\n\tand "))
		}
	}

	for name := range exceptions {
		if found[name] == nil {
			t.Errorf("%s breaks no rule: take it off the list of exceptions", name)
		}
	}
}

// read gathers the Go files of each folder.
func read(repository fs.FS) (map[string][]source, error) {
	packages := map[string][]source{}

	err := fs.WalkDir(repository, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && name != "." && skipped.MatchString(name):
			return fs.SkipDir
		case entry.IsDir() || path.Ext(name) != ".go":
			return nil
		}

		file, err := readFile(repository, name)
		// A file that no system builds, such as a tool's list, breaks nothing.
		if err == nil && len(file.builds) > 0 {
			packages[path.Dir(name)] = append(packages[path.Dir(name)], file)
		}

		return err
	})

	return packages, err //nolint:wrapcheck // Each error names its file.
}

func readFile(repository fs.FS, name string) (source, error) {
	var file source

	file.name, file.test = name, strings.HasSuffix(name, "_test.go")

	for _, system := range systems {
		target := build.Default
		target.GOOS, target.GOARCH, target.CgoEnabled = system, "amd64", true
		target.JoinPath = path.Join
		target.OpenFile = func(name string) (io.ReadCloser, error) { return repository.Open(name) }

		match, err := target.MatchFile(path.Dir(name), path.Base(name))
		if err != nil {
			return file, err //nolint:wrapcheck // It names the file.
		}

		if match {
			file.builds = append(file.builds, system)
		}
	}

	data, err := fs.ReadFile(repository, name)
	if err != nil {
		return file, err //nolint:wrapcheck // It names the file.
	}

	parsed, err := parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
	if err != nil {
		return file, err //nolint:wrapcheck // It names the file.
	}

	file.code = len(parsed.Decls) > 0

	for _, imported := range parsed.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return file, err //nolint:wrapcheck // The parser accepted it.
		}

		file.imports = append(file.imports, what)
	}

	ast.Inspect(parsed, file.note)

	return file, nil
}

// note records what a file asks of the system that it runs on.
func (file *source) note(node ast.Node) bool {
	selector, ok := node.(*ast.SelectorExpr)
	if !ok {
		return true
	}

	switch from, name := selector.X, selector.Sel.Name; {
	case isName(from, "runtime") && name == "GOOS":
		file.goos = true
	case isName(from, "syscall") && !slices.Contains(portable, name):
		file.calls = append(file.calls, "syscall."+name)
	}

	return true
}

func isName(expression ast.Expr, name string) bool {
	identifier, ok := expression.(*ast.Ident)

	return ok && identifier.Name == name
}

// check returns what each file breaks, and what to do about it.
func check(packages map[string][]source) map[string][]string {
	found := map[string][]string{}

	for folder, files := range packages {
		if only := limit(files); len(only) < len(systems) {
			checkLimited(found, folder, files, only)
		} else {
			checkPairs(found, files)
		}

		for _, file := range files {
			checkShared(found, file)
			checkImports(found, packages, file)
		}
	}

	return found
}

// limit returns the systems that a package is for: those of its files with
// declarations, leaving tests out unless it has nothing else.
func limit(files []source) []string {
	only := built(files, func(file source) bool { return file.code && !file.test })
	if len(only) == 0 {
		only = built(files, func(file source) bool { return file.code })
	}

	return only
}

// built returns the systems that build any of the chosen files.
func built(files []source, chosen func(source) bool) []string {
	var union []string

	for _, file := range files {
		if chosen(file) {
			union = append(union, file.builds...)
		}
	}

	slices.Sort(union)

	return slices.Compact(union)
}

// checkLimited looks for files that build where the rest of their package doesn't.
func checkLimited(found map[string][]string, folder string, files []source, only []string) {
	for _, file := range files {
		outside := slices.ContainsFunc(file.builds, func(system string) bool {
			return !slices.Contains(only, system)
		})
		if !file.code || !outside {
			continue
		}

		fix := "add the line //go:build " + strings.Join(only, " || ")

		if len(only) == 1 {
			suffix := "_" + only[0] + ".go"
			if file.test {
				suffix = "_" + only[0] + "_test.go"
			}

			fix = "end its name in " + suffix + ", or " + fix
		}

		reportf(found, file.name, "builds on %v, but package %s is for %v: %s. If the file "+
			"is meant for every system, move it to another package", file.builds, folder, only, fix)
	}
}

// checkPairs looks for a function that some system lacks, in a package that
// every system builds.
func checkPairs(found map[string][]string, files []source) {
	var beside string

	everywhere := func(file source) bool {
		return file.code && !file.test && len(file.builds) == len(systems)
	}
	if at := slices.IndexFunc(files, everywhere); at >= 0 {
		beside = " (" + path.Base(files[at].name) + " builds everywhere)"
	}

	for _, file := range files {
		if file.test || !file.code || len(file.builds) == len(systems) ||
			len(covered(files, file.name)) == len(systems) {
			continue
		}

		reportf(found, file.name, "builds on %v only, in a package that other systems build "+
			"too%s: add %s_<system>.go files so that %v all have its functions, or move it to "+
			"a package for %v. If the whole package is for %v, give its other files the same "+
			"suffix or //go:build line", file.builds, beside, path.Base(function(file.name)),
			systems, file.builds, file.builds)
	}
}

func function(name string) string { return variant.ReplaceAllString(name, "") }

// covered returns the systems that have a variant of the file. files.go isn't
// one of the function that files_unix.go lacks on Windows.
func covered(files []source, name string) []string {
	return built(files, func(other source) bool {
		return !other.test && len(other.builds) < len(systems) &&
			function(other.name) == function(name)
	})
}

// checkShared looks for one system's code in a file that every system builds.
func checkShared(found map[string][]string, file source) {
	if len(file.builds) != len(systems) {
		return
	}

	uses := slices.Clone(file.calls)

	for _, what := range file.imports {
		if strings.HasPrefix(what, "golang.org/x/sys/") {
			uses = append(uses, what)
		}
	}

	if len(uses) > 0 {
		reportf(found, file.name, "builds on every system, but uses %s: give the file a suffix "+
			"such as _linux.go or a //go:build line, or move that code into a package for its "+
			"system", strings.Join(slices.Compact(uses), ", "))
	}

	// Go gives this suffix no meaning.
	if strings.HasSuffix(file.name, "_unix.go") || strings.HasSuffix(file.name, "_unix_test.go") {
		reportf(found, file.name, "builds on every system, though its name ends in _unix: "+
			"add the line //go:build unix")
	}

	// A test may skip itself on a system.
	if file.goos && !file.test {
		reportf(found, file.name, "builds on every system, but asks for runtime.GOOS: put a "+
			"function for each system into name_<system>.go files")
	}
}

// checkImports looks for an import of a package that has no code on a system
// that builds the importing file.
func checkImports(found map[string][]string, packages map[string][]source, file source) {
	for _, what := range file.imports {
		folder, local := strings.CutPrefix(what, module)
		if !local || len(packages[folder]) == 0 {
			continue
		}

		only := limit(packages[folder])
		missing := slices.DeleteFunc(slices.Clone(file.builds), func(system string) bool {
			return slices.Contains(only, system)
		})

		if len(missing) > 0 {
			reportf(found, file.name, "builds on %v, but imports %s, which is for %v only: "+
				"limit the file to those systems by its suffix or a //go:build line",
				file.builds, what, only)
		}
	}
}

func reportf(found map[string][]string, name, format string, values ...any) {
	found[name] = append(found[name], fmt.Sprintf(format, values...))
}

// TestMistakes plants the mistakes that the rules are for.
func TestMistakes(t *testing.T) {
	t.Parallel()

	const (
		one, two, linux = "p/a.go", "q/a.go", "p/a_linux.go"

		shared = "package p\nfunc f() {}\n"
		unix   = "package p\nimport \"golang.org/x/sys/unix\"\nvar _ = unix.SIGHUP\n"
	)

	for name, planted := range map[string]struct {
		files map[string]string
		want  string // The file with a finding.
	}{
		"a test whose name hides its system": {map[string]string{
			linux: shared, "p/a_linux_internal_test.go": shared,
		}, "p/a_linux_internal_test.go"},
		"a shared file that imports x/sys": {map[string]string{one: unix}, one},
		"a shared file in a package for Linux": {map[string]string{
			one: shared, "p/b_linux.go": shared,
		}, "p/b_linux.go"},
		"a suffix that constrains nothing": {map[string]string{"p/a_unix.go": shared}, "p/a_unix.go"},
		"a system without its function": {map[string]string{
			"p/b.go": shared, "p/b_unix.go": "//go:build unix\n\n" + shared,
		}, "p/b_unix.go"},
		"a syscall that Windows lacks": {map[string]string{
			one: "package p\nimport \"syscall\"\nvar _ = syscall.SIGUSR1\n",
		}, one},
		"a question about the system": {map[string]string{
			one: "package p\nimport \"runtime\"\nvar _ = runtime.GOOS\n",
		}, one},
		"an import of a package for Linux": {map[string]string{
			linux: shared,
			two:   "package q\nimport _ \"" + module + "p\"\n",
		}, two},
		"packages that are fine": {map[string]string{
			linux: unix, "p/doc.go": "package p\n", two: shared,
			"q/b_unix.go": "//go:build unix\n\n" + shared, "q/b_windows.go": shared,
			"r/a.go":          "package r\nimport \"syscall\"\nvar _ = syscall.SIGPIPE\n",
			"r/testdata/a.go": "package p\nimport \"syscall\"\nvar _ = syscall.SIGUSR1\n",
		}, ""},
	} {
		tree := fstest.MapFS{}
		for file, text := range planted.files {
			tree[file] = &fstest.MapFile{
				Data: []byte(text), Mode: 0, ModTime: time.Time{}, Sys: nil,
			}
		}

		packages, err := read(tree)
		if err != nil {
			t.Fatal(err)
		}

		found := check(packages)
		if got := strings.Join(slices.Collect(maps.Keys(found)), " "); got != planted.want {
			t.Errorf("%s: findings in %q, want %q: %v", name, got, planted.want, found)
		}
	}
}
