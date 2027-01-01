// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package list_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload/list"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const jsonFlag = "--json"

const (
	cursor = "workload_01kc000000e008000000000001"
	page   = `{"total":2,"nextAfter":"` + cursor + `","workloads":[{"id":"` + cursor +
		`","image":"example.test/image","phase":"Active","createdAt":"2026-12-30T00:00:00Z"}]}`
)

func TestList(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, body, want, age, note string
		flags                       []string
		status                      int
	}{
		{
			name: "text", body: page, want: "Active", age: "12s",
			note:  "Showing 1 of 2 workloads. Use --after " + cursor,
			flags: []string{"--plain"}, status: 0,
		},
		{
			name: "json", body: page, want: `"next_after":"` + cursor + `"`, age: `"age":"12s"`,
			note: "", flags: []string{jsonFlag}, status: 0,
		},
		{
			name: "empty", body: `{"total":0,"workloads":[]}`, want: "", age: "",
			note: "No workloads.", flags: []string{"--plain"}, status: 0,
		},
		{
			name: "invalid timestamp", body: strings.Replace(page, "2026-12-30T00:00:00Z", "bad", 1),
			want: "server-answer", age: "", note: "", flags: []string{jsonFlag}, status: 1,
		},
		{
			name: "refusal", body: `{"code":"NotAllowed","detail":"forbidden","status":403}`,
			want: "not-allowed", age: "", note: "", flags: []string{jsonFlag}, status: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(listResponse(t, test.body, test.name == "refusal"))
			defer server.Close()

			args := append([]string{"--limit", "1", "--after", cursor}, test.flags...)
			status, output := execute(t, server.URL, args...)

			if status != test.status || !strings.Contains(output, test.want) ||
				!strings.Contains(output, test.age) || !strings.Contains(output, test.note) {
				t.Errorf("exit %d, output %q", status, output)
			}
		})
	}
}

func listResponse(t *testing.T, body string, refused bool) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		if request.Method != http.MethodGet || request.URL.Path != "/api/v1/workloads" ||
			query.Get("limit") != "1" || query.Get("after") != cursor {
			t.Errorf("unexpected HTTP request %s %s", request.Method, request.URL)
		}

		if refused {
			writer.Header().Set("Content-Type", "application/problem+json")
			writer.WriteHeader(http.StatusForbidden)
		} else {
			writer.Header().Set("Content-Type", "application/json")
		}

		_, _ = fmt.Fprint(writer, body)
	})
}

func TestListInvalidLimit(t *testing.T) {
	t.Parallel()

	status, output := execute(t, "", "--limit", "0")
	if status != 1 || !strings.Contains(output, "--limit must be between 1 and 100") {
		t.Errorf("exit %d, output %q", status, output)
	}
}

var errNoClient = errors.New("unexpected client construction")

func fixedNow() time.Time {
	return time.Date(2026, 12, 30, 0, 0, 12, 0, time.UTC)
}

func execute(t *testing.T, address string, args ...string) (int, string) {
	t.Helper()

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	opts := list.Options{
		Client: func() (*sdk.Client, error) {
			if address == "" {
				return nil, errNoClient
			}

			return sdk.New(
				sdk.Config{Address: address, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0},
			)
		},
		Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"), Now: fixedNow,
	}

	var output strings.Builder

	root.AddCommand(list.NewCmdList(opts, list.Run))
	root.SetArgs(append([]string{"list"}, args...))
	root.SetOut(&output)
	root.SetErr(&output)

	err := root.ExecuteContext(t.Context())
	status := cli.Exit(err, &output, cli.OutputMode{Format: "", Agent: false})

	return status, output.String()
}
