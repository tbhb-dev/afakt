// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	child, windows = "AFAKT_TEST_CHILD", "windows"
	asCurrent      = "a folder as current"
)

// With the variable set, the test binary says which afakt-workload it would
// start, once its input closes.
func TestMain(m *testing.M) {
	if os.Getenv(child) == "1" {
		_, _ = os.Stdout.WriteString("up\n")
		_, _ = io.Copy(io.Discard, os.Stdin)

		path, err := files.Beside(exe("afakt-workload"))
		if err != nil {
			os.Exit(1)
		}

		_, _ = os.Stdout.WriteString(path)

		os.Exit(0)
	}

	os.Exit(m.Run())
}

func exe(name string) string {
	if runtime.GOOS == windows {
		return name + ".exe"
	}

	return name
}

type entry struct {
	name, content string
	kind          byte
	size          int64 // Claimed instead of the content's length.
}

func file(name, content string) entry {
	return entry{name: name, content: content, kind: 0, size: 0}
}

func link(name string, kind byte) entry {
	return entry{name: name, content: "", kind: kind, size: 0}
}

func bundle(content string) []entry {
	return []entry{
		file("LICENSE", "license"),
		file(exe("afakt"), content),
		file(exe("afakt-workload"), "workload "+content),
	}
}

func pack(t *testing.T, entries []entry, padding int) []byte {
	t.Helper()

	var out bytes.Buffer

	zipped, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	check(t, err)

	writer := tar.NewWriter(zipped)

	for _, item := range entries {
		//nolint:exhaustruct_v5 // The rest of a header stays empty.
		header := &tar.Header{
			Name:     item.name,
			Typeflag: tar.TypeReg,
			Mode:     0o600,
			Size:     int64(len(item.content)),
		}
		if item.kind != 0 {
			header.Typeflag, header.Linkname, header.Size = item.kind, "/etc/passwd", 0
		}

		if item.size != 0 {
			header.Size = item.size
		}

		check(t, writer.WriteHeader(header))

		if item.kind == 0 {
			_, err = writer.Write([]byte(item.content))
			check(t, err)
		}
	}

	// A claimed size has no content, so the tar can't be closed.
	_ = writer.Close()

	for range padding {
		_, err = zipped.Write(make([]byte, 1<<20))
		check(t, err)
	}

	check(t, zipped.Close())

	return out.Bytes()
}

// sparse is a bundle whose license is a few bytes of the stream and unpacks to
// realSize. [tar.Writer] writes no sparse files, so this turns a plain entry into
// the extended header that declares one.
func sparse(t *testing.T, realSize int64) []byte {
	t.Helper()

	var records, out bytes.Buffer

	for _, record := range []string{
		"GNU.sparse.major=1", "GNU.sparse.minor=0", "GNU.sparse.name=LICENSE",
		"GNU.sparse.realsize=" + strconv.FormatInt(realSize, 10),
	} {
		// The length counts its own two digits, a space and a newline.
		fmt.Fprintf(&records, "%d %s\n", len(record)+4, record)
	}

	// A map without any data: the whole file is one hole.
	content := append(
		[]entry{file("x", records.String()), file("LICENSE", "0\n"+strings.Repeat("\x00", 510))},
		bundle("new")[1:]...,
	)
	zipped, err := gzip.NewReader(bytes.NewReader(pack(t, content, 0)))
	check(t, err)
	_, err = out.ReadFrom(zipped)
	check(t, err)

	// Change the type of the first header, and with it the checksum.
	header := out.Bytes()[:512]
	header[156] = tar.TypeXHeader
	copy(header[148:156], "        ")

	sum := 0
	for _, b := range header {
		sum += int(b)
	}

	copy(header[148:156], fmt.Sprintf("%06o\x00 ", sum))

	var packed bytes.Buffer

	writer := gzip.NewWriter(&packed)
	_, err = writer.Write(out.Bytes())
	check(t, errors.Join(err, writer.Close()))

	return packed.Bytes()
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

type fixture struct {
	installation.Installation

	root, links string
}

func setUp(t *testing.T) fixture {
	t.Helper()

	// macOS temporary folders are behind a link.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)

	root, links := filepath.Join(dir, "root"), filepath.Join(dir, "bin")
	if runtime.GOOS == windows {
		links = ""
	}

	return fixture{Installation: installation.New(root, links), root: root, links: links}
}

func (inst fixture) add(t *testing.T, version string) {
	t.Helper()
	check(t, inst.Add(version, bytes.NewReader(pack(t, bundle(version), 0))))
}

// program is what a start through the fixed path finds.
func (inst fixture) program() string {
	path := filepath.Join(inst.root, "current", exe("afakt"))
	if inst.links != "" {
		path = filepath.Join(inst.links, "afakt")
	}

	return path
}

func read(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path) //nolint:gosec // The test's own file.
	check(t, err)

	return string(content)
}

func (inst fixture) state(t *testing.T, current, previous string, versions ...string) {
	t.Helper()

	gotCurrent, currentErr := inst.Current()
	gotPrevious, previousErr := inst.Previous()
	got, err := inst.Versions()
	check(t, errors.Join(currentErr, previousErr, err))

	if gotCurrent != current || gotPrevious != previous || !slices.Equal(got, versions) {
		t.Errorf("current %q, previous %q, versions %q; want %q, %q, %q",
			gotCurrent, gotPrevious, got, current, previous, versions)
	}
}

func is(t *testing.T, err, want error) {
	t.Helper()

	if !errors.Is(err, want) {
		t.Errorf("error %v; want %v", err, want)
	}
}

func TestVersionsSideBySide(t *testing.T) {
	t.Parallel()

	inst := setUp(t)
	inst.state(t, "", "")

	inst.add(t, "1.0.0")
	inst.add(t, "1.1.0")
	inst.state(t, "", "", "1.0.0", "1.1.0")
	check(t, inst.Use("1.0.0"))
	inst.state(t, "1.0.0", "", "1.0.0", "1.1.0")
	check(t, inst.Use("1.1.0"))
	check(t, inst.Use("1.1.0")) // Using it again keeps the previous one.
	inst.state(t, "1.1.0", "1.0.0", "1.0.0", "1.1.0")

	if got := read(t, inst.program()); got != "1.1.0" {
		t.Errorf("the fixed path leads to %q", got)
	}

	is(t, inst.Remove("1.1.0"), installation.ErrCurrent)
	is(t, inst.Remove("2.0.0"), installation.ErrNotInstalled)
	is(t, inst.Use("2.0.0"), installation.ErrNotInstalled)
	check(t, inst.Remove("1.0.0"))
	inst.state(t, "1.1.0", "", "1.1.0")

	for _, name := range []string{"", "..", "../x", "a/b", ".new-1", "1.", `a\b`} {
		for _, err := range []error{inst.Add(name, strings.NewReader("")), inst.Use(name), inst.Remove(name)} {
			if err == nil || !strings.Contains(err.Error(), "not a version name") {
				t.Errorf("version name %q: %v", name, err)
			}
		}
	}
}

func TestRefusedArchives(t *testing.T) {
	t.Parallel()

	good := bundle("new")

	for name, archive := range map[string][]byte{
		"leaves the folder": pack(t, append(bundle("new"), file("../escaped", "x")), 0),
		"another file":      pack(t, append(bundle("new"), file("extra", "x")), 0),
		"symbolic link":     pack(t, []entry{good[0], link(exe("afakt"), tar.TypeSymlink), good[2]}, 0),
		"hard link":         pack(t, []entry{good[0], link(exe("afakt"), tar.TypeLink), good[2]}, 0),
		"twice":             pack(t, append(bundle("new"), good[1]), 0),
		"missing":           pack(t, good[:2], 0),
		"claims too much":   pack(t, []entry{{name: "LICENSE", content: "", kind: 0, size: 2 << 30}}, 0),
		"padded too far":    pack(t, good, 1025),
		"sparse":            sparse(t, 1<<30+1),
		"cut off":           pack(t, good, 0)[:40],
		"not gzip":          []byte("plain"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			inst := setUp(t)

			err := inst.Add("1.0.0", bytes.NewReader(archive))
			if err == nil {
				t.Fatal("added it")
			}

			left, err := os.ReadDir(filepath.Join(inst.root, "versions"))
			check(t, err)

			if len(left) != 0 {
				t.Errorf("left %v", left)
			}
		})
	}
}

func TestAddRepairs(t *testing.T) {
	t.Parallel()

	inst := setUp(t)
	inst.add(t, "1.0.0")

	folder := filepath.Join(inst.root, "versions", "1.0.0")
	program, license := filepath.Join(folder, exe("afakt")), filepath.Join(folder, "LICENSE")

	// Leftovers of a run that stopped half way.
	leftover := filepath.Join(inst.root, "versions", ".new-1")
	check(t, os.Mkdir(leftover, 0o700))
	check(t, os.Remove(license))
	check(t, os.WriteFile(program, []byte("1.0.X"), 0o600))

	// An unchanged file keeps its identity.
	untouched := filepath.Join(folder, exe("afakt-workload"))
	before, err := os.Stat(untouched)
	check(t, err)

	inst.add(t, "1.0.0")

	after, err := os.Stat(untouched)
	check(t, err)

	if read(t, program) != "1.0.0" || read(t, license) != "license" || !os.SameFile(before, after) {
		t.Error("didn't restore only what differed")
	}

	_, err = os.Stat(leftover)
	is(t, err, os.ErrNotExist)

	if runtime.GOOS != windows {
		check(t, os.Chmod(program, 0o600))
		inst.add(t, "1.0.0")

		info, err := os.Stat(program)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("mode %v: %v", info, err)
		}
	}
}

// A changed file is replaced, not written over: whoever has it open keeps it, and
// macOS judges the signature of a new file.
func TestRepairMakesNewFiles(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == windows {
		t.Skip("Windows replaces no open file")
	}

	inst := setUp(t)
	inst.add(t, "1.0.0")

	program := filepath.Join(inst.root, "versions", "1.0.0", "afakt")
	check(t, os.WriteFile(program, []byte("1.0.X"), 0o600))

	changed, err := os.Open(program) //nolint:gosec // Its own file.
	check(t, err)

	defer func() { _ = changed.Close() }()

	inst.add(t, "1.0.0")

	old, err := io.ReadAll(changed)
	if err != nil || string(old) != "1.0.X" {
		t.Errorf("wrote over the changed file: %q, %v", old, err)
	}
}

func TestForeignStaysUntouched(t *testing.T) {
	t.Parallel()

	// Each case puts something of someone else's where the installation goes.
	cases := map[string]func(inst fixture) string{
		asCurrent: func(inst fixture) string { return filepath.Join(inst.root, "current") },
	}
	if runtime.GOOS != windows {
		cases["a plain program"] = func(inst fixture) string { return filepath.Join(inst.links, "afakt") }
		cases["a link elsewhere"] = func(inst fixture) string { return filepath.Join(inst.links, "afakt-workload") }
	}

	for name, place := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			inst := setUp(t)
			inst.add(t, "1.0.0")

			path := place(inst)
			check(t, os.MkdirAll(filepath.Dir(path), 0o700))

			switch name {
			case asCurrent:
				check(t, os.Mkdir(path, 0o700))
			case "a link elsewhere":
				check(t, os.Symlink(inst.root, path))
			default:
				check(t, os.WriteFile(path, []byte("theirs"), 0o600))
			}

			before, err := os.Lstat(path)
			check(t, err)

			err = inst.Use("1.0.0")
			if !errors.Is(err, installation.ErrForeign) || !strings.Contains(err.Error(), path) {
				t.Errorf("error %v; want one that names %s", err, path)
			}

			after, err := os.Lstat(path)
			check(t, err)

			if !os.SameFile(before, after) {
				t.Error("replaced it")
			}

			// Nothing else changed either.
			if name != asCurrent {
				inst.state(t, "", "", "1.0.0")
			}
		})
	}
}

// startsUntil reads through the fixed path, as a program that starts does.
func startsUntil(t *testing.T, target string, done <-chan struct{}) {
	t.Helper()

	for {
		select {
		case <-done:
			return
		default:
		}

		content, err := os.ReadFile(target) //nolint:gosec // The test's own file.
		if err != nil || (string(content) != "0" && string(content) != "1") {
			t.Errorf("found %q: %v", content, err)

			return
		}
	}
}

// Runs add and switch at once, while programs start through the fixed path.
func TestConcurrentRuns(t *testing.T) {
	t.Parallel()

	inst := setUp(t)
	inst.add(t, "0")
	check(t, inst.Use("0"))

	var runs, reader sync.WaitGroup

	done := make(chan struct{})

	reader.Go(func() { startsUntil(t, inst.program(), done) })

	archives := [][]byte{pack(t, bundle("0"), 0), pack(t, bundle("1"), 0)}

	for run := range 8 {
		runs.Go(func() {
			version := []string{"0", "1"}[run%2]

			for range 10 {
				err := errors.Join(
					inst.Add(version, bytes.NewReader(archives[run%2])),
					inst.Use(version),
				)
				if err != nil {
					t.Error(err)
				}
			}
		})
	}

	runs.Wait()
	close(done)
	reader.Wait()
}

// afakt has to start the afakt-workload of its own version, also when an update
// moves the fixed path while it runs.
func TestStartedThroughTheFixedPath(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	check(t, err)

	program := read(t, self)
	inst := setUp(t)

	for _, version := range []string{"1.0.0", "1.1.0"} {
		check(t, inst.Add(version, bytes.NewReader(pack(t, bundle(program), 0))))
	}

	check(t, inst.Use("1.0.0"))

	//nolint:gosec // This test's own program.
	command := exec.CommandContext(t.Context(), inst.program())

	command.Env = append(os.Environ(), child+"=1")

	var out strings.Builder

	stdin, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	stdout, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	check(t, command.Start())

	_, err = io.ReadFull(stdout, make([]byte, len("up\n")))
	check(t, err)
	check(t, inst.Use("1.1.0"))
	check(t, stdin.Close())

	_, err = io.Copy(&out, stdout)
	check(t, errors.Join(err, command.Wait()))

	want := filepath.Join(inst.root, "versions", "1.0.0", exe("afakt-workload"))
	if out.String() != want {
		t.Errorf("would start %q; want %q", out.String(), want)
	}
}
