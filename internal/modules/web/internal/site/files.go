// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package site

import (
	"archive/tar"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
)

// built has the web app in page.tar, which only Bazel makes. Without Bazel, page.html is alone.
//
//go:embed page.*
var built embed.FS

var (
	errNoPage = errors.New("the web app has no index.html")
	errType   = errors.New("the web app has a file of a type that the listener doesn't know")
)

// site is what a browser can load. The names of the assets have a hash of what's in them.
type site struct {
	page   []byte
	assets map[string][]byte // By their path below the address, such as /assets/index-DF9vomAn.js.
}

// open reads the web app once, so that no request can meet a broken archive.
func open(from fs.FS) (site, error) {
	archive, err := from.Open("page.tar")
	if errors.Is(err, fs.ErrNotExist) {
		page, err := fs.ReadFile(from, "page.html")
		if err != nil {
			return site{}, fmt.Errorf("read page.html: %w", err)
		}

		return site{page, nil}, nil
	}

	if err != nil {
		return site{}, fmt.Errorf("open the web app: %w", err)
	}

	defer func() { _ = archive.Close() }()

	return unpack(tar.NewReader(archive))
}

func unpack(archive *tar.Reader) (site, error) {
	var page []byte

	assets := map[string][]byte{}

	for {
		name, data, err := next(archive)

		switch {
		case errors.Is(err, io.EOF) && page == nil:
			return site{}, errNoPage
		case errors.Is(err, io.EOF):
			return site{page, assets}, nil
		case err != nil:
			return site{}, err
		case name == "index.html":
			page = data
		case contentType(name) == "":
			return site{}, fmt.Errorf("%w: %s", errType, name)
		default:
			assets["/"+name] = data
		}
	}
}

// next returns the name and the content of the archive's next file. The archive has the
// folder of Vite's output around everything, and the name leaves it out.
func next(archive *tar.Reader) (string, []byte, error) {
	for {
		header, err := archive.Next()
		if err != nil {
			return "", nil, fmt.Errorf("read the web app: %w", err)
		}

		if header.Typeflag != tar.TypeReg {
			continue
		}

		data, err := io.ReadAll(archive)
		if err != nil {
			return "", nil, fmt.Errorf("read the web app: %w", err)
		}

		_, name, _ := strings.Cut(path.Clean(header.Name), "/")

		return name, data, nil
	}
}

// contentType returns the type of a file in the app, or nothing for one that the app never
// had. The system's own list of types differs from one computer to the next.
func contentType(name string) string {
	switch path.Ext(name) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	case ".json":
		return "application/json"
	case ".woff2":
		return "font/woff2"
	default:
		return ""
	}
}
