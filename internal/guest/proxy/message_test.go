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

func signal(kind proxy.Kind) proxy.Message {
	return proxy.Message{Kind: kind, Protocol: 0, Port: 0, Name: "", Bytes: nil}
}

func writeMessage(t *testing.T, wire *bytes.Buffer, message proxy.Message) {
	t.Helper()

	err := proxy.Write(wire, message)
	if err != nil {
		t.Fatal(err)
	}
}

func readMessage(t *testing.T, decoder *proxy.Decoder, want proxy.Message) {
	t.Helper()

	got, err := decoder.Read()
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func expectError(t *testing.T, decoder *proxy.Decoder, want error) {
	t.Helper()

	_, err := decoder.Read()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestConversation(t *testing.T) {
	t.Parallel()

	request := proxy.Message{
		Kind:     proxy.Open,
		Protocol: proxy.TCP,
		Port:     443,
		Name:     "service",
		Bytes:    nil,
	}
	data := proxy.Message{Kind: proxy.Data, Protocol: 0, Port: 0, Name: "", Bytes: []byte{1, 2, 3}}
	closeMessage := signal(proxy.Close)

	for _, messages := range [][]proxy.Message{
		{request, data, closeMessage},
		{signal(proxy.Accepted), data, closeMessage},
		{signal(proxy.Rejected)},
	} {
		var wire bytes.Buffer

		for _, message := range messages {
			writeMessage(t, &wire, message)
		}

		decoder := proxy.NewProxyDecoder(&wire)
		if messages[0].Kind == proxy.Open {
			decoder = proxy.NewSupervisorDecoder(&wire)
		}

		for _, want := range messages {
			readMessage(t, decoder, want)
		}

		expectError(t, decoder, proxy.ErrOrder)
	}
}

func TestCaps(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		kind proxy.Kind
		size uint16
	}{
		{proxy.Open, 4 + proxy.MaxName},
		{proxy.Accepted, 1},
		{proxy.Rejected, 1},
		{proxy.Data, proxy.MaxData + 1},
		{proxy.Close, 1},
	} {
		var wire bytes.Buffer

		decoder := proxy.NewProxyDecoder(&wire)
		if test.kind == proxy.Open {
			decoder = proxy.NewSupervisorDecoder(&wire)
		}

		if test.kind == proxy.Data || test.kind == proxy.Close {
			writeMessage(t, &wire, signal(proxy.Accepted))
			readMessage(t, decoder, signal(proxy.Accepted))
		}

		var header [3]byte

		header[0] = byte(test.kind)
		binary.BigEndian.PutUint16(header[1:], test.size)
		wire.Write(header[:])
		wire.WriteByte(0xff)
		expectError(t, decoder, proxy.ErrSize)

		if wire.Len() != 1 {
			t.Fatalf("kind %d: read body of oversized message", test.kind)
		}

		expectError(t, decoder, proxy.ErrOrder)

		if wire.Len() != 1 {
			t.Fatalf("kind %d: decoder resumed after error", test.kind)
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

		_, err := decoder.Read()
		if err == nil {
			t.Fatalf("accepted %x", wire)
		}
	}
}

func TestOneRequest(t *testing.T) {
	t.Parallel()

	var wire bytes.Buffer

	request := proxy.Message{
		Kind:     proxy.Open,
		Protocol: proxy.UDP,
		Port:     53,
		Name:     "service",
		Bytes:    nil,
	}
	writeMessage(t, &wire, request)
	writeMessage(t, &wire, request)

	decoder := proxy.NewSupervisorDecoder(&wire)
	readMessage(t, decoder, request)
	expectError(t, decoder, proxy.ErrOrder)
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

				writeMessage(t, &bytes.Buffer{}, message)
			}

			expectError(t, decoder, proxy.ErrOrder)
		}
	})
}
