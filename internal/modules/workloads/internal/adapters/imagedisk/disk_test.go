// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk/imagedisktest"
)

// The kernel reads the disks in images/kernel/erofstest. Here, equal trees have to give equal bytes.
func TestWriteAppliesLayers(t *testing.T) {
	t.Parallel()

	layers, merged := imagedisktest.Fixture()
	layered, err := os.ReadFile(imagedisktest.Write(t, layers...))
	flat, flatErr := os.ReadFile(imagedisktest.Write(t, merged))

	if err != nil || flatErr != nil || !bytes.Equal(layered, flat) {
		t.Errorf("applied layers differ from the flat tree: %v %v", err, flatErr)
	}
}

func TestWriteLeavesOutputEmptyAfterBadLayer(t *testing.T) {
	t.Parallel()

	out, err := os.CreateTemp(t.TempDir(), "disk-*")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = out.Close() }()

	spool := t.TempDir()
	packed := imagedisktest.Pack(t, []imagedisktest.Entry{imagedisktest.File("name", "data")})
	good := func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(packed)), nil }
	bad := func() (io.ReadCloser, error) { return nil, os.ErrNotExist }
	err = imagedisk.Write(out, spool, good, bad)

	info, statErr := out.Stat()
	if !errors.Is(err, os.ErrNotExist) || statErr != nil || info.Size() != 0 {
		t.Fatalf("output after a bad layer: %v, %v, %v", err, info, statErr)
	}

	err = os.RemoveAll(spool)
	if err != nil {
		t.Fatalf("remove the spool after a bad layer: %v", err)
	}
}

func TestWriteRefusesWhatIsTooLarge(t *testing.T) {
	t.Parallel()

	long, huge := strings.Repeat("n", 256), imagedisktest.File("huge", "")
	huge.Typeflag, huge.Size = tar.TypeReg, 9<<30
	attr := func(name, value string) imagedisktest.Entry {
		header := imagedisktest.File("f", "")
		header.PAXRecords = map[string]string{"SCHILY.xattr." + name: value}

		return header
	}
	link := func(target string) imagedisktest.Entry {
		return imagedisktest.Node(tar.TypeSymlink, "l", target, 0o777)
	}

	for name, entries := range map[string][]imagedisktest.Entry{
		"name":            {imagedisktest.File("a/"+long, "")},
		"path":            {imagedisktest.File(strings.Repeat("a/", 2100)+"f", "")},
		"link target":     {link(strings.Repeat("a/", 2100))},
		"through a link":  {link(long), imagedisktest.File("l/f", "")},
		"attribute name":  {attr("user."+long, "")},
		"attribute value": {attr("user.big", strings.Repeat("v", 1<<16))},
		"file":            {huge},
	} {
		// The header alone, so the huge file takes no room.
		var packed bytes.Buffer

		writer := tar.NewWriter(&packed)

		for _, header := range entries {
			header.Uname, header.Format = "", tar.FormatPAX
			if writer.WriteHeader(&header) != nil {
				t.Fatal(name)
			}
		}

		open := func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(packed.Bytes())), nil
		}

		out, err := os.CreateTemp(t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}

		err = imagedisk.Write(out, t.TempDir(), open)

		closeErr := out.Close()
		if closeErr != nil {
			t.Fatal(closeErr)
		}

		if err == nil || !strings.Contains(err.Error(), "can't be applied") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

type zeroLayer struct{}

func (zeroLayer) Read(data []byte) (int, error) {
	clear(data)

	return len(data), nil
}

func TestWriteStopsAnEndlessLayer(t *testing.T) {
	t.Parallel()

	// Two empty blocks end an archive, and the zeros go on.
	open := func() (io.ReadCloser, error) { return io.NopCloser(zeroLayer{}), nil }

	out, err := os.CreateTemp(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = out.Close() }()

	err = imagedisk.Write(out, t.TempDir(), open)

	if err == nil || !strings.Contains(err.Error(), "unpack to more than") {
		t.Error(err)
	}
}

// A layer comes from a registry, so none may stop the program.
func FuzzWrite(f *testing.F) {
	layers, _ := imagedisktest.Fixture()
	for _, layer := range layers {
		var packed bytes.Buffer

		writer := tar.NewWriter(&packed)

		for _, header := range layer[:8] {
			header.Uname, header.Size = "", 0
			_ = writer.WriteHeader(&header)
		}

		f.Add(packed.Bytes())
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := os.CreateTemp(t.TempDir(), "")
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = out.Close() }()

		open := func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(data)), nil }
		// An error is a fine answer.
		_ = imagedisk.Write(out, t.TempDir(), open, open)
	})
}
