// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package githubtoken_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/secrets/internal/adapters/githubtoken"
)

const madeUp = "MADEUPmadeup0123"

func TestCompleteKeepsATokenWithoutTheSpaceAroundIt(t *testing.T) {
	t.Parallel()

	for given, want := range map[string]string{
		"ghp_" + madeUp:                   "ghp_" + madeUp,
		"github_pat_" + madeUp:            "github_pat_" + madeUp,
		"  ghp_" + madeUp + "\n":          "ghp_" + madeUp,
		"\tgithub_pat_" + madeUp + "\r\n": "github_pat_" + madeUp,
	} {
		data := secrets.TextData("token", given)

		result, err := githubtoken.New().Complete(data)
		if err != nil || result.Data.Text("token") != want {
			t.Errorf("%q: %q, %v", given, result.Data.Text("token"), err)
		}

		if !result.Expires.IsZero() {
			t.Errorf("%q: it ends at %s, and nobody said so", given, result.Expires)
		}
	}
}

func TestRefusals(t *testing.T) {
	t.Parallel()

	for name, given := range map[string]string{
		"nothing":                  "",
		"only space":               " \n ",
		"two lines":                "ghp_" + madeUp + "\nghp_" + madeUp,
		"a carriage return inside": "ghp_" + madeUp + "\r" + madeUp,
		"no prefix":                madeUp,
		"a classic prefix alone":   "ghp_",
		"the other prefix alone":   "github_pat_",
		"a token of an app":        "ghs_" + madeUp,
		"an OAuth token":           "gho_" + madeUp,
		"a prefix in the middle":   madeUp + "ghp_" + madeUp,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			provider, data := githubtoken.New(), secrets.TextData("token", given)

			_, completeErr := provider.Complete(data)
			_, checkErr := provider.Check(t.Context(), "", data)

			for _, err := range []error{completeErr, checkErr} {
				failure, known := errors.AsType[*secrets.Error](err)
				if !known || failure.Code != secrets.ValueInvalid {
					t.Fatalf("got %v", err)
				}

				if strings.Contains(err.Error(), madeUp) {
					t.Errorf("the refusal has the value: %v", err)
				}
			}
		})
	}
}

// Safety: each placeholder is a new text in the exact form of a classic token,
// without a marker of afakt's own.
func TestPlaceholderHasTheFormOfAToken(t *testing.T) {
	t.Parallel()

	form := regexp.MustCompile(`^ghp_[A-Za-z0-9]{36}$`)
	provider := githubtoken.New()
	first, second := provider.Placeholder(), provider.Placeholder()

	if !form.MatchString(first) || !form.MatchString(second) || first == second {
		t.Errorf("the placeholders %q and %q aren't two new texts of the form", first, second)
	}
}

func TestCheckTakesAToken(t *testing.T) {
	t.Parallel()

	data := secrets.TextData("token", "github_pat_"+madeUp)

	account, err := githubtoken.New().Check(t.Context(), "", data)
	if err != nil || account.Name != "" || !account.Expires.IsZero() {
		t.Errorf("Check() = %+v, %v", account, err)
	}
}
