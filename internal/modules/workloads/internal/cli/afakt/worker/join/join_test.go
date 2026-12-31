// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package join_test

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json/jsontext"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/join"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const (
	address  = "https://worker-api.example.com:8443"
	domain   = "prod.example.com"
	planted  = "not-a-real-join-token"
	folder   = "/var/lib/afakt-worker"
	computer = "studio"
	byValue  = "--token"
	byFile   = "--token-file"
	shown    = "Server:        " + address + "\nTrust domain:  " + domain + "\n"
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

func (attempt *trial) run(t *testing.T, args ...string) error {
	t.Helper()

	root := new(cobra.Command)
	root.Use = "afakt"
	output := cli.RegisterOutputFlags(root, "AFAKT_TEST_")
	root.AddCommand(join.NewCmdJoin(join.Options{
		Connect: func(string) (join.Worker, error) { return &attempt.worker, nil },
		Ask: func(_ context.Context, text, question string) (bool, error) {
			attempt.asked = append(attempt.asked, text, question)

			return attempt.answer, attempt.noAnswer
		},
		Stdin:          strings.NewReader(attempt.stdin),
		Hostname:       func() (string, error) { return attempt.hostname, nil },
		FolderVariable: "AFAKT_TEST_FOLDER", Output: output,
		Process: unset(),
	}, join.Run))
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetArgs(append([]string{"join"}, args...))
	root.SetOut(&attempt.out)
	root.SetErr(&attempt.stderr)

	return errors.Join(root.ExecuteContext(t.Context()))
}

// invalidString is the code for a string that the command can't use.
const invalidString = "invalid-join-string"

// newTrial is a run with stdin on standard input, on a computer whose name is studio, by a
// person who says yes.
func newTrial(stdin string) *trial {
	attempt := new(trial)
	attempt.stdin, attempt.answer, attempt.hostname = stdin, true, computer

	return attempt
}

// said is everything that the run showed.
func (attempt *trial) said(err error) string {
	said := attempt.out.String() + attempt.stderr.String() + strings.Join(attempt.asked, "")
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
		JoinToken:   workloads.NewCredentialToken(planted),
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
		"-":     {"-"},
		byValue: {byValue, text},
		byFile:  {byFile, file},
	} {
		t.Run(way, func(t *testing.T) {
			t.Parallel()

			attempt := newTrial("")
			attempt.hostname = "Studio"

			if way == "-" {
				attempt.stdin = "  " + text + "\r\n"
			}

			err := attempt.run(t, args...)
			if err != nil || len(attempt.worker.got) != 2 || attempt.worker.got[0] != text ||
				attempt.worker.got[1] != computer {
				t.Fatalf("the worker got %d values, %v", len(attempt.worker.got), err)
			}

			wantAsked := shown + "\nThis server can then run virtual machines on this " +
				"computer and use its network.\nJoin it?"
			if strings.Join(attempt.asked, "") != wantAsked {
				t.Errorf("asked %q", attempt.asked)
			}

			if got := attempt.out.String(); got != "Joined "+domain+" as studio.\n" {
				t.Errorf("said %q", got)
			}
		})
	}
}

// With --yes, nobody is asked, and the server still shows.
func TestJoinAhead(t *testing.T) {
	t.Parallel()

	attempt := new(trial)
	attempt.stdin = pasted(t)
	err := attempt.run(t, "-", "--yes", "--name", "box-2")

	if err != nil || attempt.asked != nil || len(attempt.worker.got) != 2 {
		t.Fatalf("asked %q, sent %d, %v", attempt.asked, len(attempt.worker.got), err)
	}

	if got := attempt.out.String(); got != shown+"Joined "+domain+" as box-2.\n" {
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
			attempt := newTrial(pasted(t))
			attempt.answer, attempt.noAnswer = test.answer != nil, test.answer
			err := attempt.run(t, "-")

			if attempt.worker.got != nil {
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
		`,"trustBundle":{"keys":[]},"joinToken":"`+planted+`"}`))
}

// A name that could hide what it is never shows, and nothing is asked or sent.
func TestJoinHiddenName(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ server, trust string }{
		"line break in the server": {"https://evil.example\nServer: https://good.example", domain},
		"carriage return":          {"https://evil.example\rhttps://good.example", domain},
		"escape in the server":     {"https://evil.example\u001b[2K", domain},
		"a Cyrillic letter":        {"https://exаmple.com", domain},
		"turned text":              {"https://\u202emoc.elpmaxe", domain},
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

			refusesHidden(t, encoded(test.server, test.trust))
		})
	}
}

// refusesHidden fails unless the command refuses text, shows only plain characters, and
// asks and sends nothing, with and without --yes.
func refusesHidden(t *testing.T, text string) {
	t.Helper()

	attempt := newTrial(text)

	for _, args := range [][]string{{"-"}, {"-", "--yes"}} {
		attempt.stdin = text
		err := attempt.run(t, args...)

		if code(err) != invalidString || attempt.asked != nil || attempt.worker.got != nil {
			t.Fatalf("asked %q, sent %d, %v", attempt.asked, len(attempt.worker.got), err)
		}

		for _, char := range attempt.said(err) {
			if char != '\n' && (char < ' ' || char > '~') {
				t.Fatalf("shows %q", attempt.said(err))
			}
		}
	}
}

func TestJoinName(t *testing.T) {
	t.Parallel()

	for hostname, want := range map[string]string{
		computer:                        computer,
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
		attempt := newTrial(pasted(t))
		attempt.hostname = hostname
		err := attempt.run(t, "-")

		switch {
		case want == "":
			if code(err) != "worker-name-required" || !strings.Contains(err.Error(), "--name") ||
				attempt.asked != nil || attempt.worker.got != nil {
				t.Errorf("%q: %v", hostname, err)
			}
		case err != nil || len(attempt.worker.got) != 2 || attempt.worker.got[1] != want:
			t.Errorf(
				"%q: sent %d values, %v, want %q",
				hostname,
				len(attempt.worker.got),
				err,
				want,
			)
		}
	}
}

func TestJoinNameGiven(t *testing.T) {
	t.Parallel()

	for _, given := range []string{"Studio", "a b", "9lives", strings.Repeat("a", 64)} {
		attempt := newTrial(pasted(t))

		err := attempt.run(t, "-", "--name", given)
		if code(err) != "invalid-worker-name" || attempt.worker.got != nil {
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
			[]string{
				`token_7\n`, "somebody else may have been first", "afakt worker token list",
				"afakt worker remove",
			},
		},
		"wrong-server":         {workloads.ErrWorkerWrongServer, []string{"didn't send it the token"}},
		"name-in-use":          {workloads.ErrNameInUse, []string{computer, "--name"}},
		"worker-token-ended":   {workloads.ErrWorkerTokenEnded, []string{"afakt worker token create"}},
		"keychain-unavailable": {workloads.ErrWorkerKeychain, []string{"Unlock it"}},
		"no-key-store":         {workloads.ErrWorkerNoKeyStore, []string{"--key-in-file"}},
		"server-unavailable":   {workloads.ErrWorkerServerAway, []string{"can reach it"}},
		invalidString:          {workloads.ErrInvalidJoinString, []string{"Copy the whole"}},
		"worker-failed":        {cli.NewCodeError("worker-failed", "boom"), []string{"boom"}},
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()

			text := pasted(t)
			attempt := newTrial(text)
			attempt.worker.err = test.err
			err := attempt.run(t, "-")

			if code(err) != want {
				t.Fatalf("got %q: %v", code(err), err)
			}

			for _, part := range test.says {
				if !strings.Contains(err.Error(), part) {
					t.Errorf("%q lacks %q", err, part)
				}
			}

			noSecret(t, attempt.said(err), text)
		})
	}
}

// noSecret fails if said has the string, its payload or the token.
func noSecret(t *testing.T, said, text string) {
	t.Helper()

	for _, secret := range []string{text, strings.TrimPrefix(text, "afakt_wt_"), planted} {
		if strings.Contains(said, secret) {
			t.Errorf("a secret is in %q", said)
		}
	}
}

// wide returns text in UTF-16 after its byte order mark, as Windows PowerShell 5.1 writes a
// file.
func wide(order binary.AppendByteOrder, text string) string {
	data := order.AppendUint16(nil, 0xFEFF)
	for _, unit := range utf16.Encode([]rune(text)) {
		data = order.AppendUint16(data, unit)
	}

	return string(data)
}

// A byte order mark says how a file or standard input is encoded. Text without one stays
// as it is, and UTF-16 that's broken is refused without a part of it.
func TestJoinByteOrderMarks(t *testing.T) {
	t.Parallel()

	text := pasted(t)
	line := text + "\r\n"
	little, big := wide(binary.LittleEndian, line), wide(binary.BigEndian, line)

	for name, test := range map[string]struct {
		content string
		joins   bool
	}{
		"no mark":                       {line, true},
		"a mark of UTF-8":               {"\xef\xbb\xbf" + line, true},
		"UTF-16, little end first":      {little, true},
		"UTF-16, big end first":         {big, true},
		"UTF-16 without a mark":         {little[2:], false},
		"half of a unit":                {little + "x", false},
		"half of a pair":                {little + "\x00\xd8", false},
		"half of a pair, big end first": {big + "\xdc\x00", false},
	} {
		for _, way := range []string{"-", byFile} {
			t.Run(name+" "+way, func(t *testing.T) {
				t.Parallel()

				args, stdin := []string{way}, test.content
				if way == byFile {
					args, stdin = []string{way, stringFile(t, test.content)}, ""
				}

				attempt := newTrial(stdin)
				err := attempt.run(t, args...)

				if test.joins {
					sent(t, attempt, err, text)

					return
				}

				// Half of a unit or of a pair is said to be broken UTF-16.
				notSent(t, attempt, err, text, strings.HasPrefix(name, "half"))
			})
		}
	}
}

// stringFile writes content to a file of the test, and returns its path.
func stringFile(t *testing.T, content string) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), "string")

	err := os.WriteFile(file, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	return file
}

// sent wants the worker to have got the string and a name.
func sent(t *testing.T, attempt *trial, err error, text string) {
	t.Helper()

	if err != nil || len(attempt.worker.got) != 2 || attempt.worker.got[0] != text {
		t.Fatalf("the worker got %d values: %v", len(attempt.worker.got), err)
	}
}

// notSent wants a refusal that shows no part of the string.
func notSent(t *testing.T, attempt *trial, err error, text string, broken bool) {
	t.Helper()

	if code(err) != invalidString || attempt.worker.got != nil {
		t.Fatalf("sent %d, %q: %v", len(attempt.worker.got), code(err), err)
	}

	if broken != strings.Contains(err.Error(), "UTF-16") {
		t.Errorf("said %v", err)
	}

	noSecret(t, attempt.said(err), text)
}

// An interrupt while the worker joins says that the worker goes on.
func TestJoinInterrupted(t *testing.T) {
	t.Parallel()

	attempt := newTrial(pasted(t))
	attempt.worker.ends = true
	err := attempt.run(t, "-")

	if !errors.Is(err, context.Canceled) || !strings.Contains(attempt.stderr.String(), "goes on") {
		t.Errorf("said %q, %v", attempt.stderr.String(), err)
	}
}

// A mistake on the command line never shows the string that came with it.
func TestJoinUsage(t *testing.T) {
	t.Parallel()

	text := pasted(t)

	for name, args := range map[string][]string{
		"no source":                 {},
		"two sources":               {"-", byValue, text},
		"both flags":                {byValue, text, byFile, "f"},
		"the string as an argument": {text},
		"two arguments":             {"-", text},
		"a wrong value of a flag":   {"-", "--yes=" + text},
		"the string as a file":      {byFile, text},
		"a wrong string":            {byValue, text + "?"},
		"the string as a name":      {"-", "--name", text},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			attempt := newTrial(text)
			err := attempt.run(t, args...)

			if err == nil || attempt.worker.got != nil || attempt.asked != nil {
				t.Fatalf("sent %d, %v", len(attempt.worker.got), err)
			}

			noSecret(t, attempt.said(err), text)
		})
	}
}

// unset is a process without any variable.
func unset() cli.Process {
	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return process
}
