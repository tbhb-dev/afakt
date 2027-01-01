// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestDefaultTrustDomain(t *testing.T) {
	t.Parallel()

	suffix := typeid.Suffix(time.Unix(1, 0), [10]byte{1})

	name, err := domain.DefaultTrustDomain("deployment_" + suffix)
	if err != nil || name != suffix+".afakt.internal" {
		t.Errorf("DefaultTrustDomain() = %q, %v", name, err)
	}

	_, err = domain.DefaultTrustDomain("")
	if !errors.Is(err, typeid.ErrID) {
		t.Error("a deployment without an ID:", err)
	}
}

func TestJoinClaims(t *testing.T) {
	t.Parallel()

	join := domain.JoinClaims("sub", "aud", "jti", time.Unix(1000, 0))
	names := slices.Sorted(maps.Keys(join.Set))

	if join.Expires.Unix() != 1300 ||
		!slices.Equal(names, []string{"aud", "exp", "iat", "jti", "sub"}) {
		t.Errorf("JoinClaims() = %+v", join)
	}

	afToken := domain.AFTokenClaims("sub", "aud", "jti", time.Unix(1000, 0))
	afNames := slices.Sorted(maps.Keys(afToken.Set))

	if afToken.Expires.Unix() != 1300 ||
		!slices.Equal(afNames, []string{"aud", "exp", "iat", "jti", "sub"}) {
		t.Errorf("AFTokenClaims() = %+v", afToken)
	}
}

// wanted is a workload's token with these fields.
func wanted(instance uint64, audience identity.Audience, vouched int64) identity.WorkloadToken {
	var token identity.WorkloadToken

	token.WorkloadID, token.Instance, token.Audience = "a", instance, audience

	if vouched != 0 {
		token.VouchedAt = time.Unix(vouched, 0)
	}

	return token
}

func TestWorkloadClaims(t *testing.T) {
	t.Parallel()

	now := time.Unix(1000, 0)

	for name, one := range map[string]struct {
		token   identity.WorkloadToken
		expires int64
		claims  int
	}{
		"workload API": {
			wanted(1, identity.AudienceWorkloadAPI, 900),
			now.Add(identity.WorkloadAPITokenLifetime).Unix(), 7,
		},
		"API":    {wanted(1, identity.AudienceAPI, 0), 1300, 6},
		"models": {wanted(1, identity.AudienceModels, 0), 1300, 6},
	} {
		got, err := domain.WorkloadClaims("sub", "aud", one.token, "jti", now)
		if err != nil || got.Expires.Unix() != one.expires || len(got.Set) != one.claims {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}

	for name, refused := range map[string]identity.WorkloadToken{
		"no audience":    wanted(1, "", 0),
		"the join's":     wanted(1, "worker-api", 0),
		"the af API's":   wanted(1, "af-api", 0),
		"no instance":    wanted(0, identity.AudienceAPI, 0),
		"nobody vouched": wanted(1, identity.AudienceWorkloadAPI, 0),
		"vouched":        wanted(1, identity.AudienceAPI, 900),
	} {
		_, err := domain.WorkloadClaims("sub", "aud", refused, "jti", now)
		if !errors.Is(err, identity.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
