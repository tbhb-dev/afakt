// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

func TestJoinTokenIsMasked(t *testing.T) {
	t.Parallel()

	const signed = "eyJzaWduZWQtam9pbi10b2tlbiJ9"

	token := workloads.NewJoinToken(signed)
	held := struct {
		Public workloads.JoinToken
		hidden workloads.JoinToken
	}{token, token}

	var out bytes.Buffer

	for _, value := range []any{token, &token, held, &held, []workloads.JoinToken{token}} {
		writeEveryForm(t, &out, value)
	}

	for _, form := range []string{signed, fmt.Sprintf("%x", signed), fmt.Sprintf("%X", signed)} {
		if strings.Contains(out.String(), form) {
			t.Errorf("the token shows as %q", form)
		}
	}

	encoded, err := json.Marshal(token)
	if err != nil || string(encoded) != `"[secret]"` {
		t.Errorf("got %s and %v in JSON", encoded, err)
	}

	for _, verb := range "vsqxd" {
		if got := fmt.Sprintf("%"+string(verb), token); got != "[secret]" {
			t.Errorf("got %q for %%%c", got, verb)
		}
	}

	if token.Reveal() != signed {
		t.Error("Reveal doesn't return the token")
	}
}

// writeEveryForm writes a value as fmt, slog and JSON show it.
func writeEveryForm(t *testing.T, out *bytes.Buffer, value any) {
	t.Helper()

	// Every verb, also those that don't fit the value, and %p, which calls no method.
	for _, verb := range "vTtbcdoOqxXUeEfFgGsp" {
		fmt.Fprintf(out, "%"+string(verb)+" %#"+string(verb)+" %+"+string(verb)+"\n",
			value, value, value)
	}

	fmt.Fprint(out, value)

	for _, handler := range []slog.Handler{
		slog.NewTextHandler(out, nil), slog.NewJSONHandler(out, nil),
	} {
		slog.New(handler).Info("token", "token", value)
	}

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	out.Write(encoded)
}
