// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import "net/http"

// FileServer serves the files in dir over plain HTTP without sendfile. Bazel's
// sandbox on a Mac can refuse sendfile on a local connection, and the client then
// gets an unexpected EOF. net/http uses it for a file unless something hides the
// ReadFrom of its writer.
func FileServer(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))

	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		files.ServeHTTP(struct{ http.ResponseWriter }{w}, req)
	})
}
