// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/workload"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	testWorkloadID = "workload_0123456789abcdefghjkmnpqrs"
	testInstanceID = "workload_instance_0123456789abcdefghjkmnpqrs"
	testImage      = "example.test/agent@sha256:" +
		"0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	marker = "ghp_NOT_A_NAME_SECRET_VALUE"
)

func runWorkload(t *testing.T, serverURL string, args ...string) (int, string) {
	t.Helper()

	var out strings.Builder

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: serverURL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process,
		Output:  output,
	}))
	root.SetArgs(args)
	root.SetOut(&out)
	root.SetErr(&out)

	status := cli.Exit(root.ExecuteContext(t.Context()), &out,
		cli.OutputMode{Format: "", Agent: false})

	return status, out.String()
}

func TestRunUsageErrorsExit125(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ args, want string }{
		{"", "--image is required"},
		{"--unknown", "unknown flag"},
		{"--image example.test/agent:latest", "digest"},
		{"--image " + testImage + " --vcpus 0", "--vcpus"},
		{"--image " + testImage + " --memory 6GBx", "--memory"},
		{"--image " + testImage + " --llm-profile bad", "--llm-profile"},
		{"--image " + testImage + " --github-token " + marker, "--github-token"},
		{"--image " + testImage + " echo hi", "put -- before the command"},
		{"--image " + testImage + " --disk workspace", "--disk needs NAME=SIZE, such as workspace=64GiB"},
		{"--image " + testImage + " --disk home=4GiB", "--disk home: a local workload keeps"},
		{"--image " + testImage + " --disk system=4GiB", `no disk "system": use workspace or scratch`},
		{"--image " + testImage + " --disk scratch=4GiB --disk scratch=4GiB", "--disk scratch is given twice"},
		{"--image " + testImage + " --disk workspace=2TiB", "--disk workspace needs a size above zero"},
	} {
		args := append([]string{"workload", "run"}, strings.Fields(test.args)...)
		status, out := runWorkload(t, "http://never.invalid", args...)

		if status != 125 || !strings.HasPrefix(out, "error: usage: ") ||
			!strings.Contains(out, test.want) || strings.Contains(out, marker) {
			t.Errorf("%s: exit %d, out %q", test.args, status, out)
		}
	}
}

func terminalServer(t *testing.T, text string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			switch {
			case req.Method == http.MethodPost && req.URL.Path == "/api/v1/workloads":
				writer.Header().Set("Content-Type", "application/json")
				writer.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(writer, `{"id":"`+testWorkloadID+`","firstInstanceID":"`+
					testInstanceID+`","state":"Waiting"}`)
			case strings.HasSuffix(req.URL.Path, "/output/Stdout"),
				strings.HasSuffix(req.URL.Path, "/output/Stderr"):
				writer.Header().Set("Content-Type", "application/octet-stream")
				writer.Header().Set("Afakt-Output-End", strconv.Itoa(len(text)))
				writer.Header().Set("Afakt-Output-State", "Complete")

				body := text
				if req.URL.Query().Get("offset") != "0" {
					body = ""
				}

				_, _ = io.WriteString(writer, body)
			default:
				writer.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(writer, `{"id":"`+testInstanceID+`","workloadID":"`+
					testWorkloadID+`","state":"Ended","outcome":"Succeeded","exitCode":0,`+
					`"stdout":"Complete","stderr":"Complete","outputMissing":false}`)
			}
		}),
	)
	t.Cleanup(server.Close)

	return server
}

func executeWithStreams(t *testing.T, serverURL string, stdout, stderr io.Writer, args ...string) {
	t.Helper()

	root := new(cobra.Command)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetFlagErrorFunc(cli.FlagErrorFunc)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(workload.NewCmdWorkload(workload.Options{
		Client: func() (*sdk.Client, error) {
			return sdk.New(sdk.Config{
				Address: serverURL, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
			})
		},
		Process: process,
		Output:  output,
	}))
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}
}

func TestRunTerminalEscaping(t *testing.T) {
	t.Parallel()

	const (
		hostile = "\x1b]52;c;aGk=\a\x1b[31mred\x1b[0m\n"
		visible = `\x1b]52;c;aGk=\a` + "\x1b[31mred\x1b[0m\r\n"
	)

	terminal, user, err := pty.Open()
	if errors.Is(err, pty.ErrUnsupported) {
		t.Skip("this system has no pseudo terminal")
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = terminal.Close() })

	got := make(chan string, 1)

	go func() {
		data, _ := io.ReadAll(terminal)
		got <- string(data)
	}()

	file, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}

	server := terminalServer(t, hostile)
	executeWithStreams(
		t, server.URL, file, user, "workload", "run", "--image", testImage, "--", "agent",
	)

	for _, open := range []io.Closer{file, user} {
		err = open.Close()
		if err != nil {
			t.Fatal(err)
		}
	}

	written, err := os.ReadFile(file.Name())
	if err != nil || string(written) != hostile {
		t.Errorf("file got %q, want %q, err %v", written, hostile, err)
	}

	if shown := <-got; shown != visible {
		t.Errorf("terminal got %q, want %q", shown, visible)
	}
}

// A size that either command gets reaches the request, rounded up, and only for
// the disks that it names. A refused size sends no request.
func TestDiskSizesReachTheRequest(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ flags, want string }{
		{"", ""},
		{"--disk workspace=63GiB", `"disks":{"workspace":"64GiB"}`},
		{"--disk scratch=1B", `"disks":{"scratch":"2GiB"}`},
		{"--disk scratch=4GiB --disk workspace=1.5TiB", ""},
		{"--disk scratch=4GiB --disk workspace=0.5TiB", `"disks":{"scratch":"4GiB","workspace":"512GiB"}`},
	} {
		for _, command := range []string{"create", "run"} {
			sent := make(chan string, 1)
			server := diskServer(t, sent)

			args := append(
				[]string{"workload", command, "--image", testImage},
				strings.Fields(test.flags)...,
			)
			status, out := runWorkload(t, server.URL, args...)

			checkDiskRequest(t, command+" "+test.flags, test.want, status, out, sent)
		}
	}
}

func checkDiskRequest(t *testing.T, name, want string, status int, out string, sent <-chan string) {
	t.Helper()

	refused := strings.Contains(name, "1.5TiB")

	select {
	case body := <-sent:
		switch {
		case refused:
			t.Errorf("%s: sent %s", name, body)
		case want == "" && strings.Contains(body, `"disks"`):
			t.Errorf("%s: sent disks in %s", name, body)
		case !strings.Contains(body, want):
			t.Errorf("%s: sent %s, want %s", name, body, want)
		}
	default:
		if !refused || status == 0 {
			t.Errorf("%s: no request, exit %d, out %q", name, status, out)
		}
	}
}

// diskServer keeps the body of a create request, and then fails it.
func diskServer(t *testing.T, sent chan<- string) *httptest.Server {
	t.Helper()

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, req *http.Request) {
			body, err := io.ReadAll(req.Body)
			if err == nil {
				sent <- string(body)
			}

			writer.WriteHeader(http.StatusInternalServerError)
		}),
	)
	t.Cleanup(server.Close)

	return server
}
