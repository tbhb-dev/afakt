// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

func validLaunch() agent.Launch {
	return agent.Launch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: strings.Repeat("a", 256<<10), TimeLimitSeconds: agent.MinTimeLimit,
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

	// Ordinary prompts such as Markdown lists may start with a hyphen.
	for _, prompt := range []string{"-p", "- first item"} {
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
	if !errors.Is(err, agent.ErrPromptTooLarge) {
		t.Errorf("a prompt over the limit: %v", err)
	}

	for field, check := range map[string]struct {
		value *string // The field of changed.
		bad   []string
	}{
		"launch_id":   {&changed.LaunchID, []string{"", "01jzzzzzzzzzzzzzzzzzzzzzzz"}},
		"worker name": {&changed.Worker, []string{"", "Alpha", "1a", "a_b", strings.Repeat("a", 64)}},
		"harness":     {&changed.Harness, []string{"", "agy"}},
		"llm_profile": {&changed.LLMProfile, []string{"primary", "codex:primary"}},
		"image_digest": {
			&changed.ImageDigest,
			[]string{"sha256:beef", "sha256:" + strings.Repeat("A", 64)},
		},
		"repository_commit": {
			&changed.RepositoryCommit,
			[]string{"main", "--output=FILE", strings.Repeat("A", 40), strings.Repeat("a", 41)},
		},
		"prompt": {
			&changed.Prompt,
			[]string{"", " \n\t", "a\x00b", "\xff"},
		},
	} {
		for _, value := range check.bad {
			changed = valid
			*check.value = value

			got := changed.Validate()
			if !errors.Is(got, agent.ErrInvalidLaunch) ||
				!strings.HasSuffix(fmt.Sprint(got), ": "+field) {
				t.Errorf("%s %.20q: %v", field, value, got)
			}
		}
	}
}

// Safety: a launch is valid only with a time limit from 60 to 7200 seconds.
func TestLaunchTimeLimit(t *testing.T) {
	t.Parallel()

	launch := agent.Launch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: "a", TimeLimitSeconds: 0,
	}

	for seconds, valid := range map[int]bool{
		-1: false, 0: false, 59: false, 60: true, 7200: true, 7201: false,
	} {
		launch.TimeLimitSeconds = seconds

		got := launch.Validate()
		if (got == nil) != valid ||
			!valid && !strings.HasSuffix(fmt.Sprint(got), ": time_limit_seconds") {
			t.Errorf("limit %d: %v", seconds, got)
		}
	}
}

// Safety: each harness takes a profile of its own provider alone.
func TestLaunchValidateProvider(t *testing.T) {
	t.Parallel()

	for profile, harness := range map[string]string{
		"claude-code:primary": agent.Claude, "codex:primary": agent.Codex,
	} {
		for _, asked := range []string{agent.Claude, agent.Codex} {
			err := agent.Launch{
				LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz",
				Worker:   "alpha", Harness: asked, LLMProfile: profile,
				ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "go",
				TimeLimitSeconds: 60,
			}.Validate()

			got, want := fmt.Sprint(err), "<nil>"
			if asked != harness {
				want = "invalid agent launch: llm_profile"
			}

			if got != want {
				t.Errorf("%s with %s: %s, want %s", asked, profile, got, want)
			}
		}
	}
}
