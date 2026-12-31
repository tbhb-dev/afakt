// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"crypto/x509"
	"errors"
	"strconv"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

// request is a certificate request for ECDSA with P-256. Its key signs nothing else, so
// each issue can use it.
const request = `-----BEGIN CERTIFICATE REQUEST-----
MIG6MGICAQAwADBZMBMGByqGSM49AgEGCCqGSM49AwEHA0IABPxqEhOcPRH5si95
DRVjJlhDY0LPgGOJFGXxxSrP9tK+ygE9aPUeXpRuJbIyvZ9lxH3rD5PgoUWUbueC
oo34HxagADAKBggqhkjOPQQDAgNIADBFAiBlJ1VkYxovrxfbxjpleGxPshXOI3Ke
ktUK746YawOKhQIhAPXWAIhbwxaSJz+3TFKl6ionHNvJZ8UJtuVLNlDVX4YA
-----END CERTIFICATE REQUEST-----
`

// issued is a certificate that the model has, and whether the list should have it.
type issued struct {
	certificate *x509.Certificate
	worker      string
	listed      bool
}

// model is one sequence on one server: its clock, and what the list should have.
type model struct {
	t         testing.TB
	checked   world
	now       time.Time
	issuer    *app.Issuer
	authority string
	workers   []string
	issued    []issued
}

func (m *model) start(draw *rapid.T) {
	m.issuer = m.checked.issuer(m.checked.first, &m.now)

	err := m.issuer.Start(m.t.Context())
	if err != nil {
		draw.Fatal(err)
	}
}

func (m *model) worker(draw *rapid.T) string {
	return rapid.SampledFrom(m.workers).Draw(draw, "worker")
}

func (m *model) issue(draw *rapid.T) {
	worker := m.worker(draw)

	certificate, err := m.issuer.WorkerCertificate(
		m.t.Context(), worker, secrets.NewBytes([]byte(request)),
	)
	if err != nil || certificate == nil {
		draw.Fatal(err)

		return // For the nil analyzer.
	}

	for index, one := range m.issued {
		m.issued[index].listed = one.listed && !one.certificate.NotAfter.Before(m.now)
	}

	m.issued = append(m.issued, issued{certificate, worker, true})
}

func (m *model) forget(draw *rapid.T) {
	worker := m.worker(draw)

	err := m.issuer.ForgetWorkerCertificates(m.t.Context(), worker)
	if err != nil {
		draw.Fatal(err)
	}

	for index, one := range m.issued {
		m.issued[index].listed = one.listed && one.worker != worker
	}
}

func (m *model) wait(draw *rapid.T) {
	const most = 90 // Minutes, more than a certificate lasts.

	m.now = m.now.Add(time.Duration(rapid.IntRange(1, most).Draw(draw, "minutes")) * time.Minute)
}

func (m *model) restart(draw *rapid.T) {
	m.start(draw)

	if authorityOf(m.t, m.issuer) != m.authority {
		draw.Fatal("a restart changed the authority")
	}
}

func (m *model) check(draw *rapid.T) {
	for _, one := range m.issued {
		err := m.issuer.CheckWorkerCertificate(m.t.Context(), one.worker, one.certificate)
		unknown := errors.Is(err, identity.ErrCertificateUnknown)

		if err != nil && !unknown || unknown == one.listed {
			draw.Fatalf("listed %v, and the check says %v", one.listed, err)
		}
	}
}

// Issuing, forgetting, restarting and time, in any order, leave on the list each
// certificate that nobody forgot and that hadn't ended at the last issue.
func checkModel(t *testing.T, checked world) {
	t.Helper()

	run := 0

	rapid.Check(t, func(draw *rapid.T) {
		run++
		number := strconv.Itoa(run)
		sequence := &model{
			t: t, checked: checked, now: noon(), issuer: nil, authority: "",
			workers: []string{"a" + number, "b" + number}, issued: nil,
		}
		sequence.start(draw)
		sequence.authority = authorityOf(t, sequence.issuer)

		draw.Repeat(map[string]func(*rapid.T){
			"issue": sequence.issue, "forget": sequence.forget, "wait": sequence.wait,
			"restart": sequence.restart, "": sequence.check,
		})
	})
}
