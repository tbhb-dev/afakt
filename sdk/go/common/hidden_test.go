// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package common_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/sdk/go/common"
)

func TestHiddenJSONRedactsDisplayAndLogs(t *testing.T) {
	t.Parallel()

	const (
		secret = "made-up-value"
		raw    = `{"token":"` + secret + `"}`
	)

	value := common.HiddenJSON(raw)
	holder := struct{ Data *common.HiddenJSON }{Data: &value}

	for name, got := range map[string]string{
		"value %v":   fmt.Sprintf("%v", value),
		"value %+v":  fmt.Sprintf("%+v", value),
		"value %#v":  fmt.Sprintf("%#v", value),
		"ptr %v":     fmt.Sprintf("%v", &value),
		"ptr %+v":    fmt.Sprintf("%+v", &value),
		"ptr %#v":    fmt.Sprintf("%#v", &value),
		"struct %v":  fmt.Sprintf("%v", holder),
		"struct %+v": fmt.Sprintf("%+v", holder),
		"struct %#v": fmt.Sprintf("%#v", holder),
		"string":     value.String(),
		"gostring":   value.GoString(),
	} {
		if strings.Contains(got, secret) || !strings.Contains(got, "[secret]") {
			t.Errorf("%s: got %q", name, got)
		}
	}

	text, err := value.MarshalText()
	if err != nil || string(text) != "[secret]" {
		t.Errorf("MarshalText: got %q, %v", text, err)
	}

	for name, makeHandler := range map[string]func(*bytes.Buffer) slog.Handler{
		"text": func(buf *bytes.Buffer) slog.Handler { return slog.NewTextHandler(buf, nil) },
		"json": func(buf *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(buf, nil) },
	} {
		var buf bytes.Buffer

		logger := slog.New(makeHandler(&buf))
		logger.Info("value", "data", value)
		logger.Info("ptr", "data", &value)

		if strings.Contains(buf.String(), secret) || !strings.Contains(buf.String(), "[secret]") {
			t.Errorf("slog %s: got %q", name, buf.String())
		}
	}
}

func TestHiddenJSONKeepsJSONBytes(t *testing.T) {
	t.Parallel()

	const raw = `{"token":"made-up-value"}`

	value := common.HiddenJSON(raw)

	encoded, err := json.Marshal(value)
	if err != nil || string(encoded) != raw {
		t.Fatalf("marshal value: got %q, %v", encoded, err)
	}

	var decoded common.HiddenJSON

	err = json.Unmarshal(encoded, &decoded)
	if err != nil || string(decoded) != raw {
		t.Fatalf("unmarshal: got %q, %v", decoded, err)
	}

	var empty common.HiddenJSON

	encoded, err = json.Marshal(empty)
	if err != nil || string(encoded) != "null" {
		t.Fatalf("marshal empty: got %q, %v", encoded, err)
	}

	var nilPtr *common.HiddenJSON

	err = nilPtr.UnmarshalJSON([]byte(raw))
	if err == nil {
		t.Error("unmarshal into nil pointer succeeded")
	}
}

// encoding/json's own error for bytes that aren't JSON quotes a character of them.
func TestHiddenJSONEncodeErrorQuotesNothing(t *testing.T) {
	t.Parallel()

	_, err := common.HiddenJSON(`{"token":made-up}`).MarshalJSON()
	if err == nil || err.Error() != "the hidden value isn't JSON" {
		t.Errorf("got %v", err)
	}
}
