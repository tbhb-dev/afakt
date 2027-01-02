// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloadproxy_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"testing/iotest"

	"go.tbhb.dev/afakt/internal/httpapi/workloadproxy"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

var errCut = errors.New("the order broke off")

// inputs keeps each input that the handler passed on to the guest's containers.
type inputs struct {
	workloads.GuestContainers

	got [][]byte
}

func (i *inputs) SendInput(_ context.Context, data []byte) error {
	i.got = append(i.got, data)

	return nil
}

// unheard takes the name servers, which no test here looks at.
type unheard struct{}

func (unheard) SetServers([]netip.AddrPort) {}

// routes serves the orders over these containers, with a link to the server that no order here touches.
func routes(t *testing.T, containers workloads.GuestContainers) *http.ServeMux {
	t.Helper()

	link := serverlink.New(serverlink.Config{Clock: nil, Log: nil})

	handler, err := workloadproxy.New(workloadproxy.Deps{
		Containers: containers, NameServers: unheard{}, Server: link,
	})
	if err != nil || handler == nil {
		t.Fatal(err)

		return new(http.ServeMux) // nilaway doesn't know that t.Fatal ends the test.
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return mux
}

// Safety: the containers get an input only whole, within its limit, and with the length that the order declares.
func TestSendInputTakesOnlyAWholeInput(t *testing.T) {
	t.Parallel()

	largest := bytes.Repeat([]byte{'a'}, workloads.MaxProxyInput)

	for name, test := range map[string]struct {
		body     io.Reader
		declared int64
		status   int
		want     []byte // nil if the containers get nothing
	}{
		"whole":       {bytes.NewReader([]byte("hello")), 5, http.StatusNoContent, []byte("hello")},
		"empty":       {bytes.NewReader(nil), 0, http.StatusNoContent, []byte{}},
		"the largest": {bytes.NewReader(largest), int64(len(largest)), http.StatusNoContent, largest},
		"over the limit": {
			io.MultiReader(bytes.NewReader(largest), bytes.NewReader([]byte("a"))),
			int64(len(largest)) + 1, http.StatusBadRequest, nil,
		},
		"cut off": {
			io.MultiReader(bytes.NewReader([]byte("hel")), iotest.ErrReader(errCut)),
			5, http.StatusBadRequest, nil,
		},
		"shorter than declared": {bytes.NewReader([]byte("hel")), 5, http.StatusBadRequest, nil},
		"no declared length":    {bytes.NewReader([]byte("hello")), -1, http.StatusBadRequest, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			containers := &inputs{GuestContainers: nil, got: nil}

			mux := routes(t, containers)
			request := httptest.NewRequestWithContext(
				t.Context(), http.MethodPost, "/v1/container/input", test.body,
			)
			request.ContentLength = test.declared
			response := httptest.NewRecorder()

			mux.ServeHTTP(response, request)

			if response.Code != test.status {
				t.Errorf("status %d, want %d", response.Code, test.status)
			}

			switch {
			case test.want == nil && len(containers.got) != 0:
				t.Errorf("the containers got %d inputs, want none", len(containers.got))
			case test.want != nil && (len(containers.got) != 1 || !bytes.Equal(containers.got[0], test.want)):
				t.Errorf(
					"the containers got %d inputs, want the one that was sent",
					len(containers.got),
				)
			}
		})
	}
}
