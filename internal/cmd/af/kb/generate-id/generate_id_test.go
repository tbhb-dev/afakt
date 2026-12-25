// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package generateid_test

import (
	"bytes"
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	generateid "go.tbhb.dev/afakt/internal/cmd/af/kb/generate-id"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/cmd/af/kb/generate-id:generate-id_test --test_arg=-rapid.seed=SEED

// A UUIDv7 has 48 bits for the time, from 1970 on.
const lastMillisecond = 1<<48 - 1

// execute runs the command as at this millisecond, and returns its standard
// output and error.
func execute(t *testing.T, format string, milliseconds int64, args ...string) (string, error) {
	t.Helper()

	var stdout bytes.Buffer

	//nolint:exhaustruct_v5 // The command writes to Stdout alone.
	cmd := generateid.NewCmdGenerateID(factory.Factory{Stdout: &stdout},
		func() (cmdutil.OutputMode, error) {
			return cmdutil.OutputMode{Format: format, Agent: false}, nil
		},
		func() time.Time { return time.UnixMilli(milliseconds) })
	cmd.SetArgs(append([]string{}, args...)) // Cobra reads os.Args for nil.
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	err := cmd.ExecuteContext(t.Context())

	return stdout.String(), err
}

// generate returns the ID that the plain output has, which is one line.
func generate(t *testing.T, run *rapid.T, milliseconds int64) string {
	t.Helper()

	out, err := execute(t, cmdutil.ModePlain, milliseconds)

	line, found := strings.CutSuffix(out, "\n")
	if err != nil || !found || strings.Contains(line, "\n") {
		run.Logf("output %q, %v", out, err)
		run.Fatal("no single line with an ID")
	}

	return line
}

// recordID returns the pattern that the knowledge base has for x-afakt-id.
func recordID(t *testing.T) *regexp.Regexp {
	t.Helper()

	schema, err := os.ReadFile(testkit.Runfile(t, "docs/cue/definitions.cue"))
	if err != nil {
		t.Fatal(err)
	}

	found := regexp.MustCompile(`(?m)^#Id: =~"(.+)"$`).FindSubmatch(schema)
	if found == nil {
		t.Fatal("no #Id in the schema")
	}

	return regexp.MustCompile(string(found[1]))
}

// The knowledge base accepts every ID, at any time.
func TestIDMatchesSchema(t *testing.T) {
	t.Parallel()

	pattern := recordID(t)

	rapid.Check(t, func(run *rapid.T) {
		id := generate(t, run, rapid.Int64Range(0, lastMillisecond).Draw(run, "milliseconds"))
		if !pattern.MatchString(id) {
			run.Logf("got %q", id)
			run.Fatal("the schema refuses the ID")
		}
	})
}

// No two IDs are the same, not even two of one millisecond.
func TestIDsDiffer(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		milliseconds := rapid.Int64Range(0, lastMillisecond).Draw(run, "milliseconds")

		first := generate(t, run, milliseconds)
		if generate(t, run, milliseconds) == first {
			run.Fatal("two IDs of one millisecond are the same")
		}
	})
}

// An ID of a later millisecond sorts after an earlier one.
func TestIDsSortByTime(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		earlier := rapid.Int64Range(0, lastMillisecond-1).Draw(run, "earlier")

		// Neighbors are the closest case, so draw them often.
		later := earlier + rapid.OneOf(
			rapid.Just(int64(1)), rapid.Int64Range(1, lastMillisecond-earlier),
		).Draw(run, "gap")

		first, second := generate(t, run, earlier), generate(t, run, later)
		if first >= second {
			run.Logf("%q, then %q", first, second)
			run.Fatal("a later ID doesn't sort after an earlier one")
		}
	})
}

type closed struct{}

func (closed) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestFailures(t *testing.T) {
	t.Parallel()

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		out, err := execute(t, format, 0, "extra")
		if err == nil || out != "" {
			t.Errorf("%s with an argument: %q, %v", format, out, err)
		}

		//nolint:exhaustruct_v5 // The command writes to Stdout alone.
		cmd := generateid.NewCmdGenerateID(factory.Factory{Stdout: closed{}},
			func() (cmdutil.OutputMode, error) {
				return cmdutil.OutputMode{Format: format, Agent: false}, nil
			}, time.Now)
		cmd.SetArgs([]string{})
		cmd.SilenceErrors, cmd.SilenceUsage = true, true

		err = cmd.ExecuteContext(t.Context())
		if !errors.Is(err, os.ErrClosed) {
			t.Errorf("%s to a closed output: %v", format, err)
		}
	}

	//nolint:exhaustruct_v5 // The command writes to Stdout alone.
	cmd := generateid.NewCmdGenerateID(factory.Factory{},
		func() (cmdutil.OutputMode, error) { return cmdutil.OutputMode{}, errors.ErrUnsupported },
		time.Now)
	cmd.SetArgs([]string{})
	cmd.SilenceErrors, cmd.SilenceUsage = true, true

	err := cmd.ExecuteContext(t.Context())
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("without an output mode: %v", err)
	}
}
