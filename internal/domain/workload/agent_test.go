// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Safety: a launch with any field outside its limit is refused, by the field's name.
func TestAgentLaunchValidate(t *testing.T) {
	t.Parallel()

	valid := workload.AgentLaunch{
		LaunchID: "agent_launch_01jzzzzzzzzzzzzzzzzzzzzzzz", Worker: "alpha", Harness: "claude",
		LLMProfile: "claude-code:primary", ImageDigest: "sha256:" + strings.Repeat("a", 64),
		Prompt: strings.Repeat("a", 4<<10),
	}

	if !workload.ValidWorkerName("alpha") || workload.ValidWorkerName("Bad") {
		t.Fatal("ValidWorkerName mismatch")
	}

	err := valid.Validate()
	if err != nil {
		t.Fatal(err)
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
			[]string{"", " \n\t", "a\x00b", "-p", "\xff", strings.Repeat("a", 4<<10+1)},
		},
	} {
		for _, value := range check.bad {
			changed = valid
			*check.value = value

			got := changed.Validate()
			if !errors.Is(got, workload.ErrInvalidLaunch) ||
				!strings.HasSuffix(fmt.Sprint(got), ": "+field) {
				t.Errorf("%s %.20q: %v", field, value, got)
			}
		}
	}
}
