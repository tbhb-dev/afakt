// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package systems_test keeps the code for one operating system in its place.
// A small job that every system does in its own way is one package,
// internal/driver/<job>, with a file for each system and one named _unix.go for
// what Linux and macOS share. What only one system has is in
// internal/driver/{linux,macos,windows}, and internal/driver/<concern>/host picks
// one of these drivers when a program is built. Every other package is the same
// on all three systems.
//
// The tree of RFC 0018 keeps such code below a folder named osdrivers instead.
// There a small job is one package too, what only one system has is in a folder
// linux, macos or windows, a host folder picks among those, and a file's path
// says which systems build it.
//
// It reads file names, build constraints and imports, and compiles nothing, so
// that a pull request shows what would fail to compile on another system.
//
// Code that never runs on a host system, such as the guest's, is exempt. There,
// a package may be for one system or for two, when each of its files with
// declarations is.
package systems_test

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/build/constraint"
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

	"go.yaml.in/yaml/v3"

	_ "embed"
)

const module, unixName = "go.tbhb.dev/afakt/", "unix"

// The test's own lists.
//
//nolint:gochecknoglobals // The test reads them in many places.
var (
	systems = []string{"darwin", "linux", "windows"}
	unixes  = systems[:2]

	// suffix is the part of a file's name that tells the systems apart.
	suffix = regexp.MustCompile(`_(darwin|linux|windows|unix|other|none)(_|\.)`)

	// A tree holds the drivers of one system, and a picker chooses among them.
	trees = regexp.MustCompile(
		`^(?:internal/driver/|(?:.*/)?osdrivers/(?:.*/)?)(linux|macos|windows)(?:/|$)`,
	)
	picker = regexp.MustCompile(`^(internal/driver/[^/]+|(?:.*/)?osdrivers(?:/[^/]+)*)/host$`)

	// Below an osdrivers folder, a file's path says which systems build it.
	osdrivers = regexp.MustCompile(`(^|/)osdrivers(/|$)`)

	// The folders of RFC 0018's tree.
	modular = regexp.MustCompile(
		`^(internal/(modules|platform|httpapi|guestclient)|sdk|cmd/[^/]+-next)(/|$)`,
	)

	// Only what is a different thing on each system has a picker.
	picked = []string{"internal/driver/hypervisor/host"}

	// A job has its code for every system in one package, unless a picker is below it.
	job = regexp.MustCompile(`^internal/driver/[^/]+$|(^|/)osdrivers(/|$)`)

	// exempt folders hold code that never runs on a host system.
	exempt = regexp.MustCompile(`^(internal/guest|images|third_party|test/systems|` +
		`cmd/afakt-guest-init|cmd/afakt-launch|cmd/afakt-(guest|guest-init|launch)-next|` +
		`internal/modules/[^/]+/(internal/guest|afaktguest|afaktguestinit|afaktlaunch))(/|$)`)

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

// listed are the files that break a rule, and why each still does.
//
//go:embed exceptions.yaml
var listed []byte

type source struct {
	name    string
	builds  []string // The systems that build the file with cgo.
	pure    []string // The systems that build it without cgo.
	unix    bool     // Its build constraint names unix.
	alone   bool     // Its build constraint names nothing else.
	withC   bool     // Its build constraint names unix and cgo, and nothing else.
	code    bool     // It declares something, so a system can miss it.
	test    bool
	imports []string
	calls   []string // The names that it takes from syscall and that a system lacks.
	goos    bool     // It reads runtime.GOOS.

	names map[string]string // The import path behind each name in the file.
}

// TestRulesModule finds a Go file in rules/go that some system doesn't build.
// golangci-lint skips such a file there without a word.
func TestRulesModule(t *testing.T) {
	t.Parallel()

	mod := os.Getenv("RULES_GO_MOD")
	if mod == "" {
		if os.Getenv("TEST_SRCDIR") != "" {
			t.Fatal("RULES_GO_MOD is missing from the Bazel test environment")
		}

		t.Skip("run //test/systems:systems_test with Bazel for the rules module's sources")
	}

	module := os.DirFS(path.Join("../..", path.Dir(mod)))

	for _, problem := range rulesUnlinted(t, module) {
		t.Error(problem)
	}
}

func rulesUnlinted(t *testing.T, module fs.FS) []string {
	t.Helper()

	packages, err := read(module)
	if err != nil || len(packages) == 0 {
		t.Fatalf("read no Go files, so the test's data is missing: %v", err)
	}

	var found []string

	for _, files := range packages {
		for _, file := range files {
			found = append(found, missingTargets(module, file.name)...)
		}
	}

	slices.Sort(found)

	return found
}

// missingTargets names each system, with cgo or without it, that leaves a file out.
func missingTargets(module fs.FS, name string) []string {
	targets := []string{
		"linux/amd64", "linux/arm64", "darwin/arm64", "windows/amd64",
	}

	var found []string

	for _, target := range targets {
		system, arch, _ := strings.Cut(target, "/")

		for _, cgo := range []bool{false, true} {
			match, err := builds(module, name, system, arch, cgo)
			if err != nil || !match {
				found = append(found, fmt.Sprintf(
					"not linted on %s with cgo=%t: rules/go/%s. Take out its build constraint",
					target, cgo, name,
				))
			}
		}
	}

	return found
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

	var exceptions map[string]string

	err = yaml.Unmarshal(listed, &exceptions)
	if err != nil {
		t.Fatal(err)
	}

	found := check(packages)

	for _, name := range slices.Sorted(maps.Keys(found)) {
		if exceptions[name] == "" {
			t.Errorf(
				"%s %s\n\tDon't add it to test/systems/exceptions.yaml: that list only shrinks",
				name,
				strings.Join(found[name], "\n\tand "),
			)
		}
	}

	for name := range exceptions {
		if found[name] == nil {
			t.Errorf("%s breaks no rule: take it off test/systems/exceptions.yaml", name)
		}
	}

	for _, name := range leftOut(t, repository, packages) {
		t.Errorf("%s needs cgo, and macOS leaves it out: put `pure = \"off\"` on its go_test", name)
	}
}

// leftOut returns the test files that need cgo on macOS and that no go_test with
// the setting `pure = "off"` lists. Bazel builds the other tests there without
// cgo, and they pass without the file.
func leftOut(t *testing.T, repository fs.FS, packages map[string][]source) []string {
	t.Helper()

	var found []string

	for _, file := range slices.Concat(slices.Collect(maps.Values(packages))...) {
		if !file.test || !slices.Contains(file.builds, "darwin") ||
			slices.Contains(file.pure, "darwin") {
			continue
		}

		rules, err := fs.ReadFile(repository, path.Join(path.Dir(file.name), "BUILD.bazel"))
		if err != nil {
			t.Fatal(err)
		}

		if !slices.ContainsFunc(strings.Split(string(rules), "\n)\n"), func(rule string) bool {
			return strings.Contains(rule, strconv.Quote(path.Base(file.name))) &&
				strings.Contains(rule, `"off",`)
		}) {
			found = append(found, file.name)
		}
	}

	return found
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
		packages[path.Dir(name)] = append(packages[path.Dir(name)], file)

		return err
	})

	return packages, err //nolint:wrapcheck // Each error names its file.
}

func readFile(repository fs.FS, name string) (source, error) {
	var file source

	file.name, file.test = name, strings.HasSuffix(name, "_test.go")

	var err error

	file.builds, err = builders(repository, name, true)
	if err != nil {
		return file, err
	}

	file.pure, err = builders(repository, name, false)
	if err != nil {
		return file, err
	}

	data, err := fs.ReadFile(repository, name)
	if err != nil {
		return file, err //nolint:wrapcheck // It names the file.
	}

	parsed, err := parser.ParseFile(token.NewFileSet(), name, data,
		parser.SkipObjectResolution|parser.ParseComments)
	if err != nil {
		return file, err //nolint:wrapcheck // It names the file.
	}

	file.code, file.names = len(parsed.Decls) > 0, map[string]string{}

	for _, imported := range parsed.Imports {
		what, err := strconv.Unquote(imported.Path.Value)
		if err != nil {
			return file, err //nolint:wrapcheck // The parser accepted it.
		}

		file.imports = append(file.imports, what)

		name := path.Base(what)
		if imported.Name != nil {
			name = imported.Name.Name
		}

		file.names[name] = what
	}

	// Go leaves out such a file without cgo, and MatchFile doesn't look for it.
	if slices.Contains(file.imports, "C") {
		file.pure = nil
	}

	ast.Inspect(parsed, file.note)

	file.unix, file.alone, file.withC = namesUnix(parsed)

	return file, nil
}

// builders returns the systems that build a file on any of our architectures.
func builders(repository fs.FS, name string, cgo bool) ([]string, error) {
	var found []string

	for _, system := range systems {
		for _, arch := range []string{"amd64", "arm64"} {
			match, err := builds(repository, name, system, arch, cgo)
			if err != nil {
				return nil, err
			}

			if match {
				found = append(found, system)
			}
		}
	}

	return slices.Compact(found), nil
}

// builds reports whether one system and architecture builds a file.
func builds(repository fs.FS, name, system, arch string, cgo bool) (bool, error) {
	target := build.Default
	target.GOOS, target.GOARCH, target.CgoEnabled = system, arch, cgo
	target.JoinPath = path.Join
	target.OpenFile = func(name string) (io.ReadCloser, error) { return repository.Open(name) }

	match, err := target.MatchFile(path.Dir(name), path.Base(name))

	return match, err //nolint:wrapcheck // It names the file.
}

// namesUnix reports whether the file's build constraint names unix, whether
// that's all it says, and whether it says unix and cgo.
func namesUnix(file *ast.File) (bool, bool, bool) {
	var found, alone, withC bool

	for _, group := range file.Comments {
		for _, comment := range group.List {
			line, err := constraint.Parse(comment.Text)
			if err != nil || comment.Pos() > file.Package {
				continue
			}

			// Eval asks for every name in the constraint.
			line.Eval(func(tag string) bool {
				found = found || tag == unixName

				return true
			})

			alone = line.String() == unixName
			withC = line.String() == "unix && cgo" || line.String() == "cgo && unix"
		}
	}

	return found, alone, withC
}

// note records what a file asks of the system that it runs on.
func (file *source) note(node ast.Node) bool {
	selector, isSelector := node.(*ast.SelectorExpr)
	if !isSelector {
		return true
	}

	from, isName := selector.X.(*ast.Ident)
	if !isName {
		return true
	}

	switch what, name := file.names[from.Name], selector.Sel.Name; {
	case what == "runtime" && name == "GOOS":
		file.goos = true
	case what == "syscall" && !slices.Contains(portable, name):
		file.calls = append(file.calls, "syscall."+name)
	}

	return true
}

// check returns what each file breaks, and what to do about it.
func check(packages map[string][]source) map[string][]string {
	found := map[string][]string{}

	for folder, files := range packages {
		switch {
		case exempt.MatchString(folder):
			if only := limit(files); len(only) < len(systems) {
				checkLimited(found, folder, files, only)
			}
		case picker.MatchString(folder) && !trees.MatchString(folder):
			checkPicked(found, files)

			if !mayPick(packages, folder) {
				reportf(found, folder, "picks a driver for a small job: put the code for every "+
					"system into %s, with a file for each system", path.Dir(folder))
			}
		case isJob(packages, folder):
			checkJob(found, files)
		}

		checkFiles(found, packages, folder, files)
	}

	return found
}

// checkFiles applies the rules that look at one file at a time.
func checkFiles(found map[string][]string, packages map[string][]source, folder string,
	files []source,
) {
	job := isJob(packages, folder)
	named := osdrivers.MatchString(folder) && !exempt.MatchString(folder)

	for _, file := range files {
		if !job {
			checkFile(found, folder, file)
		}

		checkImports(found, packages, file)

		if named {
			checkPath(found, folder, file)
		}
	}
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

// moved is where RFC 0018 puts code for one system that more than one module uses.
// The rules on where such code goes don't cover it. The rule on imports does.
var moved = regexp.MustCompile(`^internal/platform/osdrivers(/|$)`)

// checkFile applies the rules for the file's folder.
func checkFile(found map[string][]string, folder string, file source) {
	if moved.MatchString(folder) {
		return
	}

	if exempt.MatchString(folder) {
		checkShared(found, file)

		return
	}

	if file.unix && !osdrivers.MatchString(folder) {
		reportf(found, file.name, "has unix in its build constraint: name the systems, and give "+
			"each a file of its own in %s", home(folder))
	}

	if in := trees.FindStringSubmatch(folder); in != nil {
		checkDriver(found, file, in[1])
	} else if in := picker.FindStringSubmatch(folder); in != nil {
		checkPicker(found, file, in[1])
	} else {
		checkPortable(found, file, home(folder))
	}
}

// home names where the code for one system goes, in the tree of a folder.
func home(folder string) string {
	if modular.MatchString(folder) {
		return "a folder below one named osdrivers"
	}

	return "internal/driver/{linux,macos,windows}"
}

// checkDriver looks for a file that builds outside the system of its tree.
func checkDriver(found map[string][]string, file source, system string) {
	if system == "macos" {
		system = "darwin"
	}

	// A driver may need cgo.
	builds := slices.Concat(file.builds, file.pure)
	elsewhere := func(on string) bool { return on != system }

	if len(builds) == 0 || slices.ContainsFunc(builds, elsewhere) {
		reportf(found, file.name, "builds on %v, in the drivers for %s: end its name in _%s.go, "+
			"or add the line //go:build %s", file.builds, system, system, system)
	}
}

// checkPicked looks for a system that a picker has no driver for.
func checkPicked(found map[string][]string, files []source) {
	code := slices.DeleteFunc(slices.Clone(files), func(file source) bool {
		return file.test || !file.code
	})

	for _, system := range systems {
		with := func(file source) bool { return slices.Contains(file.builds, system) }
		without := func(file source) bool { return slices.Contains(file.pure, system) }

		if !slices.ContainsFunc(code, with) || !slices.ContainsFunc(code, without) {
			reportf(found, files[0].name, "is in a package that picks a driver, but none for %s, "+
				"with cgo or without: add host_%s.go", system, system)
		}
	}
}

// mayPick reports whether a picker has something to pick. Below an osdrivers
// folder, that's a folder for one system, beside the picker or in the nearest
// osdrivers.
func mayPick(packages map[string][]source, folder string) bool {
	if slices.Contains(picked, folder) {
		return true
	}

	before, _, inside := strings.CutLast(folder, "osdrivers/")
	if !inside {
		return false
	}

	for other := range packages {
		for _, above := range []string{path.Dir(folder), before + "osdrivers"} {
			rest, below := strings.CutPrefix(other, above+"/")
			first, _, _ := strings.Cut(rest, "/")

			if below && slices.Contains([]string{"linux", "macos", "windows"}, first) {
				return true
			}
		}
	}

	return false
}

// isJob reports whether a folder holds one job's code for every system.
func isJob(packages map[string][]source, folder string) bool {
	return job.MatchString(folder) && !trees.MatchString(folder) && !picker.MatchString(folder) &&
		len(packages[folder+"/host"]) == 0
}

// checkJob looks for a system that a job leaves out, and for a file that hides
// which systems it's for.
func checkJob(found map[string][]string, files []source) {
	var own []source // The files that some system doesn't build.

	for _, file := range files {
		checkJobFile(found, file)

		if file.code && !file.test && !everywhere(file) {
			own = append(own, file)
		}
	}

	if len(own) == 0 {
		return
	}

	for _, system := range systems {
		with := func(file source) bool { return slices.Contains(file.builds, system) }
		without := func(file source) bool { return slices.Contains(file.pure, system) }

		if !slices.ContainsFunc(own, with) || !slices.ContainsFunc(own, without) {
			reportf(found, own[0].name, "is in a package without code for %s, with cgo or "+
				"without: add a file that ends in _%s.go", system, system)
		}
	}
}

// everywhere reports whether all systems build a file, with cgo and without it.
func everywhere(file source) bool {
	return len(file.builds) == len(systems) && len(file.pure) == len(systems)
}

// checkJobFile applies the rules for one file of a job.
func checkJobFile(found map[string][]string, file source) {
	// Below an osdrivers folder, checkPath judges the name.
	if !osdrivers.MatchString(path.Dir(file.name)) {
		checkJobName(found, file)
	}

	if file.goos {
		reportf(found, file.name, "asks for runtime.GOOS: put what differs into files that end "+
			"in _linux.go, _darwin.go or _windows.go")
	}

	uses := systemCalls(file)
	if len(file.builds) == len(systems) && len(uses) > 0 {
		reportf(found, file.name, "builds on every system, but uses %s: move that code into the "+
			"files for these systems", strings.Join(uses, ", "))
	}

	for _, what := range file.imports {
		if folder, local := strings.CutPrefix(what, module); local && trees.MatchString(folder) {
			reportf(found, file.name, "imports %s: a job has its code for each system in its own "+
				"package", what)
		}
	}
}

// checkJobName compares the systems that build a file with its name.
func checkJobName(found map[string][]string, file source) {
	builds := slices.Concat(file.builds, file.pure)
	slices.Sort(builds)
	builds = slices.Compact(builds)

	named := strings.HasSuffix(strings.TrimSuffix(file.name, "_test.go"), "_unix") ||
		strings.HasSuffix(file.name, "_unix.go")
	if named {
		if !file.alone || !slices.Equal(builds, unixes) {
			reportf(found, file.name, "has a name for Linux and macOS, and builds on %v: "+
				"add the line //go:build unix, without another condition", builds)
		}

		return
	}

	switch {
	case file.unix || slices.Equal(builds, unixes):
		reportf(found, file.name, "has code that Linux and macOS share: end its name in _unix.go, "+
			"and add the line //go:build unix")
	case len(builds) == 0:
		reportf(found, file.name, "builds on no system: take out its build constraint")
	case len(builds) == len(systems) && !everywhere(file):
		reportf(found, file.name, "builds on %v with cgo and on %v without: move the code that "+
			"needs cgo into the file for its system", file.builds, file.pure)
	}
}

// ending returns the last word of a file's name, before _test and _internal.
func ending(name string) string {
	stem := strings.TrimSuffix(strings.TrimSuffix(path.Base(name), ".go"), "_test")
	stem = strings.TrimSuffix(stem, "_internal")

	if at := strings.LastIndex(stem, "_"); at >= 0 {
		return stem[at+1:]
	}

	return ""
}

// forUnix reports whether a file is for Linux and macOS, as its build constraint
// says it.
func forUnix(file source, builds []string) bool {
	return (file.alone || file.withC) && slices.Equal(builds, unixes)
}

// checkPath compares the systems that build a file below an osdrivers folder
// with what its path says.
func checkPath(found map[string][]string, folder string, file source) {
	builds := slices.Concat(file.builds, file.pure)
	slices.Sort(builds)
	builds = slices.Compact(builds)

	switch end := ending(file.name); {
	case len(builds) == 0:
		reportf(found, file.name, "builds on no system: take out its build constraint")
	case end == unixName:
		if !forUnix(file, builds) {
			reportf(found, file.name, "has a name for Linux and macOS, and builds on %v: "+
				"add the line //go:build unix, with no other condition than cgo", builds)
		}
	case slices.Contains(systems, end):
		if !slices.Equal(builds, []string{end}) {
			reportf(found, file.name, "has a name for %s, and builds on %v: make its name and "+
				"its build constraint agree", end, builds)
		}
	case end == "other":
		if everywhere(file) {
			reportf(found, file.name, "has a name for the rest of the systems, and every "+
				"system builds it")
		}
	case !trees.MatchString(folder):
		// A folder for one system says it, and checkDriver holds its files to that.
		checkUnnamed(found, file, builds)
	}
}

// checkUnnamed looks for a file that isn't for all three systems, though its path
// says that it is.
func checkUnnamed(found map[string][]string, file source, builds []string) {
	switch {
	case slices.Equal(builds, unixes):
		reportf(found, file.name, "has code that Linux and macOS share: end its name in _unix.go, "+
			"and add the line //go:build unix")
	case len(builds) < len(systems):
		reportf(found, file.name, "builds on %v, and its path says all three: end its name in "+
			"_linux.go, _darwin.go, _windows.go or _other.go", builds)
	case !everywhere(file):
		reportf(found, file.name, "builds on %v with cgo and on %v without: move the code that "+
			"needs cgo into the file for its system", file.builds, file.pure)
	}
}

// checkPicker looks for what a picker leaves to the drivers.
func checkPicker(found map[string][]string, file source, concern string) {
	if uses := hostCode(file); len(uses) > 0 {
		reportf(found, file.name, "picks a driver, but uses %s: move that code into %s",
			strings.Join(uses, ", "), home(concern))
	}

	for _, what := range file.imports {
		folder := strings.TrimPrefix(what, module)
		// Only the standard library has no dot in the first part of a path.
		first, _, _ := strings.Cut(what, "/")

		if strings.Contains(first, ".") && !trees.MatchString(folder) &&
			!strings.HasPrefix(folder+"/", concern+"/") {
			reportf(found, file.name, "picks a driver, but imports %s: it may import %s and the "+
				"drivers alone", what, concern)
		}
	}
}

// checkPortable looks for code that isn't the same on every system.
func checkPortable(found map[string][]string, file source, place string) {
	var faults []string

	if !slices.Equal(file.builds, file.pure) {
		faults = append(faults,
			fmt.Sprintf("builds on %v with cgo and on %v without", file.builds, file.pure))
	} else if len(file.builds) < len(systems) {
		faults = append(faults, fmt.Sprintf("builds on %v only", file.builds))
	}

	if suffix.MatchString(path.Base(file.name)) {
		faults = append(faults, "has a name for one system")
	}

	uses := hostCode(file)

	for _, what := range file.imports {
		if folder, local := strings.CutPrefix(what, module); local && trees.MatchString(folder) {
			uses = append(uses, what)
		}
	}

	if len(uses) > 0 {
		faults = append(faults, "uses "+strings.Join(uses, ", "))
	}

	if len(faults) > 0 {
		reportf(found, file.name, "%s: move the code for one system into %s",
			strings.Join(faults, ", "), place)
	}
}

// hostCode returns what only a driver may use.
func hostCode(file source) []string {
	uses := systemCalls(file)

	if slices.Contains(file.imports, "C") {
		uses = append(uses, `import "C"`)
	}

	if file.goos {
		uses = append(uses, "runtime.GOOS")
	}

	return uses
}

// systemCalls returns what a file uses that some system lacks.
func systemCalls(file source) []string {
	uses := slices.Clone(file.calls)

	for _, what := range file.imports {
		if strings.HasPrefix(what, "golang.org/x/sys/") {
			uses = append(uses, what)
		}
	}

	slices.Sort(uses)

	return slices.Compact(uses)
}

// checkShared looks for one system's code in a file that every system builds.
func checkShared(found map[string][]string, file source) {
	if len(file.builds) != len(systems) {
		return
	}

	if uses := systemCalls(file); len(uses) > 0 {
		reportf(found, file.name, "builds on every system, but uses %s: give the file a suffix "+
			"such as _linux.go or a //go:build line, or move that code into a package for its "+
			"system", strings.Join(uses, ", "))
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
				"import it from code for those systems alone",
				file.builds, what, only)
		}
	}
}

func reportf(found map[string][]string, name, format string, values ...any) {
	found[name] = append(found[name], fmt.Sprintf(format, values...))
}

// The files and the texts that the tests below plant.
const (
	one, oneTest = "p/a.go", "p/a_test.go"
	// The guest's code is exempt.
	guest, guestLinux = "internal/guest/p/a.go", "internal/guest/p/a_linux.go"
	tree, host        = "internal/driver/linux/files/", "internal/driver/hypervisor/host/"
	treeLinux         = tree + "a_linux.go"

	shared = "package p\nfunc f() {}\n"
	xsys   = "package p\nimport \"golang.org/x/sys/unix\"\nvar _ = unix.SIGHUP\n"
	signal = "package p\nimport \"syscall\"\nvar _ = syscall.SIGUSR1\n"
	goos   = "package p\nimport \"runtime\"\nvar _ = runtime.GOOS\n"
	asked  = "package p\nimport on \"runtime\"\nvar _ = on.GOOS\n"
	cgo    = "package p\nimport \"C\"\n"
	two    = "//go:build linux || darwin\n\n" + shared
	always = "//go:build unix || windows\n\n" + shared
	driver = "package p\nimport _ \"" + module + "internal/driver/linux/files\"\n"
)

// planted are files, and the one among them that has a finding.
type planted struct {
	files map[string]string
	want  string
}

func plant(files map[string]string) fstest.MapFS {
	repository := fstest.MapFS{}
	for file, text := range files {
		repository[file] = &fstest.MapFile{
			Data: []byte(text), Mode: 0, ModTime: time.Time{}, Sys: nil,
		}
	}

	return repository
}

func (mistake planted) check(t *testing.T, name string) {
	t.Helper()

	packages, err := read(plant(mistake.files))
	if err != nil {
		t.Fatal(err)
	}

	found := check(packages)
	if got := strings.Join(slices.Collect(maps.Keys(found)), " "); got != mistake.want {
		t.Errorf("%s: findings in %q, want %q: %v", name, got, mistake.want, found)
	}
}

// TestMistakes plants the mistakes that the rules are for.
func TestMistakes(t *testing.T) {
	t.Parallel()

	for name, mistake := range map[string]planted{
		"a file for two systems":          {map[string]string{one: two}, one},
		"a file that no system builds":    {map[string]string{one: "//go:build tools\n\n" + shared}, one},
		"a file that needs cgo":           {map[string]string{one: "//go:build cgo\n\n" + shared}, one},
		"a file for unix":                 {map[string]string{one: always}, one},
		"a name for one system":           {map[string]string{"p/a_other.go": shared}, "p/a_other.go"},
		"a test that asks for the system": {map[string]string{oneTest: goos}, oneTest},
		"an import of x/sys":              {map[string]string{one: xsys}, one},
		"an import of C":                  {map[string]string{one: cgo}, one},
		"a syscall that Windows lacks":    {map[string]string{one: signal}, one},
		"an import of a driver":           {map[string]string{oneTest: driver}, oneTest},
		"a driver for two systems":        {map[string]string{tree + "a.go": two}, tree + "a.go"},
		"a driver for another system":     {map[string]string{tree + "a_darwin.go": shared}, tree + "a_darwin.go"},
		"a driver for unix":               {map[string]string{treeLinux: "//go:build unix\n\n" + shared}, treeLinux},
		"a syscall under another name": {map[string]string{
			one: "package p\nimport on \"syscall\"\nvar _ = on.SIGUSR1\n",
		}, one},
		"a small job with a picker": {map[string]string{
			treeLinux: shared, "internal/driver/files/host/host.go": shared,
		}, "internal/driver/files/host"},
		"packages that are fine": {map[string]string{
			one:               "package p\nimport \"syscall\"\nvar _ = syscall.SIGPIPE\n",
			treeLinux:         xsys,
			"p/testdata/a.go": signal,
		}, ""},
	} {
		mistake.check(t, name)
	}
}

// TestLeftOut plants two tests that need cgo, and turns it on for one of them.
func TestLeftOut(t *testing.T) {
	t.Parallel()

	repository := plant(map[string]string{
		oneTest:       "//go:build cgo\n\n" + shared,
		"p/b_test.go": "//go:build cgo\n\n" + shared,
		"p/c_test.go": "//go:build linux && cgo\n\n" + shared,
		"p/BUILD.bazel": "go_test(srcs = [\"a_test.go\"]\n)\n" +
			"go_test(srcs = [\"b_test.go\"], pure = \"off\",\n)\n",
	})

	packages, err := read(repository)
	if err != nil {
		t.Fatal(err)
	}

	if got := leftOut(t, repository, packages); !slices.Equal(got, []string{oneTest}) {
		t.Errorf("%q left out, want %s", got, oneTest)
	}
}

// TestRulesModuleMistakes plants files that golangci-lint would skip somewhere.
func TestRulesModuleMistakes(t *testing.T) {
	t.Parallel()

	for name, mistake := range map[string]struct {
		file, text, want string
		targets          int // How many of the eight builds leave the file out.
	}{
		"a file that needs cgo":   {one, "//go:build cgo\n\n" + shared, "with cgo=false: rules/go/" + one, 4},
		"a file that refuses cgo": {one, "//go:build !cgo\n\n" + shared, "with cgo=true: rules/go/" + one, 4},
		"a file for Windows":      {"p/a_windows.go", shared, "rules/go/p/a_windows.go", 6},
		"a file that is fine":     {one, shared, "", 0},
	} {
		found := rulesUnlinted(
			t,
			plant(map[string]string{mistake.file: mistake.text, "p/b.go": shared}),
		)

		for _, problem := range found {
			if !strings.Contains(problem, mistake.want) {
				t.Errorf("%s: found %q, want %q in it", name, problem, mistake.want)
			}
		}

		if len(found) != mistake.targets {
			t.Errorf("%s: %d findings, want %d: %q", name, len(found), mistake.targets, found)
		}
	}
}

// TestPickerMistakes adds one file to a picker, or replaces one.
func TestPickerMistakes(t *testing.T) {
	t.Parallel()

	const added, darwin = "a.go", "host_darwin.go"

	for name, mistake := range map[string]struct{ file, text, want string }{
		"no driver for Windows":            {"host_windows.go", "package p\n", darwin},
		"no driver for macOS without cgo":  {darwin, "//go:build cgo\n\n" + shared, darwin},
		"no driver for macOS with cgo":     {darwin, "//go:build !cgo\n\n" + shared, darwin},
		"a call that Windows lacks":        {added, signal, added},
		"a question about the system":      {added, goos, added},
		"an import of C":                   {"a_darwin.go", cgo, "a_darwin.go"},
		"an import of x/sys":               {"a_linux.go", xsys, "a_linux.go"},
		"an import of the config":          {added, "package p\nimport _ \"" + module + "internal/config\"\n", added},
		"a file for unix":                  {added, always, added},
		"an import of its concern is fine": {added, "package p\nimport _ \"" + module + "internal/driver/hypervisor\"\n", ""},
	} {
		files := map[string]string{
			host + darwin:            shared,
			host + "host_linux.go":   driver,
			host + "host_windows.go": shared,
			treeLinux:                shared,
		}
		files[host+mistake.file] = mistake.text

		if mistake.want != "" {
			mistake.want = host + mistake.want
		}

		planted{files, mistake.want}.check(t, name)
	}
}

// TestJobMistakes adds one file to a job's package, or replaces one, and looks for
// the one finding that the mistake is about.
func TestJobMistakes(t *testing.T) {
	t.Parallel()

	const (
		folder    = "internal/driver/diskspace/"
		unix      = "//go:build unix\n\n"
		unixFile  = "a_unix.go"
		winFile   = "a_windows.go"
		more      = "b.go"
		moreUnix  = "b_unix.go"
		noWindows = "without code for windows"
		needsLine = "add the line //go:build unix"
		needsName = "end its name in _unix.go"
	)

	for name, mistake := range map[string]struct{ file, text, in, want string }{
		"nothing for Windows":             {winFile, "package p\n", unixFile, noWindows},
		"only cgo for Windows":            {winFile, cgo + "func f() {}\n", unixFile, noWindows},
		"nothing for Windows with cgo":    {winFile, "//go:build !cgo\n\n" + shared, unixFile, noWindows},
		"a shared file for one processor": {unixFile, unix[:len(unix)-2] + " && amd64\n\n" + shared, unixFile, needsLine},
		"a shared file without the line":  {moreUnix, shared, moreUnix, needsLine},
		"a shared file that names both":   {unixFile, two, unixFile, needsLine},
		"a shared file for Windows too":   {moreUnix, always, moreUnix, needsLine},
		"a shared test without the line":  {"b_unix_test.go", shared, "b_unix_test.go", needsLine},
		"a shared file with another name": {more, unix + shared, more, needsName},
		"both systems and another name":   {more, two, more, needsName},
		"a shared file that asks":         {unixFile, unix + goos, unixFile, "runtime.GOOS"},
		"asking under another name":       {unixFile, unix + asked, unixFile, "runtime.GOOS"},
		"a file for no system":            {more, "//go:build tools\n\n" + shared, more, "no system"},
		"a file for all that needs cgo":   {more, cgo, more, "needs cgo"},
		"x/sys in a file for all":         {more, xsys, more, "golang.org/x/sys/unix"},
		"a call that Windows lacks":       {more, signal, more, "syscall.SIGUSR1"},
		"an import of a driver":           {"b_linux.go", driver, "b_linux.go", "internal/driver/linux/files"},
		"x/sys in a shared file is fine":  {unixFile, unix + xsys, "", ""},
		"a test for one system is fine":   {"b_linux_test.go", xsys, "", ""},
		"cgo in a file for macOS is fine": {"b_darwin.go", cgo, "", ""},
	} {
		files := map[string]string{
			folder + "a.go":   shared,
			folder + unixFile: unix + shared,
			folder + winFile:  shared,
			treeLinux:         shared,
		}
		files[folder+mistake.file] = mistake.text

		packages, err := read(plant(files))
		if err != nil {
			t.Fatal(err)
		}

		found, want := check(packages), 0
		if mistake.want != "" {
			want = 1
		}

		got := found[folder+mistake.in]
		if len(found) != want || len(got) != want ||
			!strings.Contains(strings.Join(got, ""), mistake.want) {
			t.Errorf("%s: found %q, want only %q", name, found, mistake.want)
		}
	}
}

// TestOsdriversMistakes plants one file in the new tree, beside a job's package,
// drivers and their picker that are fine.
func TestOsdriversMistakes(t *testing.T) {
	t.Parallel()

	const (
		shares  = "//go:build unix\n\n" + shared
		windows = "//go:build windows\n\n" + shared
		module  = "internal/modules/m/internal/"
		files   = "internal/platform/osdrivers/files/"
		drivers = module + "adapters/a/osdrivers/"
		service = "internal/platform/osdrivers/service/host/a.go"
	)

	for name, mistake := range map[string]struct{ file, text, want string }{
		"nothing else":                  {"", "", ""},
		"a driver outside osdrivers":    {module + "adapters/a/a_linux.go", shared, "into a folder below"},
		"a system without a name":       {files + "b.go", windows, "path says all three"},
		"a test without a name":         {files + "b_internal_test.go", windows, "path says all three"},
		"a named internal test":         {files + "b_windows_internal_test.go", windows, ""},
		"a name that isn't kept":        {files + "b_linux_internal_test.go", shared, "name for linux"},
		"unix without its name":         {files + "b.go", shares, "end its name in _unix.go"},
		"unix and cgo":                  {files + "b_unix.go", "//go:build unix && cgo\n\n" + shared, ""},
		"unix for one processor":        {files + "b_unix.go", "//go:build unix && arm64\n\n" + shared, "with no other"},
		"the rest":                      {files + "b_other.go", "//go:build !linux\n\n" + shared, ""},
		"the rest of nothing":           {files + "b_other.go", shared, "rest of the systems"},
		"another system's driver":       {drivers + "linux/b.go", windows, "in the drivers for linux"},
		"a driver with any name":        {drivers + "linux/b/c.go", "//go:build linux\n\n" + shared, ""},
		"a picker for a small job":      {service, shared, "for a small job"},
		"a driver outside its picker":   {drivers + "host/b.go", goos, "into a folder below"},
		"a guest that needs no drivers": {module + "guest/b_linux.go", xsys, ""},
	} {
		planted := map[string]string{
			files + "a.go":         shared,
			drivers + "linux/a.go": "//go:build linux\n\n" + shared,
			drivers + "host/a.go":  shared,
			module + "guest/a.go":  shared,
			files + "a_unix.go":    shares,
			files + "a_windows.go": shared,
		}
		if mistake.file != "" {
			planted[mistake.file] = mistake.text
		}

		packages, err := read(plant(planted))
		if err != nil {
			t.Fatal(err)
		}

		var got []string
		for _, problems := range check(packages) {
			got = append(got, problems...)
		}

		if (mistake.want == "") != (len(got) == 0) ||
			!strings.Contains(strings.Join(got, "\n"), mistake.want) {
			t.Errorf("%s: found %q, want %q", name, got, mistake.want)
		}
	}
}

// TestGuestMistakes plants what stays forbidden where no host runs the code.
func TestGuestMistakes(t *testing.T) {
	t.Parallel()

	const hidden, suffixed, importer = "internal/guest/p/a_linux_internal_test.go",
		"internal/guest/p/a_unix.go", "internal/guest/q/a.go"

	for name, mistake := range map[string]planted{
		"a test whose name hides its system": {
			map[string]string{guestLinux: shared, hidden: shared}, hidden,
		},
		"a shared file that imports x/sys": {map[string]string{guest: xsys}, guest},
		"a suffix that constrains nothing": {map[string]string{suffixed: shared}, suffixed},
		"a syscall that Windows lacks":     {map[string]string{guest: signal}, guest},
		"a question about the system":      {map[string]string{guest: goos}, guest},
		"an import of a package for Linux": {map[string]string{
			guestLinux: shared, importer: "package q\nimport _ \"" + module + "internal/guest/p\"\n",
		}, importer},
		"a function that only Linux has is fine": {
			map[string]string{guest: shared, "internal/guest/p/b_linux.go": xsys}, "",
		},
	} {
		mistake.check(t, name)
	}
}
