// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/llmupstream"
	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
)

// agyWrote is a made-up file of agy's sign-in.
const agyWrote = `{"token":{"access_token":"marker-a","token_type":"Bearer",` +
	`"refresh_token":"marker-r","expiry":"2026-12-25T16:34:31.99Z","expires_in":3599},` +
	`"auth_method":"consumer","unified":true}`

// The first sign-in can come from a script that posts agy's file, not only from the command.
func TestAgySignInThroughAPI(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	values, state := secretstoretest.NewFake(0), stateFolder(t)
	send, stop := startSignIns(t, &logs, state, values, nil, llmupstream.Options{})

	var answers strings.Builder

	expect := func(route, body string, status int, part string) string {
		t.Helper()

		got, reply := send(route, body)
		answers.WriteString(reply)

		if got != status || !strings.Contains(reply, part) {
			t.Fatalf("%s: %d %s, want %d with %s", route, got, reply, status, part)
		}

		return reply
	}
	upload := func(content, more string) string {
		return `{"name":"agy","type":"agy-login","value":"` +
			base64.StdEncoding.EncodeToString([]byte(content)) + `"` + more + `}`
	}

	const file, skip = agyWrote, `,"skip_check":true`

	expect(createRoute, upload(file, ""), http.StatusBadGateway, "can't check an agy sign-in yet")
	expect(createRoute, upload(file[:len(file)-30], skip), http.StatusUnprocessableEntity,
		"sign in again with the command in afakt-llm-profile-create(1)")
	expect(createRoute, upload(strings.Replace(file, `,"unified":true`, "", 1), skip),
		http.StatusUnprocessableEntity, "sign in again with the command in")
	checkKept(t, state, values, 0)

	var record map[string]any

	uploaded := upload(file+"\n", skip)
	created := expect(createRoute, uploaded, http.StatusCreated, `"state":"unchecked"`)
	requireOK(t, json.Unmarshal([]byte(created), &record))
	checkKept(t, state, values, 1)

	keys, err := values.List(t.Context(), "")
	requireOK(t, err)

	kept, err := values.Get(t.Context(), strings.Join(keys, "")) // checkKept saw one key.
	if err != nil || string(kept) != file {
		t.Errorf("the server kept another file than agy wrote: %v", err)
	}

	profile := fmt.Sprintf(`{"provider":"agy","name":"primary","secret_id":%q}`, record["id"])
	expect("POST /api/v1/llm-profiles", profile, http.StatusCreated, `"provider":"agy"`)
	expect("GET /api/v1/llm-profiles/agy:primary", "", http.StatusOK, `"state":"ready"`)
	requireOK(t, stop())

	for _, part := range []string{"marker-", base64.StdEncoding.EncodeToString([]byte(file))[:40]} {
		if strings.Contains(answers.String()+logs.String(), part) {
			t.Errorf("a part of the sign-in left the server: %s", part)
		}
	}
}
