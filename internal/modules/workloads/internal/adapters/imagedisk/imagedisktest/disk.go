// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package imagedisktest makes image layers for tests, and disks from them.
package imagedisktest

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

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/imagedisk"
)

// Entry is one entry of a layer. Its user name stands for its content.
type Entry = tar.Header

// File is a regular file that holds data.
func File(name, data string) Entry {
	//nolint:exhaustruct_v5,mnd // The rest stays empty, and any fixed time does.
	return Entry{
		Typeflag: tar.TypeReg, Name: name, Mode: 0o644, ModTime: time.Unix(1e9, 0),
		Uname: data, Size: int64(len(data)),
	}
}

// Node is an entry without content, such as a folder, a link or a device.
func Node(kind byte, name, link string, mode int64) Entry {
	//nolint:exhaustruct_v5 // As above.
	return Entry{Typeflag: kind, Name: name, Linkname: link, Mode: mode}
}

// Fixture is two layers that delete, replace and link, and the same file system written out flat.
//
//nolint:mnd // The numbers are the fixture.
func Fixture() ([][]Entry, []Entry) {
	tool := File("usr/bin/tool", strings.Repeat("tool", 3000))
	tool.Mode, tool.Uid, tool.Gid = 0o4755, 1000, 70000
	tool.PAXRecords = map[string]string{"SCHILY.xattr.user.note": "kept"}
	through := tool
	through.Name = "bin/tool" // bin links to /usr/bin
	null := Node(tar.TypeChar, "null", "", 0o666)
	null.Devmajor, null.Devminor = 1, 3
	//nolint:prealloc // A short list.
	top := []Entry{Node(tar.TypeSymlink, "bin", "/usr/bin", 0o777), null}

	for _, name := range []string{"./", "etc", "opt", "usr", "usr/bin"} {
		top = append(top, Node(tar.TypeDir, name, "", 0o755))
	}

	many := make([]Entry, 0, 300) // enough for a folder of several blocks

	for i := range 300 {
		many = append(many, File("opt/many-"+strconv.Itoa(i), ""))
	}

	old := []Entry{File("etc/name", "old"), File("etc/gone", "x"), File("opt/old", "x")}
	lower := slices.Concat(top, old)

	upper := append([]Entry{
		File("etc/name", "new"), File("etc/.wh.gone", ""), File("../../etc/up", "up"), through,
		Node(tar.TypeLink, "etc/tool", "bin/tool", 0), File("opt/.wh..wh..opq", ""),
	}, many...)
	merged := append(append(top, File("etc/name", "new"), File("etc/up", "up"), tool,
		Node(tar.TypeLink, "etc/tool", "usr/bin/tool", 0)), many...)

	return [][]Entry{lower, upper}, merged
}

// Pack makes a layer's archive.
func Pack(tb testing.TB, entries []Entry) []byte {
	tb.Helper()

	var out bytes.Buffer

	writer := tar.NewWriter(&out)

	for _, header := range entries {
		data := header.Uname
		header.Uname, header.Format = "", tar.FormatPAX
		err := writer.WriteHeader(&header)
		_, writeErr := io.WriteString(writer, data)

		if err != nil || writeErr != nil {
			tb.Fatal(err, writeErr)
		}
	}

	if writer.Close() != nil {
		tb.Fatal("the archive didn't close")
	}

	return out.Bytes()
}

// Write makes a disk from the layers and returns its path.
func Write(tb testing.TB, layers ...[]Entry) string {
	tb.Helper()

	opened := make([]imagedisk.Layer, 0, len(layers))

	for _, layer := range layers {
		packed := Pack(tb, layer)
		open := func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(packed)), nil }
		opened = append(opened, open)
	}

	out, err := os.CreateTemp(tb.TempDir(), "*.erofs")
	if err == nil {
		err = errors.Join(imagedisk.Write(out, tb.TempDir(), opened...), out.Close())
	}

	if err != nil {
		tb.Fatal(err)
	}

	return out.Name()
}
