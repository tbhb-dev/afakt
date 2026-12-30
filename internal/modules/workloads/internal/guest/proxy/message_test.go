// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxy_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/proxy"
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

func TestValidNames(t *testing.T) {
	t.Parallel()

	label := strings.Repeat("a", 63)
	for _, name := range []string{
		"localhost",
		"service-1.example",
		"123.example",
		"127.0.0.1",
		"255.255.255.255",
		label,
		strings.Join([]string{label, label, label, label[:61]}, "."),
	} {
		request := proxy.Message{
			Kind:     proxy.Open,
			Protocol: proxy.TCP,
			Port:     443,
			Name:     name,
			Bytes:    nil,
		}

		var wire bytes.Buffer

		writeMessage(t, &wire, request)
		readMessage(t, proxy.NewSupervisorDecoder(&wire), request)
	}
}

func TestInvalidNames(t *testing.T) {
	t.Parallel()

	label := strings.Repeat("a", 63)
	for _, name := range []string{
		"",
		"example.",
		".example",
		"a..b",
		"-example",
		"example-",
		"Example.COM",
		"example\x00",
		"example\x01",
		"example\n",
		"exämple",
		"2130706433",
		"0x7f000001",
		"017700000001",
		"127.1",
		"127.0.1",
		"0177.0.0.1",
		"127.0.0.01",
		"0x7f.0.0.1",
		"127.0x0.00.1",
		"127.0.0.0x1",
		"example.123",
		"example.0x",
		strings.Repeat("a", 64),
		strings.Join([]string{label, label, label, label[:62]}, "."),
	} {
		request := proxy.Message{
			Kind:     proxy.Open,
			Protocol: proxy.TCP,
			Port:     443,
			Name:     name,
			Bytes:    nil,
		}

		err := proxy.Write(&bytes.Buffer{}, request)
		if !errors.Is(err, proxy.ErrMessage) {
			t.Fatalf("write name %q: got %v, want %v", name, err, proxy.ErrMessage)
		}

		wire := make([]byte, 0, 6+len(name))
		wire = append(wire, byte(proxy.Open), 0, 0, byte(proxy.TCP), 1, 187)
		//nolint:gosec // Test names fit in uint16.
		binary.BigEndian.PutUint16(wire[1:], uint16(len(name)+3))
		wire = append(wire, name...)

		want := proxy.ErrMessage
		if len(name) == 0 || len(name) > proxy.MaxName {
			want = proxy.ErrSize
		}

		decoder := proxy.NewSupervisorDecoder(bytes.NewReader(wire))

		_, err = decoder.Read()
		if !errors.Is(err, want) {
			t.Fatalf("read name %q: got %v, want %v", name, err, want)
		}
	}
}

func FuzzDecode(f *testing.F) {
	f.Fuzz(func(t *testing.T, raw []byte) {
		for _, newDecoder := range []func(io.Reader) *proxy.Decoder{
			proxy.NewSupervisorDecoder,
			proxy.NewProxyDecoder,
		} {
			decoder := newDecoder(bytes.NewReader(raw))

			var wire bytes.Buffer

			replay := newDecoder(&wire)

			for {
				message, err := decoder.Read()
				if err != nil {
					break
				}

				writeMessage(t, &wire, message)
				readMessage(t, replay, message)
			}

			expectError(t, decoder, proxy.ErrOrder)
		}
	})
}
