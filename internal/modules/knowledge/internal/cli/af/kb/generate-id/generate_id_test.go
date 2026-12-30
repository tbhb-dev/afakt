// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package generateid_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	generateid "go.tbhb.dev/afakt/internal/modules/knowledge/internal/cli/af/kb/generate-id"
	cmdutil "go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/support/testkit"
)

// execute runs the command as at this time for an agent, and writes to out.
func execute(t *testing.T, out io.Writer, milliseconds int64, args ...string) error {
	t.Helper()

	var flags *cmdutil.OutputFlags

	//nolint:exhaustruct_v5 // The command writes to Stdout alone.
	cmd := generateid.NewCmdGenerateID(factory.Factory{Stdout: out, IDBytes: idBytes},
		func() (cmdutil.OutputMode, error) {
			env := map[string]string{"AI_AGENT": "1"}

			return flags.Mode(func(name string) string { return env[name] }, false)
		},
		func() time.Time { return time.UnixMilli(milliseconds) })
	flags = cmdutil.RegisterOutputFlags(cmd)
	cmd.SetArgs(append([]string{}, args...)) // Cobra reads os.Args for nil.
	cmd.SilenceErrors, cmd.SilenceUsage = true, true

	return errors.Join(cmd.ExecuteContext(t.Context()))
}

func idBytes() [10]byte {
	var random [10]byte

	rand.Read(random[:])

	return random
}

// Each ID is one line that the knowledge base accepts. No two are the same, not
// even of one millisecond, and an ID of a later millisecond sorts later.
//
// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/modules/knowledge/internal/cli/af/kb/generate-id:generate-id_test --test_arg=-rapid.seed=SEED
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
		gaps := rapid.OneOf(rapid.Just(int64(1)), rapid.Int64Range(1, last-earlier))
		later := earlier + gaps.Draw(run, "gap")

		ids := make([]string, 0, 3)

		for _, milliseconds := range []int64{earlier, earlier, later} {
			var out bytes.Buffer

			err := execute(t, &out, milliseconds)
			if err != nil || !line.Match(out.Bytes()) {
				// The random digits stay out of the message, so rapid can shrink.
				run.Logf("output %q, %v", out.String(), err)
				run.Fatal("no ID that the schema accepts")
			}

			ids = append(ids, out.String())
		}

		if ids[0] == ids[1] || max(ids[0], ids[1]) >= ids[2] {
			run.Logf("%q", ids)
			run.Fatal("two IDs are the same, or a later one doesn't sort after an earlier one")
		}
	})
}

func TestOnlyAnOptionMakesJSON(t *testing.T) {
	t.Parallel()

	for option, want := range map[string]bool{
		"--json": true, "--format=json": true, "--json=false": false, "--plain": false,
	} {
		var out bytes.Buffer

		err := execute(t, &out, 0, option)
		if err != nil || strings.HasPrefix(out.String(), "{") != want {
			t.Errorf("%s: %q, %v", option, out.String(), err)
		}
	}
}

func TestFailedWrite(t *testing.T) {
	t.Parallel()

	reader, closed := io.Pipe()
	_ = reader.Close() // It never fails.

	for _, option := range []string{"--plain", "--json"} {
		err := execute(t, closed, 0, option)
		if !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("%s: %v", option, err)
		}
	}
}
