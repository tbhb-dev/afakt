// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// headerLimit bounds the request that the guest sends.
const headerLimit = 16384

var digest = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

// serveMirror answers one request from the guest's image pull. It only serves
// immutable blobs from the OCI layout in assets.
func serveMirror(conn io.ReadWriter, assets string) error {
	req, err := http.ReadRequest(bufio.NewReader(io.LimitReader(conn, headerLimit)))
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = req.Body.Close() }()

	if req.URL.Path == "/v2/" {
		_, err = io.WriteString(
			conn,
			"HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}",
		)

		return errors.Join(err)
	}

	hash := filepath.Base(req.URL.Path)
	if !digest.MatchString(hash) {
		return os.ErrInvalid
	}

	mime := "application/octet-stream"
	if strings.Contains(req.URL.Path, "/manifests/") {
		mime = "application/vnd.oci.image.manifest.v1+json"
	}

	//nolint:gosec // The digest pattern allows only hex digits in the name.
	blob, err := os.Open(filepath.Join(assets, "oci/blobs/sha256", hash[7:]))
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = blob.Close() }()

	info, err := blob.Stat()
	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintf(
		conn,
		"HTTP/1.1 200 OK\r\nDocker-Content-Digest: %s\r\nConnection: close\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n",
		hash,
		mime,
		info.Size(),
	)
	if err == nil && req.Method != http.MethodHead {
		_, err = io.Copy(conn, blob)
	}

	return errors.Join(err)
}
