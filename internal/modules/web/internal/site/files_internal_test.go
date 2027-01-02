// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"testing"
	"testing/fstest"
)

// packed returns page.tar with a file of each name, which has its own name as content.
func packed(t *testing.T, names ...string) []byte {
	t.Helper()

	var data bytes.Buffer

	archive := tar.NewWriter(&data)

	for _, name := range names {
		header := new(tar.Header)
		header.Name, header.Mode, header.Size = name, 0o600, int64(len(name))

		err := archive.WriteHeader(header)
		if err != nil {
			t.Fatal(err)
		}

		_, err = io.WriteString(archive, name)
		if err != nil {
			t.Fatal(err)
		}
	}

	err := archive.Close()
	if err != nil {
		t.Fatal(err)
	}

	return data.Bytes()
}

func file(data []byte) *fstest.MapFile {
	made := new(fstest.MapFile)
	made.Data = data

	return made
}

// A program without the app shows page.html, and a wrong app is an error at the start.
func TestOpen(t *testing.T) {
	t.Parallel()

	const page = "dist/index.html"

	good := packed(t, page, "dist/assets/a.js")

	for name, test := range map[string]struct {
		archive []byte
		page    string
		err     error
	}{
		"without the app":       {nil, "plain", nil},
		"with the app":          {good, page, nil},
		"cut off":               {good[:520], "", io.ErrUnexpectedEOF},
		"without a page":        {packed(t, "dist/assets/a.js"), "", errNoPage},
		"with an unknown type":  {packed(t, page, "dist/assets/a.exe"), "", errType},
		"with an asset as page": {packed(t, "dist/assets/index.html"), "", errType},
	} {
		files := fstest.MapFS{"page.html": file([]byte("plain"))}
		if test.archive != nil {
			files["page.tar"] = file(test.archive)
		}

		got, err := open(files)
		if !errors.Is(err, test.err) || string(got.page) != test.page {
			t.Errorf("%s: %q, %v", name, got.page, err)
		}
	}
}
