// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package server

import (
	"bytes"
	"encoding/json/jsontext"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/secretstore/secretstoretest"
	"go.tbhb.dev/afakt/internal/adapter/outbound/store/storetest"
)

func TestWorkloadAfterRestart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	const (
		prefix  = "workload_01kc000000e00800000000000"
		project = "INSERT INTO projects (id, name) VALUES ($1, 'other')"
		other   = "project_01kc000000e008000000000002"
		get     = "GET /api/v1/workloads/" + prefix
		spec    = `{"type":"job","resources":{"vcpus":4,"memory":"8GiB"},"containers":[{
			"name":"main","command":["echo","hi"],
			"image":"example@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}]}`
	)

	var logs bytes.Buffer

	ctx, state, values := t.Context(), stateFolder(t), secretstoretest.NewFake(0)
	_, stop := startSignIns(t, &logs, state, values, nil, noProvider())
	database := storetest.OpenSQL(t, "sqlite", filepath.Join(state, "server.db"))
	_, err := database.ExecContext(ctx, project, other)
	requireOK(t, err)
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"1", defaultProject, "build", spec))
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"2", other, "", spec))

	broken := strings.Replace(spec, `"type"`, `"private-field":1,"type"`, 1)
	requireOK(t, storetest.InsertWorkload(ctx, database, prefix+"3", defaultProject, "", broken))
	requireOK(t, database.Close())
	requireOK(t, stop())

	send, stop := startSignIns(t, &logs, state, values, nil, noProvider())
	status, body := send(get+"1", "")
	want := `{"id":"` + prefix + `1","name":"build","state":"waiting","spec":` + spec + `}`
	gotJSON, wantJSON := jsontext.Value(body), jsontext.Value(want)
	requireOK(t, gotJSON.Canonicalize())
	requireOK(t, wantJSON.Canonicalize())

	if status != http.StatusOK || !bytes.Equal(gotJSON, wantJSON) {
		t.Errorf("after restart: %d %s", status, body)
	}

	checkMissingWorkload(t, send, get)

	status, body = send(get+"3", "")

	requireOK(t, stop())

	logged := logs.String()
	if status != http.StatusInternalServerError || !strings.Contains(body, "internal-error") ||
		!strings.Contains(logged, prefix+"3") || strings.Contains(logged+body, "private-field") {
		t.Errorf("invalid spec: %d %s, logs %s", status, body, logged)
	}
}

func checkMissingWorkload(t *testing.T, send func(string, string) (int, string), get string) {
	t.Helper()

	trace := regexp.MustCompile(`"trace_id":"[0-9a-f]+"`)

	missing := func(number string) string {
		code, answer := send(get+number, "")
		if code != http.StatusNotFound || !strings.Contains(answer, `"code":"not-found"`) {
			t.Errorf("missing: %d %s", code, answer)
		}

		return trace.ReplaceAllString(answer, "")
	}
	if missing("2") != missing("9") {
		t.Error("another project's workload gave a different answer")
	}
}
