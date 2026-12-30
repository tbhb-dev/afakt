// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secret_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"pgregory.net/rapid"

	jsonv2 "encoding/json/v2"

	"go.tbhb.dev/afakt/internal/domain/secret"
)

// The made-up value that no output may have.
const hidden = "made-up-data-5b21"

// Encoding and decoding any valid UTF-8 data gives the same fields.
func TestDataRoundTrip(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		text := rapid.String().Filter(utf8.ValidString)
		drawn := rapid.MapOf(text, text).Draw(run, "fields")
		fields := make(map[string]any, len(drawn))

		for name, value := range drawn {
			fields[name] = value
		}

		encoded, err := secret.NewData(fields).Encode()
		if err != nil {
			run.Fatal(err)
		}

		decoded, err := secret.DecodeData(encoded)
		if err != nil {
			run.Fatal(err)
		}

		for _, name := range slices.Sorted(maps.Keys(drawn)) {
			if decoded.Text(name) != drawn[name] {
				run.Fatalf("field %q: %q, want %q", name, decoded.Text(name), drawn[name])
			}
		}

		again, err := decoded.Encode()
		if err != nil || !bytes.Equal(again, encoded) {
			run.Fatalf("encoded %q, then %q: %v", encoded, again, err)
		}
	})
}

// A number stays a number, and isn't a field of text.
func TestDataKeepsOtherKinds(t *testing.T) {
	t.Parallel()

	data, err := secret.DecodeData([]byte(`{"appID":123456}`))
	if err != nil || data.Text("appID") != "" || data.Text("absent") != "" {
		t.Fatalf("DecodeData: %v", err)
	}

	encoded, err := data.Encode()
	if err != nil || string(encoded) != `{"appID":123456}` {
		t.Errorf("Encode() = %q, %v", encoded, err)
	}

	var empty secret.Data

	encoded, err = empty.Encode()
	if err != nil || string(encoded) != `{}` || empty.Text("token") != "" {
		t.Errorf("zero Data: %q, %v", encoded, err)
	}
}

func TestDataWhole(t *testing.T) {
	t.Parallel()

	data := secret.NewData(map[string]any{"number": 123456.0, "text": "7"})
	if data.Whole("number") != 123456 || data.Whole("text") != 0 || data.Whole("absent") != 0 {
		t.Error("Whole gave another number")
	}
}

// Neither a decoder nor an encoder repairs what isn't UTF-8, and no error has the input.
func TestDataRefusesWhatItCantKeep(t *testing.T) {
	t.Parallel()

	for _, input := range []string{
		"{\"token\":\"" + hidden + "\xff\"}",
		`{"token":"` + hidden + `\ud800"}`,
		`{"token":"` + hidden + `\udc00"}`,
		`{"token":"` + hidden,
		`{"` + hidden + `":1,"` + hidden + `":2}`,
		`"` + hidden + `"`,
		`[1]`,
		`null`,
		``,
	} {
		_, err := secret.DecodeData([]byte(input))
		wantDataError(t, err, "data: NotObject")
	}

	_, err := secret.TextData("token", hidden+"\xff").Encode()
	wantDataError(t, err, "data: NotUTF8")
}

func wantDataError(t *testing.T, err error, detail string) {
	t.Helper()

	failed, ok := errors.AsType[*secret.Error](err)
	if !ok || failed.Code != secret.ValueInvalid || failed.Detail != detail ||
		strings.Contains(failed.Error(), hidden) {
		t.Errorf("got %v, want %s", err, detail)
	}
}

// Data shows nothing of a field in any verb of fmt, in slog, or in JSON, also inside a
// struct.
func TestDataIsRedacted(t *testing.T) {
	t.Parallel()

	data := secret.TextData("token", hidden)
	nested := struct {
		Public secret.Data
		data   secret.Data
	}{data, data}

	var output strings.Builder

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%p", "%T"} {
		for _, value := range []any{data, &data, nested, []secret.Data{data}} {
			fmt.Fprintf(&output, verb+"\n", value)
		}
	}

	fmt.Fprintln(&output, data, data.String())

	for _, handler := range []slog.Handler{
		slog.NewTextHandler(&output, nil), slog.NewJSONHandler(&output, nil),
	} {
		slog.New(handler).Info("data", "data", data, "pointer", &data, "nested", nested)
	}

	for _, value := range []any{data, &data, nested, map[string]secret.Data{"a": data}} {
		first, err := json.Marshal(value)
		second, errOfSecond := jsonv2.Marshal(value)

		if errors.Join(err, errOfSecond) != nil {
			t.Fatal(err, errOfSecond)
		}

		output.Write(first)
		output.Write(second)
	}

	text := output.String()
	for _, part := range []string{hidden, fmt.Sprintf("%x", hidden), fmt.Sprintf("%X", hidden)} {
		if strings.Contains(text, part) {
			t.Fatalf("a field shows: %s", text)
		}
	}

	if !strings.Contains(text, "[secret]") {
		t.Error("nothing says that there's a secret")
	}
}
