// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package webhook

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
)

var _ error = (*http.MaxBytesError)(nil) // errortype: net/http returns it as a pointer.

// ReadSigned reads the body of req into body, and returns 0 if key signed it, or else
// the status that refuses the request. The signature covers the body alone.
func ReadSigned(
	writer http.ResponseWriter, req *http.Request, key []byte, body *bytes.Buffer, maxPayload int64,
) int {
	_, err := body.ReadFrom(http.MaxBytesReader(writer, req.Body, maxPayload))
	if err != nil {
		if _, large := errors.AsType[*http.MaxBytesError](err); large {
			return http.StatusRequestEntityTooLarge
		}

		return http.StatusUnauthorized
	}

	if req.ContentLength >= 0 && int64(body.Len()) != req.ContentLength {
		return http.StatusUnauthorized
	}

	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(body.Bytes())

	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(req.Header.Get("X-Hub-Signature-256"))) {
		return http.StatusUnauthorized
	}

	return 0
}
