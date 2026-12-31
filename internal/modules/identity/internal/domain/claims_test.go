// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

const trustDomain = "prod.example.com"

func TestIDs(t *testing.T) {
	t.Parallel()

	worker, workerErr := domain.WorkerID(trustDomain, "w_1")
	workload, workloadErr := domain.WorkloadID(trustDomain, "W-2.x")

	err := errors.Join(workerErr, workloadErr)
	if err != nil {
		t.Fatal(err)
	}

	root, rootErr := domain.TrustDomainID(trustDomain)
	server, serverErr := domain.ServerID(trustDomain)

	err = errors.Join(rootErr, serverErr)
	if err != nil {
		t.Fatal(err)
	}

	base := "spiffe://" + trustDomain

	for want, got := range map[string]*url.URL{
		base:                     root,
		base + "/server":         server,
		base + "/worker/w_1":     worker,
		base + "/workload/W-2.x": workload,
	} {
		if fmt.Sprint(got) != want {
			t.Errorf("got %s, want %s", got, want)
		}
	}

	for _, id := range []string{"w/1", "", ".", "..", strings.Repeat("w", 129)} {
		_, err = domain.WorkerID(trustDomain, id)
		if !errors.Is(err, identity.ErrInvalid) {
			t.Errorf("ID %q: %v", id, err)
		}
	}

	const badDomain = "spiffe://prod.example.com"

	_, rootErr = domain.TrustDomainID(badDomain)
	_, serverErr = domain.ServerID(badDomain)
	_, workerErr = domain.WorkerID(badDomain, "w")
	_, joinErr := domain.JoinClaims(badDomain, "t", "jti", time.Unix(1, 0))

	for _, err := range []error{rootErr, serverErr, workerErr, joinErr} {
		if !errors.Is(err, identity.ErrInvalid) {
			t.Error("a trust domain with a scheme:", err)
		}
	}
}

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

	join, err := domain.JoinClaims(trustDomain, "t1", "jti", time.Unix(1000, 0))
	names := slices.Sorted(maps.Keys(join.Set))

	if err != nil || join.Expires.Unix() != 1300 ||
		!slices.Equal(names, []string{"aud", "exp", "iat", "jti", "sub"}) {
		t.Errorf("JoinClaims() = %+v, %v", join, err)
	}

	_, err = domain.JoinClaims(trustDomain, "", "jti", time.Unix(1000, 0))
	if !errors.Is(err, identity.ErrInvalid) {
		t.Error("a join token without an ID:", err)
	}
}

// wanted is a workload's token with these fields.
func wanted(
	workload string, instance uint64, audience identity.Audience, vouched int64,
) identity.WorkloadToken {
	var token identity.WorkloadToken

	token.WorkloadID, token.Instance, token.Audience = workload, instance, audience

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
		"workload API": {wanted("a", 1, identity.AudienceWorkloadAPI, 900), 1900, 7},
		"API":          {wanted("a", 1, identity.AudienceAPI, 0), 1300, 6},
		"models":       {wanted("a", 1, identity.AudienceModels, 0), 1300, 6},
	} {
		got, err := domain.WorkloadClaims(trustDomain, one.token, "jti", now)
		if err != nil || got.Expires.Unix() != one.expires || len(got.Set) != one.claims {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}

	for name, refused := range map[string]identity.WorkloadToken{
		"no audience":    wanted("a", 1, "", 0),
		"no instance":    wanted("a", 0, identity.AudienceAPI, 0),
		"nobody vouched": wanted("a", 1, identity.AudienceWorkloadAPI, 0),
		"vouched":        wanted("a", 1, identity.AudienceAPI, 900),
		"no workload":    wanted("", 1, identity.AudienceAPI, 0),
	} {
		_, err := domain.WorkloadClaims(trustDomain, refused, "jti", now)
		if !errors.Is(err, identity.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
