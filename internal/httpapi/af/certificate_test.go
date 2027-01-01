// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package af_test

import (
	"testing"
	"time"
)

// A logout ends the caller's own sign-in, and no other one. Its certificate is
// refused from then on, also on the connection that was open.
func TestLogoutEndsItsOwnSignIn(t *testing.T) {
	t.Parallel()

	server := listen(t)
	first, other := server.signIn(idA), server.signIn(idB)

	shown := server.expect(first, whoami, signedInAnswer)
	text, _ := shown["expiresAt"].(string)
	until, err := time.Parse(time.RFC3339, text)

	if err != nil || until.Before(time.Now()) || shown["id"] != idA ||
		shown["computer"] != computer {
		t.Errorf("whoami = %v, %v", shown, err)
	}

	server.expect(first, session, signedOut)
	server.expect(first, whoami, notSignedIn)
	server.expect(first, session, notSignedIn)
	server.expect(other, whoami, signedInAnswer)
}

// A certificate of an earlier key is refused also on the connection that it had.
func TestReplacedKeyOnOpenConnection(t *testing.T) {
	t.Parallel()

	server := listen(t)
	earlier := server.signIn(idA)
	server.expect(earlier, whoami, signedInAnswer)
	later := server.signIn(idA)

	server.expect(earlier, whoami, notSignedIn)
	server.expect(earlier, session, notSignedIn)
	server.expect(later, whoami, signedInAnswer)
}

// A logout that the database fails is no logout, and asks for no new sign-in.
func TestLogoutFailure(t *testing.T) {
	t.Parallel()

	server := listen(t)
	client := server.signIn(idA)
	server.database = errBroken

	server.expect(client, session, noDatabase)
	server.expect(client, whoami, noDatabase)

	server.database = nil

	server.expect(client, whoami, signedInAnswer)
}
