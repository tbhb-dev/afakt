// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package join_test

import (
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/join"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const (
	address = "https://worker-api.example.com:8443"
	domain  = "prod.example.com"
	token   = "not-a-real-join-token"
	folder  = "/var/lib/afakt-worker"
	shown   = "Server:        " + address + "\nTrust domain:  " + domain + "\n"
)

// worker stands in for the one on this computer, and notes what it gets.
type worker struct {
	err  error
	got  []string
	ends bool // The context of the join ends by an interrupt.
}

func (w *worker) Join(_ context.Context, text, name string) (workloads.WorkerServer, error) {
	w.got = append(w.got, text, name)

	if w.ends {
		return workloads.WorkerServer{}, context.Canceled
	}

	return workloads.WorkerServer{Address: address, TrustDomain: domain, WorkerID: "w"}, w.err
}

// trial is one run of the command, with what it did.
type trial struct {
	worker   worker
	answer   bool
	noAnswer error // Why nobody can answer.
	hostname string
	stdin    string

	asked       []string // Each text and question.
	out, stderr strings.Builder
}

func (tr *trial) run(t *testing.T, args ...string) error {
	t.Helper()

	cmd := join.NewCmdJoin(join.Options{
		Connect: func(string) (join.Worker, error) { return &tr.worker, nil },
		Ask: func(_ context.Context, text, question string) (bool, error) {
			tr.asked = append(tr.asked, text, question)

			return tr.answer, tr.noAnswer
		},
		Stdin:          strings.NewReader(tr.stdin),
		Hostname:       func() (string, error) { return tr.hostname, nil },
		FolderVariable: "AFAKT_TEST_FOLDER",
	}, join.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	cmd.SetOut(&tr.out)
	cmd.SetErr(&tr.stderr)

	return cmd.ExecuteContext(t.Context())
}

// said is everything that the run showed.
func (tr *trial) said(err error) string {
	said := tr.out.String() + tr.stderr.String() + strings.Join(tr.asked, "")
	if err != nil {
		said += err.Error() + cli.Hint(err)
	}

	return said
}

func pasted(t *testing.T) string {
	t.Helper()

	text, err := workloads.JoinString{
		Address: address, TrustDomain: domain,
		TrustBundle: jsontext.Value(`{"keys":[{"kty":"EC"}]}`),
		JoinToken:   workloads.NewCredentialToken(token),
	}.Encode()
	if err != nil {
		t.Fatal(err)
	}

	return text
}

func code(err error) string {
	found, _ := cli.ErrorCode(err)

	return found
}

// Each of the three ways gives the worker the whole string, after a yes.
func TestJoinSources(t *testing.T) {
	t.Parallel()

	text := pasted(t)
	file := filepath.Join(t.TempDir(), "string")

	err := os.WriteFile(file, []byte(text+"\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for way, args := range map[string][]string{
		"-":            {"-"},
		"--token":      {"--token", text},
		"--token-file": {"--token-file", file},
	} {
		t.Run(way, func(t *testing.T) {
			t.Parallel()

			tr := &trial{answer: true, hostname: "Studio"}
			if way == "-" {
				tr.stdin = "  " + text + "\r\n"
			}

			err := tr.run(t, args...)
			if err != nil || len(tr.worker.got) != 2 || tr.worker.got[0] != text ||
				tr.worker.got[1] != "studio" {
				t.Fatalf("the worker got %d values, %v", len(tr.worker.got), err)
			}

			wantAsked := shown + "\nThis server can then run virtual machines on this " +
				"computer and use its network.\nJoin it?"
			if strings.Join(tr.asked, "") != wantAsked {
				t.Errorf("asked %q", tr.asked)
			}

			if got := tr.out.String(); got != "Joined "+domain+" as studio.\n" {
				t.Errorf("said %q", got)
			}
		})
	}
}

// With --yes, nobody is asked, and the server still shows.
func TestJoinAhead(t *testing.T) {
	t.Parallel()

	tr := &trial{stdin: pasted(t)}
	err := tr.run(t, "-", "--yes", "--name", "box-2")

	if err != nil || tr.asked != nil || len(tr.worker.got) != 2 {
		t.Fatalf("asked %q, sent %d, %v", tr.asked, len(tr.worker.got), err)
	}

	if got := tr.out.String(); got != shown+"Joined "+domain+" as box-2.\n" {
		t.Errorf("said %q", got)
	}
}

// Without a yes, the worker gets nothing.
func TestJoinNotAgreed(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		answer error
		code   string
	}{
		"no":          {nil, "not-confirmed"},
		"no terminal": {cliprompt.ErrInteractiveRequired, "interactive-required"},
		"Ctrl+C":      {new(cli.CancelError), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// A yes that comes with a failure counts for nothing.
			tr := &trial{stdin: pasted(t), answer: test.answer != nil, noAnswer: test.answer,
				hostname: "studio"}
			err := tr.run(t, "-")

			if tr.worker.got != nil {
				t.Fatal("the worker got a request")
			}

			if err == nil || code(err) != test.code || (test.code == "") != cli.Interrupted(err) {
				t.Errorf("got %v", err)
			}
		})
	}
}

// encoded makes a string by hand, for what [workloads.JoinString.Encode] refuses.
func encoded(server, trust string) string {
	return "afakt_wt_" + base64.RawURLEncoding.EncodeToString([]byte(`{"address":`+
		strconv.Quote(server)+`,"trustDomain":`+strconv.Quote(trust)+
		`,"trustBundle":{"keys":[]},"joinToken":"`+token+`"}`))
}

// A name that could hide what it is never shows, and nothing is asked or sent.
func TestJoinHiddenName(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ server, trust string }{
		"line break in the server": {"https://evil.example\nServer: https://good.example", domain},
		"carriage return":          {"https://evil.example\rhttps://good.example", domain},
		"escape in the server":     {"https://evil.example\u001b[2K", domain},
		"a Cyrillic letter":        {"https://exаmple.com", domain},
		"turned text":              {"https://‮moc.elpmaxe", domain},
		"user in the server":       {"https://good.example@evil.example", domain},
		"path in the server":       {"https://evil.example/https://good.example", domain},
		"a server too long to see": {"https://good.example." + strings.Repeat("a", 300), domain},
		"line break in the domain": {address, "evil\nTrust domain:  prod.example.com"},
		"escape in the domain":     {address, "evil\u001b[1A"},
		"another letter":           {address, "prоd.example.com"},
		"space in the domain":      {address, "prod.example.com   "},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tr := &trial{stdin: encoded(test.server, test.trust), answer: true, hostname: "studio"}

			for _, args := range [][]string{{"-"}, {"-", "--yes"}} {
				tr.stdin = encoded(test.server, test.trust)
				err := tr.run(t, args...)

				if code(err) != "invalid-join-string" || tr.asked != nil || tr.worker.got != nil {
					t.Fatalf("asked %q, sent %d, %v", tr.asked, len(tr.worker.got), err)
				}

				for _, char := range tr.said(err) {
					if char != '\n' && (char < ' ' || char > '~') {
						t.Fatalf("shows %q", tr.said(err))
					}
				}
			}
		})
	}
}

func TestJoinName(t *testing.T) {
	t.Parallel()

	for hostname, want := range map[string]string{
		"studio":                        "studio",
		"Pats-Laptop.local":             "pats-laptop",
		"BOX.LOCAL.":                    "box",
		"desk-01.example.net":           "desk-01-example-net",
		"my_box (2)":                    "my-box-2",
		"42-answers":                    "answers",
		strings.Repeat("a", 62) + "-bc": strings.Repeat("a", 62),
		"":                              "",
		"1234":                          "",
		".local":                        "",
		"--":                            "",
	} {
		tr := &trial{stdin: pasted(t), answer: true, hostname: hostname}
		err := tr.run(t, "-")

		switch {
		case want == "":
			if code(err) != "worker-name-required" || !strings.Contains(err.Error(), "--name") ||
				tr.asked != nil || tr.worker.got != nil {
				t.Errorf("%q: %v", hostname, err)
			}
		case err != nil || len(tr.worker.got) != 2 || tr.worker.got[1] != want:
			t.Errorf("%q: sent %d values, %v, want %q", hostname, len(tr.worker.got), err, want)
		}
	}

	for _, given := range []string{"Studio", "a b", "9lives", strings.Repeat("a", 64)} {
		tr := &trial{stdin: pasted(t), answer: true}

		err := tr.run(t, "-", "--name", given)
		if code(err) != "invalid-worker-name" || tr.worker.got != nil {
			t.Errorf("%q: %v", given, err)
		}
	}
}

// Each failure of the worker has a message of its own, with what to do.
func TestJoinFailures(t *testing.T) {
	t.Parallel()

	for want, test := range map[string]struct {
		err  error
		says []string
	}{
		"no-worker": {
			&workloads.NoWorkerError{Folder: folder},
			[]string{folder, "afakt worker start", "token still works"},
		},
		"worker-has-server": {
			&workloads.WorkerHasServerError{Server: workloads.WorkerServer{
				Address: "https://other.example", TrustDomain: "other\u001b.example", WorkerID: "",
			}},
			[]string{"https://other.example", `other\x1b.example`, "afakt worker leave"},
		},
		"worker-token-used": {
			&workloads.WorkerTokenUsedError{TokenID: "token_7\n"},
			[]string{`token_7\n`, "somebody else may have been first", "afakt worker token list",
				"afakt worker remove"},
		},
		"wrong-server":         {workloads.ErrWorkerWrongServer, []string{"didn't send it the token"}},
		"name-in-use":          {workloads.ErrNameInUse, []string{"studio", "--name"}},
		"worker-token-ended":   {workloads.ErrWorkerTokenEnded, []string{"afakt worker token create"}},
		"keychain-unavailable": {workloads.ErrWorkerKeychain, []string{"Unlock it"}},
		"no-key-store":         {workloads.ErrWorkerNoKeyStore, []string{"--key-in-file"}},
		"server-unavailable":   {workloads.ErrWorkerServerAway, []string{"can reach it"}},
		"invalid-join-string":  {workloads.ErrInvalidJoinString, []string{"Copy the whole"}},
		"worker-failed":        {cli.NewCodeError("worker-failed", "boom"), []string{"boom"}},
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			text := pasted(t)
			tr := &trial{stdin: text, answer: true, hostname: "studio", worker: worker{err: test.err}}
			err := tr.run(t, "-")

			if code(err) != want {
				t.Fatalf("got %q: %v", code(err), err)
			}

			for _, part := range test.says {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("%q lacks %q", err, part)
				}
			}

			noSecret(t, tr.said(err), text)
		})
	}
}

// noSecret fails if said has the string, its payload or the token.
func noSecret(t *testing.T, said, text string) {
	t.Helper()

	for _, secret := range []string{text, strings.TrimPrefix(text, "afakt_wt_"), token} {
		if strings.Contains(said, secret) {
			t.Errorf("a secret is in %q", said)
		}
	}
}

// An interrupt while the worker joins says that the worker goes on.
func TestJoinInterrupted(t *testing.T) {
	t.Parallel()

	tr := &trial{stdin: pasted(t), answer: true, hostname: "studio", worker: worker{ends: true}}
	err := tr.run(t, "-")

	if !errors.Is(err, context.Canceled) || !strings.Contains(tr.stderr.String(), "goes on") {
		t.Errorf("said %q, %v", tr.stderr.String(), err)
	}
}

// A mistake on the command line never shows the string that came with it.
func TestJoinUsage(t *testing.T) {
	t.Parallel()

	text := pasted(t)

	for name, args := range map[string][]string{
		"no source":                 {},
		"two sources":               {"-", "--token", text},
		"both flags":                {"--token", text, "--token-file", "f"},
		"the string as an argument": {text},
		"two arguments":             {"-", text},
		"a wrong value of a flag":   {"-", "--yes=" + text},
		"the string as a file":      {"--token-file", text},
		"a wrong string":            {"--token", text + "?"},
		"the string as a name":      {"-", "--name", text},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tr := &trial{stdin: text, answer: true, hostname: "studio"}
			err := tr.run(t, args...)

			if err == nil || tr.worker.got != nil || tr.asked != nil {
				t.Fatalf("sent %d, %v", len(tr.worker.got), err)
			}

			noSecret(t, tr.said(err), text)
		})
	}
}
