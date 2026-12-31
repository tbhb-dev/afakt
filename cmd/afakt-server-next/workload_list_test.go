// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/projects"
	"go.tbhb.dev/afakt/internal/platform/database/databasetest"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const (
	activeImage   = "example.test/active"
	finishedImage = "example.test/finished\x1b[2J\u202e"
)

// TestProgramListsWorkloads runs the CLI against the built server over its Unix socket.
// The database fixtures stand in for worker reports and need no virtual machine.
func TestProgramListsWorkloads(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	server, err := filepath.Abs(os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	stop := startProcess(t, dir, server, "workload-list.log", os.DevNull)

	defer stop()

	socket := filepath.Join(dir, apiSocketFile)
	database := databasetest.OpenSQL(
		t,
		"sqlite",
		filepath.Join(dir, "server.db")+"?_pragma=busy_timeout(5000)",
	)

	checkEmptyWorkloads(t, socket)

	created := time.Now().UTC().Truncate(time.Second).Add(-2*time.Hour - 5*time.Minute)
	first := insertListWorkload(t, database, created, "active", activeImage)
	second := insertListWorkload(t, database, created.Add(time.Second), "active", activeImage)
	finished := insertListWorkload(
		t,
		database,
		created.Add(2*time.Second),
		"finished",
		finishedImage,
	)

	checkWorkloadRows(t, socket, first, second, finished)
	checkWorkloadPages(t, socket, database, created)
}

func checkEmptyWorkloads(t *testing.T, socket string) {
	t.Helper()

	out, note := workloadList(t, socket)
	if out != "" || note != "No workloads.\n" {
		t.Fatalf("empty list = %q, stderr = %q", out, note)
	}

	empty := listJSON(t, socket)
	if empty.Workloads == nil || len(empty.Workloads) != 0 || empty.Total != 0 ||
		empty.NextAfter != "" {
		t.Fatalf("empty JSON list = %+v", empty)
	}
}

func checkWorkloadRows(t *testing.T, socket, first, second, finished string) {
	t.Helper()

	out, note := workloadList(t, socket)
	if note != "" {
		t.Fatalf("unpaginated list reported %q", note)
	}

	want := []string{
		"ID PHASE IMAGE AGE",
		finished + ` Finished example.test/finished\x1b[2J\u202e 2h`,
		second + " Active " + activeImage + " 2h",
		first + " Active " + activeImage + " 2h",
	}

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != len(want) {
		t.Fatalf("list table = %q", out)
	}

	for index, line := range lines {
		got := strings.Join(strings.Fields(line), " ")
		if got != want[index] {
			t.Errorf("row %d = %q, want %q", index, got, want[index])
		}
	}

	result := listJSON(t, socket)
	if len(result.Workloads) != 3 || result.Total != 3 {
		t.Fatalf("JSON workload list = %+v", result)
	}

	wantFinished := listedWorkload{
		ID:     finished,
		Status: map[string]string{"phase": "Finished"},
		Image:  finishedImage,
		Age:    "2h",
	}
	if !reflect.DeepEqual(result.Workloads[0], wantFinished) {
		t.Fatalf("finished workload = %+v, want %+v", result.Workloads[0], wantFinished)
	}
}

func checkWorkloadPages(t *testing.T, socket string, database *sql.DB, created time.Time) {
	t.Helper()

	for i := 3; i < 40; i++ {
		insertListWorkload(
			t,
			database,
			created.Add(time.Duration(i)*time.Second),
			"active",
			activeImage,
		)
	}

	out, note := workloadList(t, socket, "--limit", "30")
	if strings.Count(out, "\n") != 31 ||
		!strings.Contains(note, "Showing 30 of 40 workloads. Use --after ") {
		t.Fatalf("first page has %d lines and note %q", strings.Count(out, "\n"), note)
	}

	page := listJSON(t, socket, "--limit", "30")
	if len(page.Workloads) != 30 || page.Total != 40 || page.NextAfter != page.Workloads[29].ID {
		t.Fatalf("first JSON page = %+v", page)
	}

	if !strings.Contains(note, "--after "+page.NextAfter) {
		t.Errorf("the pagination note %q omits the cursor %q", note, page.NextAfter)
	}

	rest := listJSON(t, socket, "--after", page.NextAfter)

	checkLastPage(t, rest, page.NextAfter)
}

func checkLastPage(t *testing.T, page listedWorkloads, after string) {
	t.Helper()

	if len(page.Workloads) != 10 || page.Total != 40 || page.Workloads[0].ID >= after ||
		page.NextAfter != "" {
		t.Fatalf("last JSON page = %+v", page)
	}
}

type listedWorkload struct {
	ID     string            `json:"id"`
	Status map[string]string `json:"status"`
	Image  string            `json:"image"`
	Age    string            `json:"age"`
}

type listedWorkloads struct {
	NextAfter string
	Total     int
	Workloads []listedWorkload
}

func listJSON(t *testing.T, socket string, args ...string) listedWorkloads {
	t.Helper()

	out, note := workloadList(t, socket, append(args, "--json")...)
	if note != "" || strings.ContainsAny(out, "\x1b\u202e") {
		t.Fatalf("JSON list = %q, stderr = %q", out, note)
	}

	var fields map[string]json.RawMessage

	readListField(t, []byte(out), &fields)

	if string(fields["schema_version"]) != `"v1"` {
		t.Fatalf("missing or unrecognized schema version in %q", out)
	}

	var result listedWorkloads

	readListField(t, fields["total"], &result.Total)
	readListField(t, fields["workloads"], &result.Workloads)

	if cursor := fields["next_after"]; cursor != nil {
		readListField(t, cursor, &result.NextAfter)
	}

	return result
}

func readListField(t *testing.T, input []byte, value any) {
	t.Helper()

	err := json.Unmarshal(input, value)
	if err != nil {
		t.Fatalf("decode workload list field %q: %v", input, err)
	}
}

func workloadList(t *testing.T, socket string, args ...string) (string, string) {
	t.Helper()

	path, err := filepath.Abs(os.Getenv("AFAKT_NEXT_TEST_BIN"))
	if err != nil {
		t.Fatal(err)
	}

	cmd := new(exec.Cmd)
	cmd.Path = path
	cmd.Args = append([]string{path, "--socket", socket, "workload", listVerb}, args...)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err = cmd.Run()
	if err != nil {
		t.Fatalf("workload list %v: %v, stderr: %s", args, err, stderr.String())
	}

	return stdout.String(), stderr.String()
}

func insertListWorkload(
	t *testing.T,
	database *sql.DB,
	created time.Time,
	phase, image string,
) string {
	t.Helper()

	workloadID := typeid.New("workload", created, [10]byte{})

	spec, err := json.Marshal(map[string]any{
		"containers": []map[string]string{{"image": image}},
	})
	if err != nil {
		t.Fatal(err)
	}

	const query = `INSERT INTO workloads (id, project_id, spec, created_at, ttl, phase, revision)
		VALUES ($1, $2, $3, $4, $5, $6, 1)`

	_, err = database.ExecContext(t.Context(), query, workloadID, projects.DefaultID, string(spec),
		created.Format("2006-01-02T15:04:05.000000Z"), int64(time.Hour), phase)
	if err != nil {
		t.Fatal(err)
	}

	return workloadID
}
