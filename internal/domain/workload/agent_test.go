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

	err := valid.Validate()
	if err != nil {
		t.Fatal(err)
	}

	type launch = workload.AgentLaunch

	for field, check := range map[string]struct {
		set func(*launch, string)
		bad []string
	}{
		"launch_id": {
			func(l *launch, v string) { l.LaunchID = v },
			[]string{"", "01jzzzzzzzzzzzzzzzzzzzzzzz"},
		},
		"worker name": {
			func(l *launch, v string) { l.Worker = v },
			[]string{"", "Alpha", "1a", "a_b", strings.Repeat("a", 64)},
		},
		"harness": {func(l *launch, v string) { l.Harness = v }, []string{"", "codex"}},
		"llm_profile": {
			func(l *launch, v string) { l.LLMProfile = v },
			[]string{"primary", "codex:primary"},
		},
		"image_digest": {
			func(l *launch, v string) { l.ImageDigest = v },
			[]string{"sha256:beef", "sha256:" + strings.Repeat("A", 64)},
		},
		"prompt": {
			func(l *launch, v string) { l.Prompt = v },
			[]string{"", " \n\t", "a\x00b", "-p", "\xff", strings.Repeat("a", 4<<10+1)},
		},
	} {
		for _, value := range check.bad {
			changed := valid
			check.set(&changed, value)

			got := changed.Validate()
			if !errors.Is(got, workload.ErrInvalidLaunch) ||
				!strings.HasSuffix(fmt.Sprint(got), ": "+field) {
				t.Errorf("%s %.20q: %v", field, value, got)
			}
		}
	}
}
