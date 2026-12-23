// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
)

type entry = tar.Header

// An entry's content is its user name, repeated to its size.
func file(name, data string) entry {
	//nolint:exhaustruct_v5 // The rest stays empty.
	return entry{
		Typeflag: tar.TypeReg, Name: name, Mode: 0o644, ModTime: time.Unix(1e9, 0),
		Uname: data, Size: int64(len(data)),
	}
}

func node(kind byte, name, link string, mode int64) entry {
	//nolint:exhaustruct_v5 // As above.
	return entry{Typeflag: kind, Name: name, Linkname: link, Mode: mode}
}

// Two layers that delete, replace and link, and the same file system written out flat.
func fixture() ([][]entry, []entry) {
	tool := file("usr/bin/tool", strings.Repeat("tool", 3000))
	tool.Mode, tool.Uid, tool.Gid = 0o4755, 1000, 70000
	tool.PAXRecords = map[string]string{"SCHILY.xattr.user.note": "kept"}
	through := tool
	through.Name = "bin/tool" // bin links to /usr/bin
	null := node(tar.TypeChar, "null", "", 0o666)
	null.Devmajor, null.Devminor = 1, 3
	//nolint:prealloc // A short list.
	top := []entry{node(tar.TypeSymlink, "bin", "/usr/bin", 0o777), null}

	for _, name := range []string{"./", "etc", "opt", "usr", "usr/bin"} {
		top = append(top, node(tar.TypeDir, name, "", 0o755))
	}

	many := make([]entry, 0, 300) // enough for a folder of several blocks

	for i := range 300 {
		many = append(many, file("opt/many-"+strconv.Itoa(i), ""))
	}

	old := []entry{file("etc/name", "old"), file("etc/gone", "x"), file("opt/old", "x")}
	lower := slices.Concat(top, old)

	upper := append([]entry{
		file("etc/name", "new"), file("etc/.wh.gone", ""), file("../../etc/up", "up"), through,
		node(tar.TypeLink, "etc/tool", "bin/tool", 0), file("opt/.wh..wh..opq", ""),
	}, many...)
	merged := append(append(top, file("etc/name", "new"), file("etc/up", "up"), tool,
		node(tar.TypeLink, "etc/tool", "usr/bin/tool", 0)), many...)

	return [][]entry{lower, upper}, merged
}

func pack(t *testing.T, entries []entry) []byte {
	t.Helper()

	var out bytes.Buffer

	writer := tar.NewWriter(&out)

	for _, header := range entries {
		data := header.Uname
		header.Uname, header.Format = "", tar.FormatPAX
		err := writer.WriteHeader(&header)
		_, writeErr := io.WriteString(writer, data)

		if err != nil || writeErr != nil {
			t.Fatal(err, writeErr)
		}
	}

	if writer.Close() != nil {
		t.Fatal("the archive didn't close")
	}

	return out.Bytes()
}

func write(t *testing.T, layers ...[]entry) string {
	t.Helper()

	opened := make([]imagedisk.Layer, 0, len(layers))

	for _, layer := range layers {
		packed := pack(t, layer)
		open := func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(packed)), nil }
		opened = append(opened, open)
	}

	out, err := os.CreateTemp(t.TempDir(), "*.erofs")
	if err == nil {
		err = errors.Join(imagedisk.Write(out, t.TempDir(), opened...), out.Close())
	}

	if err != nil {
		t.Fatal(err)
	}

	return out.Name()
}

// The kernel reads the disks in TestKernelMounts. Here, equal trees have to give equal bytes.
func TestWriteAppliesLayers(t *testing.T) {
	t.Parallel()

	layers, merged := fixture()
	layered, err := os.ReadFile(write(t, layers...))
	flat, flatErr := os.ReadFile(write(t, merged))

	if err != nil || flatErr != nil || !bytes.Equal(layered, flat) {
		t.Errorf("applied layers differ from the flat tree: %v %v", err, flatErr)
	}
}

func TestWriteRefusesWhatIsTooLarge(t *testing.T) {
	t.Parallel()

	long, huge := strings.Repeat("n", 256), file("huge", "")
	huge.Typeflag, huge.Size = tar.TypeReg, 9<<30
	attr := func(name, value string) entry {
		header := file("f", "")
		header.PAXRecords = map[string]string{"SCHILY.xattr." + name: value}

		return header
	}
	link := func(target string) entry { return node(tar.TypeSymlink, "l", target, 0o777) }

	for name, entries := range map[string][]entry{
		"name":            {file("a/"+long, "")},
		"path":            {file(strings.Repeat("a/", 2100)+"f", "")},
		"link target":     {link(strings.Repeat("a/", 2100))},
		"through a link":  {link(long), file("l/f", "")},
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
		if err == nil || !strings.Contains(err.Error(), "can't be applied") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)

	return len(p), nil
}

func TestWriteStopsAnEndlessLayer(t *testing.T) {
	t.Parallel()

	// Two empty blocks end an archive, and the zeros go on.
	open := func() (io.ReadCloser, error) { return io.NopCloser(zeros{}), nil }

	out, err := os.CreateTemp(t.TempDir(), "")
	if err == nil {
		err = imagedisk.Write(out, t.TempDir(), open)
	}

	if err == nil || !strings.Contains(err.Error(), "unpack to more than") {
		t.Error(err)
	}
}

// A layer comes from a registry, so none may stop the program.
func FuzzWrite(f *testing.F) {
	layers, _ := fixture()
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
