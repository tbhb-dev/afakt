// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxy_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/proxy"
)

func TestConversation(t *testing.T) {
	t.Parallel()
	request := proxy.Message{Kind: proxy.Open, Protocol: proxy.TCP, Port: 443, Name: "service"}
	data := proxy.Message{Kind: proxy.Data, Bytes: []byte{1, 2, 3}}
	closeMessage := proxy.Message{Kind: proxy.Close}
	for _, messages := range [][]proxy.Message{
		{request, data, closeMessage},
		{{Kind: proxy.Accepted}, data, closeMessage},
		{{Kind: proxy.Rejected}},
	} {
		var wire bytes.Buffer
		for _, message := range messages {
			if err := proxy.Write(&wire, message); err != nil {
				t.Fatal(err)
			}
		}
		decoder := proxy.NewProxyDecoder(&wire)
		if messages[0].Kind == proxy.Open {
			decoder = proxy.NewSupervisorDecoder(&wire)
		}
		for _, want := range messages {
			got, err := decoder.Read()
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v, %v, want %+v", got, err, want)
			}
		}
		if _, err := decoder.Read(); !errors.Is(err, proxy.ErrOrder) {
			t.Fatal(err)
		}
	}
}

func TestCaps(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		kind proxy.Kind
		size int
	}{
		{proxy.Open, 4 + proxy.MaxName},
		{proxy.Accepted, 1},
		{proxy.Rejected, 1},
		{proxy.Data, proxy.MaxData + 1},
		{proxy.Close, 1},
	} {
		var wire bytes.Buffer
		decoder := proxy.NewProxyDecoder(&wire)
		if tc.kind == proxy.Open {
			decoder = proxy.NewSupervisorDecoder(&wire)
		}
		if tc.kind == proxy.Data || tc.kind == proxy.Close {
			if err := proxy.Write(&wire, proxy.Message{Kind: proxy.Accepted}); err != nil {
				t.Fatal(err)
			}
			if _, err := decoder.Read(); err != nil {
				t.Fatal(err)
			}
		}
		var header [3]byte
		header[0] = byte(tc.kind)
		binary.BigEndian.PutUint16(header[1:], uint16(tc.size)) //nolint:gosec // Test sizes are bounded.
		wire.Write(header[:])
		wire.WriteByte(0xff)
		if _, err := decoder.Read(); !errors.Is(err, proxy.ErrSize) || wire.Len() != 1 {
			t.Fatalf("kind %d: body read or wrong error: %v", tc.kind, err)
		}
		if _, err := decoder.Read(); !errors.Is(err, proxy.ErrOrder) || wire.Len() != 1 {
			t.Fatalf("decoder resumed after error: %v", err)
		}
	}
}

func TestInvalidRequest(t *testing.T) {
	t.Parallel()
	for _, wire := range [][]byte{
		{1, 0, 4, 0, 0, 1, 'a'},
		{1, 0, 4, 1, 0, 0, 'a'},
		{1, 0, 4, 1, 0, 1, '/'},
		{1, 0, 4, 1, 0, 1},
		{4, 0, 1, 0},
		{99, 0, 0},
	} {
		decoder := proxy.NewSupervisorDecoder(bytes.NewReader(wire))
		if _, err := decoder.Read(); err == nil {
			t.Fatalf("accepted %x", wire)
		}
	}
	var wire bytes.Buffer
	request := proxy.Message{Kind: proxy.Open, Protocol: proxy.UDP, Port: 53, Name: "service"}
	for range 2 {
		if err := proxy.Write(&wire, request); err != nil {
			t.Fatal(err)
		}
	}
	decoder := proxy.NewSupervisorDecoder(&wire)
	if _, err := decoder.Read(); err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.Read(); !errors.Is(err, proxy.ErrOrder) {
		t.Fatalf("second destination accepted: %v", err)
	}
}

func FuzzDecode(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw []byte) {
		for _, decoder := range []*proxy.Decoder{
			proxy.NewSupervisorDecoder(bytes.NewReader(raw)),
			proxy.NewProxyDecoder(bytes.NewReader(raw)),
		} {
			for {
				message, err := decoder.Read()
				if err != nil {
					break
				}
				if err := proxy.Write(&bytes.Buffer{}, message); err != nil {
					t.Fatalf("decoded an invalid message: %v", err)
				}
			}
			if _, err := decoder.Read(); !errors.Is(err, proxy.ErrOrder) {
				t.Fatal(err)
			}
		}
	})
}
