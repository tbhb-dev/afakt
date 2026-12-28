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

// Safety: a launch with any field outside its limit is refused, by the field's name.
func TestLaunchValidate(t *testing.T) {
	t.Parallel()

	valid := agent.Launch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: strings.Repeat("a", 4<<10), TimeLimitSeconds: agent.MinTimeLimit,
	}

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

	for _, seconds := range []int{-1, 0, 59, 60, 7200, 7201} {
		limited := valid
		limited.TimeLimitSeconds = seconds

		got := limited.Validate()
		if want := seconds >= 60 && seconds <= 7200; (got == nil) != want ||
			!want && !strings.HasSuffix(fmt.Sprint(got), ": time_limit_seconds") {
			t.Errorf("limit %d: %v", seconds, got)
		}
	}

	changed := valid

	for field, check := range map[string]struct {
		value *string // The field of changed.
		bad   []string
	}{
		"launch_id":   {&changed.LaunchID, []string{"", "01jzzzzzzzzzzzzzzzzzzzzzzz"}},
		"worker name": {&changed.Worker, []string{"", "Alpha", "1a", "a_b", strings.Repeat("a", 64)}},
		"harness":     {&changed.Harness, []string{"", "codex"}},
		"llm_profile": {&changed.LLMProfile, []string{"primary", "codex:primary"}},
		"image_digest": {
			&changed.ImageDigest,
			[]string{"sha256:beef", "sha256:" + strings.Repeat("A", 64)},
		},
		"prompt": {
			&changed.Prompt,
			[]string{"", " \n\t", "a\x00b", "\xff", strings.Repeat("a", 4<<10+1)},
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
