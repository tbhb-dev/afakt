// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverv1_test

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	serverv1 "go.tbhb.dev/afakt/api/server/v1"
)

func TestValues(t *testing.T) {
	t.Parallel()

	for word, value := range map[string]string{
		"": "", "true": "True", "timed-out": "TimedOut", "id-prefix-mismatch": "IDPrefixMismatch",
		"llm-gateway": "LLMGateway", "vm-api": "VMAPI", "sha256-sum": "Sha256Sum",
	} {
		if got := serverv1.Value(word); got != value {
			t.Errorf("Value(%q) = %q, want %q", word, got, value)
		}
	}

	// "vm-api" can't come back, because nothing says where one initialism ends.
	for value, word := range map[string]string{
		"": "", "True": "true", "IDPrefixMismatch": "id-prefix-mismatch",
		"LLMGateway": "llm-gateway", "Sha256Sum": "sha256-sum", "OOMKilled": "oom-killed",
	} {
		got, err := serverv1.Word(value)
		if err != nil || got != word {
			t.Errorf("Word(%q) = %q, %v, want %q", value, got, err, word)
		}
	}
}

func TestWordRefuses(t *testing.T) {
	t.Parallel()

	for _, old := range []string{"timed-out", "running", "Timed_Out", "Timed Out", "\x1b[2J", "1"} {
		word, err := serverv1.Word(old)
		if word != "" || err == nil || !errors.Is(err, serverv1.ErrValue) ||
			!strings.Contains(err.Error(), strings.Trim(old, "\x1b")) {
			t.Errorf("Word(%q) = %q, %v, want an error with the value", old, word, err)
		}
	}
}

// words returns every word of one to three of these parts, without two initialisms in a row.
func words() []string {
	parts := []string{"ab", "cde", "x1", "api", "id", "llm", "vm"}
	initialism := func(part string) bool { return slices.Contains(parts[3:], part) }
	all, last := make([]string, 0, len(parts)*len(parts)*len(parts)), []string{""}

	for range 3 {
		var longer []string

		for _, word := range last {
			for _, part := range parts {
				end := word[strings.LastIndex(word, "-")+1:]
				if word == "" {
					longer = append(longer, part)
				} else if !initialism(end) || !initialism(part) {
					longer = append(longer, word+"-"+part)
				}
			}
		}

		all, last = append(all, longer...), longer
	}

	return all
}

// Each such word survives the way to the API and back.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	for _, word := range words() {
		back, err := serverv1.Word(serverv1.Value(word))
		if err != nil || back != word {
			t.Errorf("%q came back as %q, %v", word, back, err)
		}
	}
}

// A worker's value becomes a word that the database takes: small letters and single
// hyphens between them. It tries every value of up to seven of these letters.
func TestWordFitsTheDatabase(t *testing.T) {
	t.Parallel()

	stored := regexp.MustCompile(`^[a-z]+(-[a-z]+)*$`)
	values := []string{"A", "B"}

	for i := 0; i < len(values); i++ {
		value := values[i]

		word, err := serverv1.Word(value)
		if err != nil || !stored.MatchString(word) {
			t.Fatalf("Word(%q) = %q, %v", value, word, err)
		}

		if len(value) < 7 {
			values = append(values, value+"A", value+"B", value+"a", value+"b")
		}
	}
}
