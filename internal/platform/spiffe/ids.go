// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package spiffe has the IDs of afakt's identities, and every check of a certificate,
// a token, and a worker's signed statement (RFC 0023). It's the only importer of
// go-spiffe. Nothing here issues an identity or looks up a record.
package spiffe

import (
	"errors"
	"net/url"
	"strings"

	"github.com/spiffe/go-spiffe/v2/spiffeid"
)

// ErrID is the error for a name that isn't a trust domain or one of afakt's IDs.
var ErrID = errors.New("invalid SPIFFE ID")

// TrustDomain is the name that every ID of one deployment has.
type TrustDomain struct{ domain spiffeid.TrustDomain }

// ParseTrustDomain reads a name such as prod.example.com.
func ParseTrustDomain(name string) (TrustDomain, error) {
	domain, err := spiffeid.TrustDomainFromString(name)
	// The library also takes a whole ID, and returns its trust domain.
	if err != nil || domain.Name() != name {
		return TrustDomain{}, ErrID
	}

	return TrustDomain{domain: domain}, nil
}

// String returns the name, or "" for the zero value.
func (d TrustDomain) String() string { return d.domain.Name() }

// URL returns the ID of the trust domain itself, as the authority's certificate has
// it. It's empty for the zero value.
func (d TrustDomain) URL() *url.URL { return d.domain.ID().URL() }

func (d TrustDomain) zero() bool { return d.domain.IsZero() }

// Kind says what an ID names.
type Kind int

// The kinds of ID. An audience is a name below /service/, which no certificate and no
// token has as its subject.
const (
	KindServer Kind = iota + 1
	KindWorker
	KindWorkload
	KindWorkerToken
	KindAF
	KindAFToken
	KindAudience
)

// Service is one of the services of the server that takes a token.
type Service string

// The five audiences below /service/.
const (
	ServiceWorkerAPI   Service = "worker-api"
	ServiceWorkloadAPI Service = "workload-api"
	ServiceLLM         Service = "llm"
	ServiceAPI         Service = "api"
	ServiceAFAPI       Service = "af-api"
)

const (
	serverPath        = "/server"
	workerPrefix      = "worker"
	workloadPrefix    = "workload"
	workerTokenPrefix = "worker-token"
	afPrefix          = "af"
	afTokenPrefix     = "af-token"
	servicePrefix     = "service"
)

// ID is a SPIFFE ID of one of afakt's kinds. The zero value names nobody.
type ID struct {
	domain TrustDomain
	kind   Kind
	part   string
}

// ServerID returns the server's ID, which is zero in the zero trust domain.
func ServerID(domain TrustDomain) ID {
	var nobody ID

	if domain.zero() {
		return nobody
	}

	return ID{domain: domain, kind: KindServer, part: ""}
}

// WorkerID returns the ID of the worker with this ID in the server.
func WorkerID(domain TrustDomain, id string) (ID, error) {
	return newID(domain, KindWorker, id)
}

// WorkloadID returns the ID of the workload with this ID in the server.
func WorkloadID(domain TrustDomain, id string) (ID, error) {
	return newID(domain, KindWorkload, id)
}

// WorkerTokenID returns the subject of the join token with this ID in the server.
func WorkerTokenID(domain TrustDomain, id string) (ID, error) {
	return newID(domain, KindWorkerToken, id)
}

// AFID returns the ID of the af sign-in with this ID in the server.
func AFID(domain TrustDomain, id string) (ID, error) {
	return newID(domain, KindAF, id)
}

// AFTokenID returns the subject of the af sign-in token with this ID in the server.
func AFTokenID(domain TrustDomain, id string) (ID, error) {
	return newID(domain, KindAFToken, id)
}

// Audience returns the audience of a token for this service.
func Audience(domain TrustDomain, service Service) (ID, error) {
	switch service {
	case ServiceWorkerAPI, ServiceWorkloadAPI, ServiceLLM, ServiceAPI, ServiceAFAPI:
		return newID(domain, KindAudience, string(service))
	default:
		return ID{}, ErrID
	}
}

// ParseID reads an ID of one of afakt's kinds. It has exactly the path of that kind.
// The caller checks the kind and the trust domain.
func ParseID(value string) (ID, error) {
	parsed, err := spiffeid.FromString(value)
	if err != nil {
		return ID{}, ErrID
	}

	domain := TrustDomain{domain: parsed.TrustDomain()}
	if parsed.Path() == serverPath {
		return ServerID(domain), nil
	}

	prefix, part, _ := strings.Cut(strings.TrimPrefix(parsed.Path(), "/"), "/")
	switch prefix {
	case workerPrefix:
		return WorkerID(domain, part)
	case workloadPrefix:
		return WorkloadID(domain, part)
	case workerTokenPrefix:
		return WorkerTokenID(domain, part)
	case afPrefix:
		return AFID(domain, part)
	case afTokenPrefix:
		return AFTokenID(domain, part)
	case servicePrefix:
		return Audience(domain, Service(part))
	default:
		return ID{}, ErrID
	}
}

// WorkerPath returns the path of a worker's ID after the trust domain, worker/ID, for
// a record that has no trust domain. It doesn't check the ID.
func WorkerPath(id string) string { return workerPrefix + "/" + id }

// AFPath returns the path of the ID of an af sign-in after the trust domain, af/ID, for
// a record that has no trust domain. It doesn't check the ID.
func AFPath(id string) string { return afPrefix + "/" + id }

// newID refuses an ID that isn't one part of a path.
func newID(domain TrustDomain, kind Kind, part string) (ID, error) {
	if domain.zero() || spiffeid.ValidatePathSegment(part) != nil {
		return ID{}, ErrID
	}

	return ID{domain: domain, kind: kind, part: part}, nil
}

// Kind returns what the ID names, or 0 for the zero value.
func (i ID) Kind() Kind { return i.kind }

// TrustDomain returns the deployment of the ID.
func (i ID) TrustDomain() TrustDomain { return i.domain }

// Part returns the ID in the server's records, or the service of an audience. The
// server's ID has none.
func (i ID) Part() string { return i.part }

// String returns the ID as spiffe://DOMAIN/PATH, or "" for the zero value.
func (i ID) String() string { return i.domain.domain.IDString() + i.path() }

// URL returns the ID as a certificate has it. It's empty for the zero value.
func (i ID) URL() *url.URL {
	uri := i.domain.URL()
	uri.Path = i.path()

	return uri
}

func (i ID) path() string {
	switch i.kind {
	case KindServer:
		return serverPath
	case KindWorker:
		return "/" + WorkerPath(i.part)
	case KindWorkload:
		return "/" + workloadPrefix + "/" + i.part
	case KindWorkerToken:
		return "/" + workerTokenPrefix + "/" + i.part
	case KindAF:
		return "/" + AFPath(i.part)
	case KindAFToken:
		return "/" + afTokenPrefix + "/" + i.part
	case KindAudience:
		return "/" + servicePrefix + "/" + i.part
	default:
		return ""
	}
}
