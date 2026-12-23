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
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
)

const windows = "windows"

func exe(name string) string {
	if runtime.GOOS == windows {
		return name + ".exe"
	}

	return name
}

type entry struct {
	name, content string
	kind          byte
}

func bundle(content string) []entry {
	return []entry{
		{"LICENSE", "license", tar.TypeReg},
		{exe("afakt"), content, tar.TypeReg},
		{exe("afakt-workload"), "workload " + content, tar.TypeReg},
	}
}

func pack(t *testing.T, format tar.Format, entries []entry, padding int) []byte {
	t.Helper()

	var out bytes.Buffer

	zipped, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	check(t, err)

	writer := tar.NewWriter(zipped)

	for _, item := range entries {
		//nolint:exhaustruct_v5 // The rest of a header stays empty.
		header := &tar.Header{
			Name:     item.name,
			Typeflag: item.kind,
			Format:   format,
			Size:     int64(len(item.content)),
		}
		check(t, writer.WriteHeader(header))

		_, err = writer.Write([]byte(item.content))
		check(t, err)
	}

	check(t, writer.Close())

	for range padding {
		_, err = zipped.Write(make([]byte, 1<<20))
		check(t, err)
	}

	check(t, zipped.Close())

	return out.Bytes()
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// setUp returns an installation and its folder of versions.
func setUp(t *testing.T) (installation.Installation, string) {
	t.Helper()

	root := t.TempDir()

	return installation.New(root), filepath.Join(root, "versions")
}

func add(t *testing.T, inst installation.Installation, version string) {
	t.Helper()
	check(t, inst.Add(version, bytes.NewReader(pack(t, tar.FormatUSTAR, bundle(version), 0))))
}

func read(t *testing.T, path string) string {
	t.Helper()

	content, err := os.ReadFile(path) //nolint:gosec // The test's own file.
	check(t, err)

	return string(content)
}

func TestVersionsSideBySide(t *testing.T) {
	t.Parallel()

	inst, versions := setUp(t)
	add(t, inst, "1.0.0")
	add(t, inst, "1.1.0")

	for _, version := range []string{"1.0.0", "1.1.0"} {
		if got := read(t, filepath.Join(versions, version, exe("afakt"))); got != version {
			t.Errorf("%s holds %q", version, got)
		}
	}

	for _, name := range []string{"", "..", "../x", "a/b", ".new-1", "1.", `a\b`} {
		err := inst.Add(name, strings.NewReader(""))
		if !strings.Contains(fmt.Sprint(err), "not a version name") {
			t.Errorf("version name %q: %v", name, err)
		}
	}

	// A file where a version's folder goes is someone else's.
	theirs := filepath.Join(versions, "2.0.0")
	check(t, os.WriteFile(theirs, []byte("theirs"), 0o600))

	err := inst.Add("2.0.0", bytes.NewReader(pack(t, tar.FormatUSTAR, bundle("2"), 0)))
	if !errors.Is(err, installation.ErrForeign) || !strings.Contains(fmt.Sprint(err), theirs) ||
		read(t, theirs) != "theirs" {
		t.Errorf("error %v; want one that names %s", err, theirs)
	}
}

func TestRefusedArchives(t *testing.T) {
	t.Parallel()

	good, ustar := bundle("new"), tar.FormatUSTAR
	with := func(extra entry) []byte { return pack(t, ustar, append(bundle("new"), extra), 0) }

	for name, archive := range map[string][]byte{
		"leaves the folder": with(entry{"../escaped", "x", tar.TypeReg}),
		"another file":      with(entry{"extra", "x", tar.TypeReg}),
		"twice":             with(good[1]),
		"symbolic link":     pack(t, ustar, []entry{good[0], {exe("afakt"), "", tar.TypeSymlink}, good[2]}, 0),
		"missing":           pack(t, ustar, good[:2], 0),
		"another format":    pack(t, tar.FormatGNU, good, 0),
		"too large":         pack(t, ustar, good, 1025),
		"cut off":           pack(t, ustar, good, 0)[:40],
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			inst, versions := setUp(t)

			err := inst.Add("1.0.0", bytes.NewReader(archive))
			if err == nil {
				t.Fatal("added it")
			}

			left, err := os.ReadDir(versions)
			check(t, err)

			if len(left) != 0 {
				t.Errorf("left %v", left)
			}
		})
	}
}

func TestAddRepairs(t *testing.T) {
	t.Parallel()

	inst, versions := setUp(t)
	add(t, inst, "1.0.0")

	folder := filepath.Join(versions, "1.0.0")
	program, license := filepath.Join(folder, exe("afakt")), filepath.Join(folder, "LICENSE")
	untouched := filepath.Join(folder, exe("afakt-workload"))

	// Leftovers of a run that stopped half way.
	leftover := filepath.Join(versions, ".new-1")
	check(t, os.Mkdir(leftover, 0o700))
	check(t, os.Remove(license))
	check(t, os.WriteFile(program, []byte("1.0.X"), 0o600))

	before, err := os.Stat(untouched)
	check(t, err)

	// A changed file is replaced, not written over: whoever has it open keeps it,
	// and macOS judges the signature of a new file. Windows allows no such rename.
	var open io.Reader = strings.NewReader("1.0.X")

	if runtime.GOOS != windows {
		file, err := os.Open(program) //nolint:gosec // Its own file.
		check(t, err)

		defer func() { _ = file.Close() }()

		open = file
	}

	add(t, inst, "1.0.0")

	after, err := os.Stat(untouched)
	check(t, err)

	_, gone := os.Stat(leftover)
	kept, err := io.ReadAll(open)
	check(t, err)

	if read(t, program) != "1.0.0" || read(t, license) != "license" || string(kept) != "1.0.X" ||
		!os.SameFile(before, after) || gone == nil {
		t.Error("didn't restore only what differed in new files, or kept the leftover")
	}

	if runtime.GOOS != windows {
		check(t, os.Chmod(program, 0o600))
		add(t, inst, "1.0.0")

		info, err := os.Stat(program)
		if err != nil || info.Mode().Perm() != 0o755 {
			t.Errorf("mode %v: %v", info, err)
		}
	}
}

// Without the lock, one run would sweep away what another is unpacking.
func TestConcurrentRuns(t *testing.T) {
	t.Parallel()

	inst, _ := setUp(t)
	archive := pack(t, tar.FormatUSTAR, bundle("1"), 0)

	var runs sync.WaitGroup

	for run := range 8 {
		runs.Go(func() {
			for range 10 {
				err := inst.Add(strconv.Itoa(run%2), bytes.NewReader(archive))
				if err != nil {
					t.Error(err)
				}
			}
		})
	}

	runs.Wait()
}
