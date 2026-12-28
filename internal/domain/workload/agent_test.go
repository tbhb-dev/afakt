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

// Safety: only a Mac runs a named worker, and the refusal says so.
func TestCheckWorkerPlatform(t *testing.T) {
	t.Parallel()

	for platform, want := range map[string]error{
		"darwin_arm64": nil, "linux_amd64": workload.ErrWorkerPlatform,
		"windows_amd64": workload.ErrWorkerPlatform, "": workload.ErrWorkerPlatform,
	} {
		err := workload.CheckWorkerPlatform(platform)
		if !errors.Is(err, want) {
			t.Errorf("%q: got %v, want %v", platform, err, want)
		}
	}
}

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
			if !errors.Is(got, workload.ErrInvalidLaunch) ||
				!strings.HasSuffix(fmt.Sprint(got), ": "+field) {
				t.Errorf("%s %.20q: %v", field, value, got)
			}
		}
	}
}
