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
	return entry{
		Typeflag: tar.TypeReg, Name: name, Mode: 0o644, Uname: data, Size: int64(len(data)), ModTime: time.Unix(1e9, 0),
	}
}

func node(kind byte, name, link string, mode int64) entry { return entry{Typeflag: kind, Name: name, Linkname: link, Mode: mode} }

// Two layers that delete, replace and link, and the same file system written out flat.
func fixture() (layers [][]entry, merged []entry) {
	tool := file("usr/bin/tool", strings.Repeat("tool", 3000))
	tool.Mode, tool.Uid, tool.Gid, tool.PAXRecords = 0o4755, 1000, 70000, map[string]string{"SCHILY.xattr.user.note": "kept"}
	through := tool
	through.Name = "bin/tool" // bin links to /usr/bin
	null := node(tar.TypeChar, "null", "", 0o666)
	null.Devmajor, null.Devminor = 1, 3
	top := []entry{node(tar.TypeSymlink, "bin", "/usr/bin", 0o777), null}
	for _, name := range []string{"./", "etc", "opt", "usr", "usr/bin"} {
		top = append(top, node(tar.TypeDir, name, "", 0o755))
	}

	var many []entry // enough for a folder of several blocks
	for i := range 300 {
		many = append(many, file("opt/many-"+strconv.Itoa(i), ""))
	}

	lower := slices.Concat(top, []entry{file("etc/name", "old"), file("etc/gone", "x"), file("opt/old", "x")})
	upper := append([]entry{
		file("etc/name", "new"), file("etc/.wh.gone", ""), file("../../etc/up", "up"), through,
		node(tar.TypeLink, "etc/tool", "bin/tool", 0), file("opt/.wh..wh..opq", ""),
	}, many...)
	merged = append(append(top, file("etc/name", "new"), file("etc/up", "up"), tool,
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

	var opened []imagedisk.Layer

	for _, layer := range layers {
		packed := pack(t, layer)
		opened = append(opened, func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(packed)), nil })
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
