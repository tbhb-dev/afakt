// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimagetest

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"strings"
	"testing"

	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
)

// ArchiveType is the media type of a VM archive.
const ArchiveType = "application/vnd.afakt.vm.v1.tar"

// Archive publishes a VM archive and returns the descriptors of its manifest
// and its layer.
func (r *Registry) Archive(
	tb testing.TB,
	repository string,
	archive []byte,
) (ocispec.Descriptor, ocispec.Descriptor) {
	tb.Helper()

	layer := r.Put(ArchiveType, archive)
	manifest := r.Manifest(tb, r.Put(ocispec.MediaTypeEmptyJSON, []byte("{}")), layer)
	r.Tag(repository, "latest", manifest)

	return manifest, layer
}

// File is one entry of an archive.
type File struct{ Name, Data string }

// VMFiles are the files of a good VM archive for arch.
func VMFiles(arch string) []File {
	files := []File{
		{"architecture", arch + "\n"},
		{"base", "base image"},
		{"kernel", "kernel image"},
		{"initrd", "initial RAM disk"},
		{"SHA256SUMS", ""},
	}
	files[len(files)-1].Data = Sums(files[:len(files)-1])

	return files
}

// Sums is the checksum list of files.
func Sums(files []File) string {
	var sums strings.Builder

	for _, file := range files {
		fmt.Fprintf(&sums, "%x  %s\n", sha256.Sum256([]byte(file.Data)), file.Name)
	}

	return sums.String()
}

// Tar packs files.
func Tar(tb testing.TB, files []File) []byte {
	tb.Helper()

	var buf bytes.Buffer

	writer := tar.NewWriter(&buf)

	for _, file := range files {
		var header tar.Header

		header.Name, header.Size, header.Mode, header.Typeflag = file.Name, int64(
			len(file.Data),
		), 0o600, tar.TypeReg

		err := writer.WriteHeader(&header)
		if err == nil {
			_, err = io.WriteString(writer, file.Data)
		}

		if err != nil {
			tb.Fatal(err)
		}
	}

	err := writer.Close()
	if err != nil {
		tb.Fatal(err)
	}

	return buf.Bytes()
}
