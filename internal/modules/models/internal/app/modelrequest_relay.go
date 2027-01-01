// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"io"
	"maps"
	"net/http"

	"go.tbhb.dev/afakt/internal/modules/models"
)

const readSize = 32 << 10

// relay sends the provider's status, headers and body to writer unchanged, each
// piece of the body as it arrives. No header that the server had set on writer goes
// with them. Only the header that marks the gateway's own refusals stays behind, so
// that no provider's answer passes for one. The caller closes the body.
//
// If the answer breaks off, relay cuts it by panicking with
// [http.ErrAbortHandler], so that a part of it can't pass for the whole.
func relay(writer http.ResponseWriter, response models.ModelResponse, body io.Reader) {
	out := http.NewResponseController(writer)

	clear(writer.Header())
	writer.Header()["Date"] = nil // Or Go adds one when the provider sent none.
	maps.Copy(writer.Header(), response.Header)
	writer.Header().Del(gatewayError)
	writer.WriteHeader(response.Status)
	abortOn(out.Flush())

	buf := make([]byte, readSize)

	for {
		n, err := body.Read(buf)
		if n > 0 {
			_, writeErr := writer.Write(buf[:n])
			abortOn(writeErr)
			abortOn(out.Flush())
		}

		if err == io.EOF {
			return
		}

		abortOn(err)
	}
}

// abortOn cuts an answer that can't be completed.
func abortOn(err error) {
	if err != nil {
		panic(http.ErrAbortHandler)
	}
}
