// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc_test

import (
	"bytes"
	"embed"
	"encoding"
	"reflect"
	"testing"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

//go:embed testdata/*.bin
var goldens embed.FS

type message interface {
	encoding.BinaryMarshaler
	encoding.BinaryUnmarshaler
}

func golden(t *testing.T, name string) []byte {
	t.Helper()

	data, err := goldens.ReadFile("testdata/" + name + ".bin")
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func roundTrip(t *testing.T, name string, got, want message) {
	t.Helper()

	data := golden(t, name)

	err := got.UnmarshalBinary(data)
	if err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded %+v, want %+v", got, want)
	}

	encoded, err := got.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded, data) {
		t.Errorf("encoded %x, want %x", encoded, data)
	}
}

func TestContainerGoldens(t *testing.T) {
	t.Parallel()

	var create rpc.ContainerCreate

	roundTrip(t, "container-create", &create, &rpc.ContainerCreate{
		ID:       "job",
		Image:    "image",
		Args:     []string{"echo", "ok"},
		Env:      []string{"A=1", "B=2"},
		Dir:      "/",
		TTY:      true,
		Security: rpc.ContainerSecurity{Root: true},
		AddOns:   []string{"docker"},
	})

	var exited rpc.ContainerExited

	roundTrip(t, "container-exited", &exited, &rpc.ContainerExited{ID: "job", Code: 7})
}

func TestPreviousFrame(t *testing.T) {
	t.Parallel()

	data := golden(t, "frame-v1")

	frame, err := rpc.Read(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}

	if frame.Kind != "v1/Health" || string(frame.Data) != "{}" || frame.Offset != 0 {
		t.Fatalf("decoded %+v", frame)
	}

	var encoded bytes.Buffer

	err = rpc.Send(&encoded, frame)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(encoded.Bytes(), data) {
		t.Fatal("legacy frame bytes changed")
	}
}

func TestInvalidContainerCreate(t *testing.T) {
	t.Parallel()

	cases := map[string][]byte{
		"unknown":          {72, 0},
		"duplicate":        {10, 0, 10, 0},
		"wrong type":       {8, 0},
		"truncated":        {10, 1},
		"invalid UTF-8":    {10, 1, 255},
		"invalid boolean":  {48, 2},
		"nested unknown":   {58, 2, 16, 0},
		"nested duplicate": {58, 4, 8, 0, 8, 1},
		"too many args":    bytes.Repeat([]byte{26, 0}, 129),
		"too many env":     bytes.Repeat([]byte{34, 0}, 129),
		"too many add-ons": bytes.Repeat([]byte{66, 0}, 129),
		"long string":      append([]byte{10, 129, 32}, make([]byte, 4097)...),
		"large payload":    make([]byte, 65537),
	}

	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var value rpc.ContainerCreate

			err := value.UnmarshalBinary(data)
			if err == nil {
				t.Fatal("accepted invalid create")
			}
		})
	}
}

func TestInvalidContainerExited(t *testing.T) {
	t.Parallel()

	for _, data := range [][]byte{
		{24, 0}, {16, 0, 16, 0}, {16, 128}, {16, 128, 128, 128, 128, 16},
	} {
		var value rpc.ContainerExited

		err := value.UnmarshalBinary(data)
		if err == nil {
			t.Fatal("accepted invalid exit event")
		}
	}
}
