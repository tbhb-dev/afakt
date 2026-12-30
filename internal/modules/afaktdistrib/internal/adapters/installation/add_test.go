// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/program"
)

const (
	programMode, textMode = 0o755, 0o644

	mainProgram = "afakt"
)

// afaktProgram is longer than the pieces that Add compares.
func afaktProgram() string { return strings.Repeat("program ", 10_000) }

// changedProgram differs only in the last byte, so nothing but the whole content tells.
func changedProgram() string { return strings.TrimSuffix(afaktProgram(), " ") + "." }

type member struct {
	name, content string
	mode          int64
	kind          byte
}

// bundle has a program that this afaktup doesn't know. Its last file could pass for
// the end of an archive.
func bundle(more ...member) []member {
	return append([]member{
		{"LICENSE", "license", textMode, tar.TypeReg},
		{mainProgram, afaktProgram(), programMode, tar.TypeReg},
		{"afakt-later", strings.Repeat("\x00", 1000), programMode, tar.TypeReg},
	}, more...)
}

func pack(t *testing.T, format tar.Format, members []member) []byte {
	t.Helper()

	var out bytes.Buffer

	writer := tar.NewWriter(&out)

	for _, item := range members {
		//nolint:exhaustruct_v5 // The rest of a header stays empty.
		err := writer.WriteHeader(&tar.Header{
			Name: item.name, Typeflag: item.kind, Mode: item.mode, Format: format,
			Size: int64(len(item.content)),
		})
		_, writeErr := io.WriteString(writer, item.content)
		check(t, errors.Join(err, writeErr))
	}

	check(t, writer.Close())

	return out.Bytes()
}

func compress(t *testing.T, content []byte) []byte {
	t.Helper()

	var out bytes.Buffer

	writer := gzip.NewWriter(&out)
	_, err := writer.Write(content)
	check(t, errors.Join(err, writer.Close()))

	return out.Bytes()
}

func add(t *testing.T, inst installation.Installation) error {
	t.Helper()

	archive := bytes.NewReader(compress(t, pack(t, tar.FormatUSTAR, bundle())))

	return inst.Add(t.Context(), "v1", archive)
}

// unixModes reports whether files here keep Unix permissions. Windows shows each file that
// can be written to as 0666.
func unixModes(t *testing.T) bool {
	t.Helper()

	path := filepath.Join(t.TempDir(), "probe")
	check(t, os.WriteFile(path, nil, 0o600))

	info, err := os.Stat(path)
	check(t, err)

	return info != nil && info.Mode().Perm() == 0o600
}

// hasMode also accepts any mode on a system without Unix permissions.
func hasMode(t *testing.T, info os.FileInfo, mode os.FileMode) bool {
	t.Helper()

	return !unixModes(t) || info.Mode() == mode
}

// addWhole adds the bundle and compares the version with it.
func addWhole(t *testing.T, inst installation.Installation) {
	t.Helper()
	check(t, add(t, inst))

	folder, members := inst.Folder("v1"), bundle()
	want := make([]string, 0, len(members)+1)

	for _, item := range members {
		want = append(want, "- "+item.name+"  "+item.content)

		info, err := os.Lstat(filepath.Join(folder, item.name))
		//nolint:gosec // The mode is a constant of this file.
		if err != nil || !hasMode(t, info, os.FileMode(item.mode)) {
			t.Errorf("%s is %v: %v", item.name, info, err)
		}
	}

	if got := list(t, folder); !slices.Equal(got, append(want, "- "+program.InUse+"  ")) {
		t.Errorf("installed %.200q", got)
	}
}

func TestRefusedArchives(t *testing.T) {
	t.Parallel()

	const entry, short = "unexpected entry", "unexpected EOF"

	whole := pack(t, tar.FormatUSTAR, bundle())
	zipped := compress(t, whole)
	damaged := bytes.Clone(zipped)
	damaged[len(damaged)-8]++ // The checksum.
	// Gzip files in a row unpack to one stream, here with a gibibyte after the bundle.
	large := slices.Concat(zipped, bytes.Repeat(compress(t, make([]byte, 1<<20)), 1<<10))

	with := func(name string, kind byte) []byte {
		return compress(t, pack(t, tar.FormatUSTAR, bundle(member{name, "", programMode, kind})))
	}

	for name, test := range map[string]struct {
		archive []byte
		reason  string
	}{
		"path":             {with("../escaped", tar.TypeReg), entry},
		"dot at the end":   {with("afaktup.", tar.TypeReg), entry},
		"twice":            {with("afakt", tar.TypeReg), entry},
		"other case":       {with("Afakt", tar.TypeReg), entry},
		"lock file":        {with("IN-USE", tar.TypeReg), entry},
		"symbolic link":    {with("link", tar.TypeSymlink), entry},
		"folder":           {with("folder", tar.TypeDir), entry},
		"other format":     {compress(t, pack(t, tar.FormatGNU, bundle())), entry},
		"no files":         {compress(t, pack(t, tar.FormatUSTAR, nil)), short},
		"no end":           {compress(t, whole[:len(whole)-1024]), short},
		"half an end":      {compress(t, whole[:len(whole)-512]), short},
		"cut in a file":    {compress(t, whole[:514]), short},
		"cut in a header":  {compress(t, whole[:100]), short},
		"cut while zipped": {zipped[:len(zipped)-9], short},
		"damaged checksum": {damaged, "invalid checksum"},
		"not zipped":       {whole, "invalid header"},
		"too large":        {large, "more than 1073741824 bytes"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			inst := install(t)
			staging := filepath.Join(inst.Root, "staging")
			write(t, filepath.Join(staging, "download"), "kept")

			err := inst.Add(t.Context(), "v1", bytes.NewReader(test.archive))
			if err == nil || !strings.Contains(err.Error(), test.reason) || has(t, inst, "v1") {
				t.Errorf("added it, or failed for another reason: %v", err)
			}

			if left := list(t, staging); !slices.Equal(left, []string{"- download  kept"}) {
				t.Errorf("staging has %q", left)
			}

			addWhole(t, inst)
		})
	}
}

func TestAddChecksTheVersion(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "1", "..", "v/../../x", `v\x`, "v1."} {
		err := install(t).Add(t.Context(), name, strings.NewReader(""))
		if err == nil || !strings.Contains(err.Error(), "not the name of a version") {
			t.Errorf("%q: %v", name, err)
		}
	}
}

func TestAddRepairs(t *testing.T) {
	t.Parallel()

	inst := install(t) // It has no staging folder yet.
	addWhole(t, inst)

	private, err := os.Stat(filepath.Join(inst.Root, "staging"))
	if err != nil || !hasMode(t, private, os.ModeDir|folderMode) {
		t.Errorf("staging is %v: %v", private, err)
	}

	folder := inst.Folder("v1")
	license, afakt := filepath.Join(folder, "LICENSE"), filepath.Join(folder, "afakt")
	later, inUse := filepath.Join(folder, "afakt-later"), filepath.Join(folder, program.InUse)

	stat := func(path string) os.FileInfo {
		info, err := os.Stat(path)
		check(t, err)

		return info
	}

	// A running program may hold the lock file, whatever its mode.
	check(t, errors.Join(os.Remove(license),
		os.WriteFile(afakt, []byte(changedProgram()), fileMode), os.Chmod(inUse, 0o400)))

	equal, locked := stat(later), stat(inUse)

	addWhole(t, inst)

	if !os.SameFile(equal, stat(later)) || !os.SameFile(locked, stat(inUse)) {
		t.Error("replaced a file that was fine")
	}

	check(t, errors.Join(os.Chmod(afakt, fileMode), os.Remove(inUse),
		os.WriteFile(license, []byte("license, and more"), fileMode)))
	addWhole(t, inst)
}

// Windows refuses to replace a file that a program has open. No afaktup repairs
// anything there yet, because Use makes no links.
func TestAddRepairsAnOpenFile(t *testing.T) {
	t.Parallel()

	if programs.New().Executable("x") != "x" {
		t.Skip("this system doesn't replace an open file")
	}

	inst := install(t)
	addWhole(t, inst)

	path := filepath.Join(inst.Folder("v1"), mainProgram)
	check(t, os.WriteFile(path, []byte(changedProgram()), fileMode))

	reader, err := os.Open(path) //nolint:gosec // The test's own file.
	check(t, err)

	defer func() { _ = reader.Close() }()

	addWhole(t, inst)

	old, err := io.ReadAll(reader)
	if err != nil || string(old) != changedProgram() {
		t.Errorf("who had the file open now reads %.200q: %v", old, err)
	}
}

func TestAddFinishesARepair(t *testing.T) {
	t.Parallel()

	inst := install(t)
	addWhole(t, inst)

	// A folder in the place of the second file stops the repair after the first.
	folder := inst.Folder("v1")
	afakt := filepath.Join(folder, "afakt")
	check(t, errors.Join(os.Remove(filepath.Join(folder, "LICENSE")), os.Remove(afakt)))
	write(t, filepath.Join(afakt, "theirs"), "")

	err := add(t, inst)
	if err == nil || len(list(t, folder)) != 4 {
		t.Fatalf("the repair didn't stop halfway: %v", err)
	}

	// A run that was killed also leaves this.
	write(t, filepath.Join(inst.Root, "staging", "unpacked", "afakt"), "half")
	check(t, os.RemoveAll(afakt))
	addWhole(t, inst)
}

// entries describes the files of an archive and the lock file as list does. It counts
// their names without regard to case.
func entries(t *testing.T, archive []byte) ([]string, int) {
	t.Helper()

	found, names := []string{"- " + program.InUse + "  "}, map[string]bool{program.InUse: true}

	for reader := tar.NewReader(bytes.NewReader(archive)); ; {
		header, err := reader.Next()
		if err != nil || header == nil {
			if !errors.Is(err, io.EOF) {
				t.Error(err)
			}

			return found, len(names)
		}

		content, err := io.ReadAll(reader)
		check(t, err)

		names[strings.ToLower(header.Name)] = true
		found = append(found, "- "+header.Name+"  "+string(content))
	}
}

// FuzzUnpack takes the archive before its compression, because random changes to the
// compressed one hardly ever get past its checksum.
func FuzzUnpack(f *testing.F) {
	f.Fuzz(func(t *testing.T, archive []byte) {
		folder := filepath.Join(t.TempDir(), "unpacked")
		unpackErr := installation.Unpack(bytes.NewReader(compress(t, archive)), folder)

		got := list(t, folder)
		if unpackErr != nil {
			if slices.Contains(got, "- "+program.InUse+"  ") {
				t.Errorf("refused, and looks complete: %q", got)
			}

			return
		}

		want, names := entries(t, archive)

		slices.Sort(got)
		slices.Sort(want)

		if !slices.Equal(got, want) || names != len(want) || names == 1 {
			t.Errorf("unpacked %q, want %q", got, want)
		}
	})
}
