// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"net/http"
	"os"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
	llmprofiles "go.tbhb.dev/afakt/internal/modules/models/internal/app"
)

const (
	agyHost         = "daily-cloudcode-pa.googleapis.com"
	agyUserInfoHost = "www.googleapis.com"
	agyUserInfoPath = "/oauth2/v2/userinfo"
)

// hostOf returns the fixed host for the request. For agy, only the exact raw path
// /oauth2/v2/userinfo (before any decoding or cleaning) goes to www.googleapis.com.
func hostOf(provider llmprofile.Provider, target string) string {
	if provider == llmprofile.Agy {
		if path, _, _ := strings.Cut(target, "?"); path == agyUserInfoPath {
			return agyUserInfoHost
		}
	}

	return providerHosts[provider]
}

// agyCredential reads the access token and expiry from agy's sign-in file.
// Every failure returns secret-needs-rotation without quoting the value.
func agyCredential(profile llmprofile.Ref, value string) (Credential, error) {
	signIn, err := secret.ParseAgySignIn([]byte(value))
	if err != nil {
		return Credential{}, unresolved(profile, secrets.ErrUnusable)
	}

	return Credential{Token: signIn.AccessToken, AccountID: "", ExpiresAt: signIn.Expiry}, nil
}

// checkExpiry refuses an access token at or after its expiry time.
func checkExpiry(profile llmprofile.Ref, expiresAt time.Time) *RefusalError {
	if expiresAt.IsZero() || time.Now().Before(expiresAt) {
		return nil
	}

	return signInNotRenewed(profile)
}

func signInNotRenewed(profile llmprofile.Ref) *RefusalError {
	return finalRefusal(http.StatusForbidden, "sign-in-not-renewed",
		"LLM profile "+profile.String()+": afakt couldn't renew its sign-in. "+
			"Check the server log, secret store, network, and "+string(profile.Provider)+". "+
			"If renewal still fails, sign in again and update the profile")
}

// renew renews a sign-in that's about to end, and returns what the profile then names.
// Only the sign-ins of agy and Codex have an end.
func (g *Gateway) renew(
	ctx context.Context, out *callerWriter, resolved llmprofiles.Resolved,
) (llmprofiles.Resolved, error) {
	ref, started := out.binding.Profile, time.Now()

	cred, err := credentialOf(ref, string(resolved.Value()))
	if err != nil || cred.ExpiresAt.IsZero() || !secret.Due(cred.ExpiresAt, started) {
		return resolved, nil // Credential parsing reports an unreadable sign-in.
	}

	defer func() { out.renewalTime = time.Since(started) }()

	selection, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	err = g.renewer(selection, resolved.SecretID, resolved.SecretVersion)
	if err != nil {
		return resolved, nil // The original token must still pass the expiry check.
	}

	next, err := g.profiles.Resolve(selection, g.projectID, ref)
	if selection.Err() != nil {
		return next, signInNotRenewed(ref)
	}

	if err != nil {
		return next, unresolved(ref, err)
	}

	return next, nil
}

func checkDispatch(profile llmprofile.Ref, expiresAt time.Time, left time.Duration) *RefusalError {
	if left <= 0 {
		return refused(os.ErrDeadlineExceeded)
	}

	return checkExpiry(profile, expiresAt)
}
