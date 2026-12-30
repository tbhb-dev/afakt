// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
)

const (
	claudeProfile = "claude-code:primary"
	codexProfile  = "codex:primary"
	agyProfile    = "agy:primary"
	noError       = "<nil>"
	refusedList   = "invalid agent launch: harnessSettings.allowedCommands"
)

// validLaunch returns a launch that has the longest prompt.
func validLaunch() agents.Launch {
	return agents.Launch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: claudeProfile, ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: strings.Repeat("a", 256<<10), TimeLimitSeconds: agents.MinTimeLimit,
	}
}

// A launch can name a commit by its whole ID, in either format.
func TestLaunchCommit(t *testing.T) {
	t.Parallel()

	for _, digits := range []int{40, 64} {
		named := validLaunch()
		named.RepositoryCommit = strings.Repeat("a", digits)

		err := named.Validate()
		if err != nil {
			t.Errorf("a commit with %d digits: %v", digits, err)
		}
	}
}

// Safety: a launch with any field outside its limit is refused, by the field's name.
func TestLaunchValidate(t *testing.T) {
	t.Parallel()

	valid := validLaunch()

	for _, prompt := range []string{"-p", "- first item"} { // A Markdown list starts with a hyphen.
		dashed := valid
		dashed.Prompt = prompt

		err := dashed.Validate()
		if err != nil {
			t.Fatalf("dashed prompt %q refused: %v", prompt, err)
		}
	}

	err := valid.Validate()
	if err != nil {
		t.Fatal(err)
	}

	changed := valid
	changed.Prompt = strings.Repeat("é", 128<<10) + "a" // The limit counts bytes.

	err = changed.Validate()
	if !errors.Is(err, agents.ErrPromptTooLarge) {
		t.Errorf("a prompt over the limit: %v", err)
	}

	for field, check := range map[string]struct {
		value *string // The field of changed.
		bad   []string
	}{
		"launchID":    {&changed.LaunchID, []string{"", "01jzzzzzzzzzzzzzzzzzzzzzzz"}},
		"worker name": {&changed.Worker, []string{"", "Alpha", "1a", "a_b", strings.Repeat("a", 64)}},
		"harness":     {&changed.Harness, []string{"", "gemini"}},
		"llmProfile":  {&changed.LLMProfile, []string{primary, codexProfile}},
		"imageDigest": {
			&changed.ImageDigest,
			[]string{"sha256:beef", "sha256:" + strings.Repeat("A", 64)},
		},
		"repositoryCommit": {
			&changed.RepositoryCommit,
			[]string{"main", "--output=FILE", strings.Repeat("A", 40), strings.Repeat("a", 41)},
		},
		"model":  {&changed.Model, []string{"-p", ".a", "a b", "a\n", "é", strings.Repeat("a", 65)}},
		"effort": {&changed.Effort, []string{"ultra", "High", "low ", "--model"}},
		"prompt": {
			&changed.Prompt,
			[]string{"", " \n\t", "a\x00b", "\xff"},
		},
	} {
		for _, value := range check.bad {
			changed = valid
			*check.value = value

			got := changed.Validate()
			if !errors.Is(got, agents.ErrInvalidLaunch) ||
				!strings.HasSuffix(fmt.Sprint(got), ": "+field) {
				t.Errorf("%s %.20q: %v", field, value, got)
			}
		}
	}
}

// A launch can name a model and an effort, or leave either to the harness.
func TestLaunchModel(t *testing.T) {
	t.Parallel()

	for _, model := range []string{
		"", "a", "opus[1m]", "us.anthropic/claude:v1_0", strings.Repeat("a", 64),
	} {
		for _, effort := range []string{"", "low", "medium", "high", "xhigh", "max"} {
			named := validLaunch()
			named.Model, named.Effort = model, effort

			err := named.Validate()
			if err != nil {
				t.Errorf("%q with %q: %v", model, effort, err)
			}
		}
	}
}

// Safety: a decoded launch knows every field that an encoded one has.
func TestLaunchFields(t *testing.T) {
	t.Parallel()

	names := 0

	for field := range reflect.TypeFor[agents.Launch]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		if name == "" {
			continue
		}

		var decoded agents.Launch

		err := json.Unmarshal([]byte(`{"`+name+`":null}`), &decoded)
		if got := fmt.Sprint(decoded.Validate()); err != nil || strings.Contains(got, "unknown") {
			t.Errorf("%s: %v, %s", name, err, got)
		}

		names++
	}

	if names < 11 {
		t.Fatalf("found %d fields", names)
	}
}

// Safety: whatever a launch's unknown fields are called, and whatever else is bad in it,
// Validate names the first one, the same each time, in a short line of printable ASCII.
func TestLaunchUnknownField(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		long := rapid.Map(rapid.IntRange(1, 1<<16), func(n int) string {
			return strings.Repeat("é\x00", n)
		})
		odd := rapid.SampledFrom(
			[]string{"", "Allowed_Commands", "Command", "Model", "a\x1b[2J", "a\nb"},
		)
		other := rapid.Map(rapid.String(), func(name string) string { return "?" + name })
		names := rapid.SliceOfN(rapid.OneOf(odd, long, other), 1, 4).Draw(trial, "names")

		var stored strings.Builder

		depth := rapid.SampledFrom([][2]string{
			{"", ""},
			{`,"harnessSettings":{"allowedCommands":[]`, "}"},
			{`,"harnessSettings":{"allowedCommands":[{"command":"cat"`, "}]}"},
		}).Draw(trial, "depth")
		stored.WriteString(`{"worker":"Not valid"` + depth[0])

		for _, name := range names {
			quoted, err := jsontext.AppendQuote(nil, name)
			if err != nil {
				trial.Skip(err)
			}

			stored.WriteString("," + string(quoted) + `:{"model":[1]}`)
		}

		stored.WriteString(depth[1] + "}")

		var said [2]string

		for read := range said {
			var launch agents.Launch

			err := json.Unmarshal([]byte(stored.String()), &launch)
			invalid := launch.Validate()

			refused := errors.Is(invalid, agents.ErrInvalidLaunch)
			if err != nil || !refused || launch.Worker != "Not valid" {
				trial.Fatalf("decoded %+v: %v, %v", launch, err, invalid)
			}

			said[read] = invalid.Error()
		}

		first := names[0][:min(len(names[0]), 64)]
		want := "invalid agent launch: unknown field " + strconv.QuoteToASCII(first)

		if said != [2]string{want, want} || len(want) > 500 {
			trial.Fatalf("said %q, want %q", said, want)
		}
	})
}

// A stored list has the same rules as the text that the hook gets.
func TestLaunchCommandList(t *testing.T) {
	t.Parallel()

	launch := validLaunch()
	if launch.CommandList() != "" {
		t.Fatal("an absent list got a value")
	}

	for command, want := range map[string]string{"pwd": noError, "cat  a": refusedList, "\xff": refusedList} {
		launch.HarnessSettings.AllowedCommands = []agents.AllowedCommand{
			{Command: command, RefusedOptions: nil},
		}

		if got := fmt.Sprint(launch.Validate()); got != want {
			t.Errorf("%q: %s, want %s", command, got, want)
		}
	}
}

// Other JSON than an object is no launch.
func TestLaunchDecode(t *testing.T) {
	t.Parallel()

	var launch agents.Launch

	err := json.Unmarshal([]byte("[]"), &launch)
	if err == nil {
		t.Error("a list became a launch")
	}
}

// Safety: a launch is valid only with a time limit from 60 to 7200 seconds.
func TestLaunchTimeLimit(t *testing.T) {
	t.Parallel()

	launch := validLaunch()

	for seconds, valid := range map[int]bool{
		-1: false, 0: false, 59: false, 60: true, 7200: true, 7201: false,
	} {
		launch.TimeLimitSeconds = seconds

		got := launch.Validate()
		if (got == nil) != valid ||
			!valid && !strings.HasSuffix(fmt.Sprint(got), ": timeLimitSeconds") {
			t.Errorf("limit %d: %v", seconds, got)
		}
	}
}

// Safety: each harness takes a profile of its own provider alone.
func TestLaunchValidateProvider(t *testing.T) {
	t.Parallel()

	for profile, harness := range map[string]string{
		claudeProfile: agents.Claude, codexProfile: agents.Codex, agyProfile: agents.Agy,
	} {
		for _, asked := range []string{agents.Claude, agents.Codex, agents.Agy} {
			err := agents.Launch{
				LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz",
				Worker:   "alpha", Harness: asked, LLMProfile: profile, TimeLimitSeconds: 60,
				ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "go",
			}.Validate()

			got, want := fmt.Sprint(err), noError
			if asked != harness {
				want = "invalid agent launch: llmProfile"
			}

			if got != want {
				t.Errorf("%s with %s: %s, want %s", asked, profile, got, want)
			}
		}
	}
}

// Safety: agy gets no prompt that it would cut, and no list that nothing would enforce.
func TestLaunchAgy(t *testing.T) {
	t.Parallel()

	cat := []agents.AllowedCommand{{Command: oneWord, RefusedOptions: nil}}

	for _, test := range []struct {
		harness, profile string
		bytes            int
		list             []agents.AllowedCommand
		want             string
	}{
		{agents.Agy, agyProfile, 184 << 10, nil, noError},
		{agents.Agy, agyProfile, 184<<10 + 1, nil, "the prompt is over 256 KiB, or 184 KiB for agy"},
		{agents.Codex, codexProfile, 256 << 10, nil, noError},
		{agents.Agy, agyProfile, 1, []agents.AllowedCommand{}, refusedList},
		{agents.Agy, agyProfile, 1, cat, refusedList},
	} {
		launch := validLaunch()
		launch.Harness, launch.LLMProfile = test.harness, test.profile
		launch.Prompt = strings.Repeat("a", test.bytes)
		launch.HarnessSettings.AllowedCommands = test.list

		if got := fmt.Sprint(launch.Validate()); got != test.want {
			t.Errorf("%s with %d bytes and %v: %s", test.harness, test.bytes, test.list, got)
		}
	}
}
