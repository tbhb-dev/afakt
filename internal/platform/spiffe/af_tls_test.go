// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto/tls"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

func afAPI(tb testing.TB, dep deployment, handler http.HandlerFunc) *server {
	tb.Helper()

	return serve(tb,
		spiffe.AFAPIConfig(dep.Trust(tb), spiffetest.Source(dep.Server(tb))), handler)
}

func afHandler(dep deployment, now func() time.Time) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		caller, err := spiffe.AFAtRequest(request.TLS, dep.Domain, now())
		if err != nil {
			http.Error(writer, err.Error(), http.StatusForbidden)

			return
		}

		writer.Header().Set(workerHeader, caller.String())
	}
}

func TestAFAPITakesAFOrNobody(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	checkTakesCallerOrNobody(t, dep, afAPI(t, dep, afHandler(dep, time.Now)),
		dep.AF(t, afA), dep.af.String())
}

func TestAFAPIRefusesCertificates(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	signInToken, err := spiffe.AFTokenID(dep.Domain, afA)
	must(t, err)

	wrong := wrongCertificates(t, dep)
	wrong["an af of another authority"] = spiffetest.NewAuthority(t, prodDomain).AF(t, afA)
	wrong["af with two URIs"] = dep.Issue(t,
		[]string{dep.af.String(), spiffe.ServerID(dep.Domain).String()})
	wrong["af that may sign"] = dep.Issue(t, []string{dep.af.String()}, spiffetest.MaySign)
	wrong["an af sign-in token's ID"] = dep.Issue(t, []string{signInToken.String()})
	wrong[nameServer] = dep.Server(t)
	wrong[nameWorker] = dep.Worker(t, workerA)
	wrong["worker with af's ID"] = dep.Worker(t, afA)
	wrong["a longer path below af"] = dep.Issue(t, []string{dep.af.String() + "/a"})
	wrong["an ended af"] = dep.Issue(t, []string{dep.af.String()},
		spiffetest.Ends(time.Now().Add(-time.Minute)))

	// The check that has to refuse each certificate.
	checks := map[string]spiffe.Check{
		"the server of another authority":  spiffe.CheckCertificate,
		"a worker of another authority":    spiffe.CheckCertificate,
		"the server of another deployment": spiffe.CheckCertificate,
		"server with two URIs":             spiffe.CheckCertificate,
		"worker with two URIs":             spiffe.CheckCertificate,
		"server that may sign":             spiffe.CheckCertificate,
		"worker that may sign":             spiffe.CheckCertificate,
		"a longer path below server":       spiffe.CheckSubject,
		"a longer path below worker":       spiffe.CheckSubject,
		nameNoURI:                          spiffe.CheckCertificate,
		"an ordinary certificate":          spiffe.CheckCertificate,
		nameWorkload:                       spiffe.CheckSubject,
		"an ended one":                     spiffe.CheckCertificate,
		"an af of another authority":       spiffe.CheckCertificate,
		"af with two URIs":                 spiffe.CheckCertificate,
		"af that may sign":                 spiffe.CheckCertificate,
		"an af sign-in token's ID":         spiffe.CheckSubject,
		nameServer:                         spiffe.CheckSubject,
		nameWorker:                         spiffe.CheckSubject,
		"worker with af's ID":              spiffe.CheckSubject,
		"a longer path below af":           spiffe.CheckSubject,
		"an ended af":                      spiffe.CheckCertificate,
	}

	for name, certificate := range wrong {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			served := afAPI(t, dep,
				func(http.ResponseWriter, *http.Request) { t.Error("the request got through") })
			config := spiffe.ClientConfig(dep.Trust(t), spiffetest.Source(certificate))

			_, err := get(t, client(t, config), served.url)
			if err == nil {
				t.Fatal("the server answered")
			}

			refusedWith(t, served, checks[name])
		})
	}
}

func TestAFOpenConnectionEnds(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	checkOpenConnectionEnds(t, dep, dep.af.String(), afAPI, afHandler)
}

func TestAFAtRequest(t *testing.T) {
	t.Parallel()

	dep := newDeployment(t)
	afCert := dep.AF(t, afA)

	got, err := spiffe.AFAtRequest(connection(afCert), dep.Domain, afCert.Leaf.NotAfter)
	if err != nil || got != dep.af {
		t.Errorf("got %s, %v", got, err)
	}

	foreign := spiffetest.NewAuthority(t, otherDomain).AF(t, afA)
	ended := afCert.Leaf.NotAfter.Add(time.Second)

	var nobody spiffe.ID

	for name, row := range map[string]struct {
		state *tls.ConnectionState
		at    time.Time
		want  spiffe.Check
	}{
		"no connection":       {nil, time.Now(), spiffe.CheckNoCertificate},
		"no certificate":      {new(tls.ConnectionState), time.Now(), spiffe.CheckNoCertificate},
		"ended":               {connection(afCert), ended, spiffe.CheckExpiry},
		"worker with same ID": {connection(dep.Worker(t, afA)), time.Now(), spiffe.CheckSubject},
		nameWorkload:          {connection(dep.Workload(t, workloadA)), time.Now(), spiffe.CheckSubject},
		nameServer:            {connection(dep.Server(t)), time.Now(), spiffe.CheckSubject},
		nameNoURI:             {connection(dep.Issue(t, nil)), time.Now(), spiffe.CheckCertificate},
		"another deployment":  {connection(foreign), time.Now(), spiffe.CheckSubject},
	} {
		got, err := spiffe.AFAtRequest(row.state, dep.Domain, row.at)
		refused(t, err, row.want)

		if got != nobody {
			t.Errorf("%s: got %s", name, got)
		}
	}
}
