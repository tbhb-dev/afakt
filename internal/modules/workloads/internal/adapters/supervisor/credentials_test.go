// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor //nolint:testpackage // The fuzz target tests the private decoder.

import "testing"

func FuzzCredentialAnswer(f *testing.F) {
	f.Add([]byte(`{"credentials":[]}`))
	f.Add([]byte(`{"credentials":[{"name":"github","kind":"github-token","token":"a"}]}`))
	f.Add([]byte(`{"credentials":[{"name":"github","kind":"github-token","token":""}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := takeCredentials(data)
		if err != nil {
			if len(got) != 0 || leaks([]byte(err.Error())) {
				t.Fatal("a refused credentials answer exposed a token")
			}

			return
		}

		if len(got) > 32 {
			t.Fatal("the client accepted too many credentials")
		}

		for _, cred := range got {
			token := cred.Token.Reveal()
			if cred.Name == "" || token == "" {
				t.Fatal("the client accepted an incomplete credentials answer")
			}
		}
	})
}
