// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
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
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Harness: "claude",
		LLMProfile: claudeProfile, ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: strings.Repeat("a", 256<<10), TimeLimitSeconds: agents.MinTimeLimit,
	}
}

// Safety: a launch's workspace passes the check of a workload's workspace, and a refusal
// names the field and never repeats the value.
func TestLaunchWorkspace(t *testing.T) {
	t.Parallel()

	named := validLaunch()
	named.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: "https://example.test/widgets.git", Ref: "v1", Branch: "agent/fix",
		CreateBranch: true,
	}}

	err := named.Validate()
	if err != nil {
		t.Fatal(err)
	}

	secret := "hidden"

	for field, git := range map[string]*workloads.JobGit{
		"workspace.git": nil,
		"workspace.git.repository": {
			Repository: "https://someone:" + secret + "@example.test/widgets.git",
			Ref:        "", Branch: "", CreateBranch: false,
		},
		"workspace.git.ref": {
			Repository: "https://example.test/widgets.git",
			Ref:        "--" + secret, Branch: "", CreateBranch: false,
		},
	} {
		named.Workspace = &workloads.JobWorkspace{Git: git}
		got := named.Validate()

		refused, found := errors.AsType[*agents.FieldError](got)
		if !found || refused.Field != field || refused.Detail == "" ||
			strings.Contains(fmt.Sprint(got)+refused.Detail, "hidden") {
			t.Errorf("%s: %v", field, got)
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
		"launchID":   {&changed.LaunchID, []string{"", "01jzzzzzzzzzzzzzzzzzzzzzzz"}},
		"harness":    {&changed.Harness, []string{"", "gemini"}},
		"llmProfile": {&changed.LLMProfile, []string{primary, codexProfile}},
		"imageDigest": {
			&changed.ImageDigest,
			[]string{"sha256:beef", "sha256:" + strings.Repeat("A", 64)},
		},
		modelField: {&changed.Model, []string{"-p", ".a", "a b", "a\n", "é", strings.Repeat("a", 65)}},
		"effort":   {&changed.Effort, []string{"ultra", "High", "low ", "--model"}},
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
				Harness:  asked, LLMProfile: profile, TimeLimitSeconds: 60,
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

// A launch works as long as its time limit says, and has ended once it has an outcome.
func TestLaunchRecord(t *testing.T) {
	t.Parallel()

	launch := validLaunch()
	if launch.Work() != time.Minute {
		t.Errorf("work %v", launch.Work())
	}

	record := agents.LaunchRecord{
		ProjectID: "", Launch: launch, CreatedAt: time.Time{}, WorkloadID: "", InstanceID: "",
		TraceParent: "",
		Result: agents.Result{
			LaunchID: "", Worker: "", WorkloadID: "", Outcome: "", ExitCode: nil,
			Stdout: "", Stderr: "", Reason: "",
		},
	}
	if record.Ended() {
		t.Error("a new launch has ended")
	}

	record.Result.Outcome = agents.Lost
	if !record.Ended() {
		t.Error("a launch with an outcome hasn't ended")
	}
}

// An error says what's wrong, and a field's error is one of an invalid launch.
func TestErrors(t *testing.T) {
	t.Parallel()

	err := error(&agents.FieldError{Field: modelField})
	if !errors.Is(err, agents.ErrInvalidLaunch) || err.Error() != "invalid agent launch: model" {
		t.Errorf("got %v", err)
	}
}

func TestSubmitKeyValidate(t *testing.T) {
	t.Parallel()

	const bad = "invalid agent launch: "

	over := strings.Repeat("a", 256)

	for want, keys := range map[string][]agents.SubmitKey{
		noError:                 {{}, {Caller: "uid:1", Key: "k1"}},
		bad + "caller":          {{Caller: "\xff"}, {Caller: over}, {Caller: "a\x00b"}},
		bad + "Idempotency-Key": {{Key: "\xff"}, {Key: " "}, {Key: over}, {Key: "a\nb"}},
	} {
		for _, key := range keys {
			if got := fmt.Sprint(key.Validate()); got != want {
				t.Errorf("%+v: %s, want %s", key, got, want)
			}
		}
	}
}
