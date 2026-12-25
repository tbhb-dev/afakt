// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package generateid_test

import (
	"bytes"
	"errors"
	"io"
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

// execute runs the command as at this time, and writes to out.
func execute(t *testing.T, format string, out io.Writer, milliseconds int64) error {
	t.Helper()

	//nolint:exhaustruct_v5 // The command writes to Stdout alone.
	cmd := generateid.NewCmdGenerateID(factory.Factory{Stdout: out},
		func() (cmdutil.OutputMode, error) {
			return cmdutil.OutputMode{Format: format, Agent: false}, nil
		},
		func() time.Time { return time.UnixMilli(milliseconds) })
	cmd.SetArgs([]string{}) // Cobra reads os.Args for nil.
	cmd.SilenceErrors, cmd.SilenceUsage = true, true

	return errors.Join(cmd.ExecuteContext(t.Context()))
}

// Each ID is one line that the knowledge base accepts. No two are the same, not
// even of one millisecond, and an ID of a later millisecond sorts later.
//
// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/cmd/af/kb/generate-id:generate-id_test --test_arg=-rapid.seed=SEED
func TestIDs(t *testing.T) {
	t.Parallel()

	schema, err := os.ReadFile(testkit.Runfile(t, "docs/cue/definitions.cue"))
	if err != nil {
		t.Fatal(err)
	}

	// A schema without #Id gives no match, and the index fails the test.
	found := regexp.MustCompile(`(?m)^#Id: =~"(.+)"$`).FindSubmatch(schema)
	line := regexp.MustCompile(strings.TrimSuffix(string(found[1]), "$") + "\n$")

	rapid.Check(t, func(run *rapid.T) {
		// A UUIDv7 has 48 bits for the time. Neighbors are the closest case, so
		// draw them often.
		const last = 1<<48 - 1

		earlier := rapid.Int64Range(0, last-1).Draw(run, "earlier")
		later := earlier + rapid.OneOf(
			rapid.Just(int64(1)), rapid.Int64Range(1, last-earlier),
		).Draw(run, "gap")

		ids := make([]string, 0, 3)

		for _, milliseconds := range []int64{earlier, earlier, later} {
			var out bytes.Buffer

			err := execute(t, cmdutil.ModePlain, &out, milliseconds)
			if err != nil || !line.Match(out.Bytes()) {
				// The random digits stay out of the message, so rapid can shrink.
				run.Logf("output %q, %v", out.String(), err)
				run.Fatal("no ID that the schema accepts")
			}

			ids = append(ids, out.String())
		}

		if ids[0] == ids[1] {
			run.Fatal("two IDs of one millisecond are the same")
		}

		if max(ids[0], ids[1]) >= ids[2] {
			run.Logf("%q", ids)
			run.Fatal("a later ID doesn't sort after an earlier one")
		}
	})
}

func TestFailedWrite(t *testing.T) {
	t.Parallel()

	reader, closed := io.Pipe()

	err := reader.Close()
	if err != nil {
		t.Fatal(err)
	}

	for _, format := range []string{cmdutil.ModePlain, cmdutil.ModeJSON} {
		err = execute(t, format, closed, 0)
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%s: %v", format, err)
		}
	}
}
