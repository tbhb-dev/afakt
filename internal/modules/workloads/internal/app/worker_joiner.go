// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// What a caller of [Joiner.Join] tells apart. A string that's wrong is
// [joinstring.ErrInvalid], a name that another worker has is
// [workloads.ErrNameInUse], and a removed worker is [workloads.ErrRemoved].
var (
	// ErrHasServer comes as a [*HasServerError].
	ErrHasServer = errors.New("the worker has a server already")
	// ErrWrongServer means that the server at the address isn't the one of the
	// join string. It got no byte of a request.
	ErrWrongServer = errors.New("the server isn't the one of the join string")
	// ErrTokenUsed comes as a [*TokenUsedError].
	ErrTokenUsed      = errors.New("another worker has used the join token")
	ErrTokenEnded     = errors.New("the join token has ended, or the server refuses it")
	ErrKeyUnavailable = errors.New("the worker can't use its lasting key")
	ErrServerAway     = errors.New("the server is away")
	// ErrClock comes as a [*ClockError].
	ErrClock = errors.New("the server and this computer don't agree on the time")
	// ErrNotKept means that the server has the worker, and the worker's file
	// couldn't be written. The same string works again.
	ErrNotKept = errors.New(
		"the worker couldn't write down its server: join again with the same string",
	)
	ErrWorkerName = errors.New("a worker's name starts with a small letter and has at most " +
		"63 small letters, digits and hyphens")
	// ErrNoServer means that the worker has no server.
	ErrNoServer = errors.New("the worker has no server")
)

// What a [Link] says of a request, besides the errors above.
var (
	// ErrAnswerLost means that a request may have arrived, and no answer did.
	ErrAnswerLost = errors.New("the server's answer didn't arrive")
	// ErrAskAgain means that the server couldn't answer for now.
	ErrAskAgain = errors.New("the server has no answer for now")
	// ErrCertificateRefused means that the server takes the connection's
	// certificate no longer.
	ErrCertificateRefused = errors.New("the server refused the worker's certificate")
	// ErrStatementRefused means that the server refused a signed statement, and
	// ErrStatementExpired that it had ended by the server's clock.
	ErrStatementRefused = errors.New("the server refused the worker's statement")
	ErrStatementExpired = errors.New("the worker's statement has ended by the server's clock")
)

// HasServerError names the server that the worker has.
type HasServerError struct{ Address, TrustDomain string }

func (e *HasServerError) Error() string {
	return fmt.Sprintf("%s: %s at %s", ErrHasServer, e.TrustDomain, e.Address)
}

// Unwrap makes the error an [ErrHasServer].
func (e *HasServerError) Unwrap() error { return ErrHasServer }

// TokenUsedError names the token that another worker has used, which may mean
// that a stranger was first.
type TokenUsedError struct{ TokenID string }

func (e *TokenUsedError) Error() string {
	return fmt.Sprintf("%s: the worker token %s", ErrTokenUsed, e.TokenID)
}

// Unwrap makes the error an [ErrTokenUsed].
func (e *TokenUsedError) Unwrap() error { return ErrTokenUsed }

// ClockError has this computer's time, which a person can compare with another.
// Nothing sets the clock.
type ClockError struct {
	Now   time.Time
	cause error
}

func (e *ClockError) Error() string {
	return fmt.Sprintf("%s. This computer's clock says %s: %s",
		ErrClock, e.Now.UTC().Format(time.RFC3339), e.cause)
}

// Unwrap makes the error an [ErrClock] and its cause.
func (e *ClockError) Unwrap() []error { return []error{ErrClock, e.cause} }

// timed adds this computer's time to an error that a wrong clock can cause.
func timed(err error, now time.Time) error {
	switch {
	case errors.Is(err, ErrClock) || errors.Is(err, ErrStatementExpired):
		return &ClockError{Now: now, cause: err}
	case errors.Is(err, ErrStatementRefused):
		return fmt.Errorf("%w. This computer's clock says %s", err, now.UTC().Format(time.RFC3339))
	default:
		return err
	}
}

// ServerRecord is what a worker keeps of its server, none of which is secret.
type ServerRecord struct {
	Address, TrustDomain string
	TrustBundle          jsontext.Value
	WorkerID             string
}

// Records is the worker's file.
type Records interface {
	// Read fails with [ErrNoServer] without a server.
	Read() (ServerRecord, error)
	Write(server ServerRecord) error
	SetTrustBundle(bundle jsontext.Value) error
	// Remove forgets the server, and succeeds without one.
	Remove() error
}

// LastingKey is the key that proves a worker after a restart.
type LastingKey interface {
	// Key returns the stored key, or makes one and stores it.
	Key(ctx context.Context) (spiffe.Key, error)
	Statement(ctx context.Context, subject spiffe.ID, request spiffe.Secret, now time.Time) (
		spiffe.Secret, error)
	Delete(ctx context.Context) error
}

// Applicant is what a worker says about itself at a join.
type Applicant struct {
	Name, Version, OS, Architecture, Hypervisor string
}

// JoinMessage is the request of a join.
type JoinMessage struct {
	Applicant

	Token, Statement, CertificateRequest spiffe.Secret
	LastingKey                           string // The public half, in PEM.
}

// Issued is what the server gives for a join and for a renewal. Only a join's
// has the worker's ID.
type Issued struct {
	WorkerID    string
	Certificate string // In PEM, the worker's first.
	TrustBundle jsontext.Value
}

// Link is the worker API over connections that all show one certificate, or
// none. They check the server before they send anything.
type Link interface {
	Join(ctx context.Context, message JoinMessage) (Issued, error)
	// Renew has a zero statement when the link's certificate is the proof.
	Renew(ctx context.Context, request, statement spiffe.Secret) (Issued, error)
	// Whoami returns the ID of the worker of the link's certificate.
	Whoami(ctx context.Context) (string, error)
	// Do sends any request of the worker API.
	Do(request *http.Request) (*http.Response, error)
	// Close closes the connections without a request. Open requests finish.
	Close()
}

// Membership is what a worker joins its server with, and stays one of its
// workers with.
type Membership struct {
	Records Records
	Key     LastingKey
	// NewRequest makes the key of one certificate and its certificate request.
	NewRequest func() (spiffe.Key, spiffe.Secret, error)
	Connect    func(address string, config *tls.Config) (Link, error)
	// Now is the wall clock, and Random returns a number from 0 up to 1.
	Now    func() time.Time
	Random func() float64
}

// now drops the monotonic reading, which stands still while a computer sleeps.
func (m Membership) now() time.Time { return m.Now().Round(0) }

// backoff is the wait after the failure of this number in a row: a second, then
// twice as long each time up to a minute, each less a random part of a quarter.
func (m Membership) backoff(failures int) time.Duration {
	const (
		quarter   = 4
		doublings = 6 // 64 seconds, which the minute cuts.
	)

	wait := min(time.Second<<min(failures-1, doublings), time.Minute)

	return wait - time.Duration(m.Random()*float64(wait/quarter))
}

// The life of a join token, and the difference of clocks on top.
const joinWindow = 5*time.Minute + time.Minute

// Joiner joins a worker to a server, and makes it forget one.
type Joiner struct {
	member Membership
	mu     sync.Mutex
}

// NewJoiner returns a joiner. One worker has one.
func NewJoiner(member Membership) *Joiner {
	return &Joiner{member: member, mu: sync.Mutex{}}
}

// Joined is the server that a worker has joined.
type Joined struct {
	WorkerID, Address, TrustDomain string
	// Missing says why the server didn't confirm the worker with its new
	// certificate. The worker has joined all the same.
	Missing error
}

// invitation is a join string that has been read.
type invitation struct {
	address, domain string
	token           spiffe.Secret
	tokenID         spiffe.ID
	bundle          spiffe.Bundle
	bundleText      jsontext.Value
}

func readInvitation(pasted workloads.CredentialToken) (invitation, error) {
	var none invitation

	text, err := joinstring.Parse(workloads.WorkerJoinPrefix, pasted.Reveal())
	if err != nil {
		return none, err
	}

	read := invitation{
		address: text.Address, domain: text.TrustDomain,
		token:   text.JoinToken,
		tokenID: spiffe.ID{}, bundle: spiffe.Bundle{}, bundleText: text.TrustBundle,
	}

	domain, err := spiffe.ParseTrustDomain(text.TrustDomain)
	if err == nil {
		read.bundle, err = spiffe.ParseBundle(domain, text.TrustBundle)
	}

	if err == nil {
		read.tokenID, err = spiffe.ReadJoinToken(read.token, domain)
	}

	if err != nil {
		return none, fmt.Errorf("%w: %w", joinstring.ErrInvalid, err)
	}

	return read, nil
}

// Join joins the server of the pasted string. It sends nothing before it has the
// lasting key, and the token only to the server of the string. Without an answer,
// it sends the same join again until the token has ended. After a failure, the
// same string gets the same worker.
func (j *Joiner) Join(
	ctx context.Context, pasted workloads.CredentialToken, who Applicant,
) (Joined, error) {
	j.mu.Lock()
	defer j.mu.Unlock()

	var none Joined

	server, err := j.member.Records.Read()

	switch {
	case err == nil:
		return none, &HasServerError{Address: server.Address, TrustDomain: server.TrustDomain}
	case !errors.Is(err, ErrNoServer):
		return none, err
	}

	invited, err := readInvitation(pasted)
	if err != nil {
		return none, err
	}

	if !workloads.ValidWorkerName(who.Name) {
		return none, ErrWorkerName
	}

	message := JoinMessage{
		Applicant: who, Token: invited.token, Statement: spiffe.Secret{},
		CertificateRequest: spiffe.Secret{}, LastingKey: "",
	}

	message.LastingKey, err = j.publicKey(ctx)
	if err != nil {
		return none, err
	}

	key, request, err := j.member.NewRequest()
	if err != nil {
		return none, err
	}

	message.CertificateRequest = request

	issued, err := j.send(ctx, invited, message)
	if err != nil {
		return none, err
	}

	return j.keep(ctx, invited, issued, key)
}

// Leave makes the worker forget its server, and its lasting key too if the
// caller says so. It asks the server nothing. The caller ends the session.
func (j *Joiner) Leave(ctx context.Context, forgetKey bool) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	err := j.member.Records.Remove()
	if err != nil || !forgetKey {
		return err
	}

	err = j.member.Key.Delete(ctx)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeyUnavailable, err)
	}

	return nil
}

// publicKey returns the public half of the lasting key, which is stored by then.
func (j *Joiner) publicKey(ctx context.Context) (string, error) {
	var der []byte

	key, err := j.member.Key.Key(ctx)
	if err == nil {
		// A key that can't sign has no public half, which x509 refuses.
		var public crypto.PublicKey

		if private, signs := key.Reveal().(crypto.Signer); signs {
			public = private.Public()
		}

		der, err = x509.MarshalPKIXPublicKey(public)
	}

	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrKeyUnavailable, err)
	}

	block := new(pem.Block)
	block.Type, block.Bytes = "PUBLIC KEY", der

	return string(pem.EncodeToMemory(block)), nil
}

// send sends the join until there's an answer that counts, or the token has
// ended. A server that's away at the first try got nothing, so that ends it.
func (j *Joiner) send(
	ctx context.Context, invited invitation, message JoinMessage,
) (Issued, error) {
	var none Issued

	// Without a certificate, and with the bundle of the string.
	link, err := j.member.Connect(invited.address,
		spiffe.ClientConfig(func() spiffe.Bundle { return invited.bundle }, nil))
	if err != nil {
		return none, fmt.Errorf("%w: %w", joinstring.ErrInvalid, err)
	}

	defer link.Close()

	ends, arrived := j.member.now().Add(joinWindow), false

	// Not retry.Retry, which tries again only after a fault that has a page, and
	// a lost answer to a join has none. The token's end limits the tries.
	for try := 1; ; try++ {
		issued, err := j.try(ctx, link, invited, message)
		arrived = arrived || errors.Is(err, ErrAnswerLost) || errors.Is(err, ErrAskAgain)

		if err == nil || ctx.Err() != nil || !again(err, arrived) {
			return issued, j.explain(ctx, invited, err)
		}

		err = j.pause(ctx, try, ends, err)
		if err != nil {
			return none, err
		}
	}
}

// try signs a statement and sends the join once.
func (j *Joiner) try(
	ctx context.Context, link Link, invited invitation, message JoinMessage,
) (Issued, error) {
	var err error

	message.Statement, err = j.member.Key.Statement(
		ctx, invited.tokenID, message.CertificateRequest, j.member.now(),
	)
	if err != nil {
		return Issued{}, fmt.Errorf("%w: %w", ErrKeyUnavailable, err)
	}

	return link.Join(ctx, message)
}

// again says whether another try of a join can end differently.
func again(err error, arrived bool) bool {
	return errors.Is(err, ErrAnswerLost) || errors.Is(err, ErrAskAgain) ||
		errors.Is(err, ErrServerAway) && arrived
}

// explain adds to a join's last error what a person needs to act on it.
func (j *Joiner) explain(ctx context.Context, invited invitation, err error) error {
	switch {
	case err == nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%w: %w", ctx.Err(), err)
	case errors.Is(err, ErrTokenUsed):
		return &TokenUsedError{TokenID: invited.tokenID.Part()}
	default:
		return timed(err, j.member.now())
	}
}

// pause waits for the next try of a join, unless the token has ended by then.
func (j *Joiner) pause(ctx context.Context, failures int, ends time.Time, last error) error {
	wait := j.member.backoff(failures)
	if !j.member.now().Add(wait).Before(ends) {
		return fmt.Errorf("%w: %w", ErrTokenEnded, last)
	}

	select {
	case <-ctx.Done():
		return fmt.Errorf("%w: %w", ctx.Err(), last)
	case <-time.After(wait):
		return nil
	}
}

// keep writes down the server, and then has it confirm the worker.
func (j *Joiner) keep(
	ctx context.Context, invited invitation, issued Issued, key spiffe.Key,
) (Joined, error) {
	var none Joined

	worker, err := spiffe.WorkerID(invited.bundle.TrustDomain(), issued.WorkerID)
	if err != nil {
		return none, fmt.Errorf("read the worker's ID in the server's answer: %w", err)
	}

	bundle, text := newerBundle(invited.bundle, invited.bundleText, issued.TrustBundle)

	certificate, err := workerCertificate(issued.Certificate, worker, key)
	if err != nil {
		return none, err
	}

	err = j.member.Records.Write(ServerRecord{
		Address: invited.address, TrustDomain: invited.domain,
		TrustBundle: text, WorkerID: worker.Part(),
	})
	if err != nil {
		// The file may have the server all the same, when only its folder wasn't
		// synced. Then the same string would find a server and do nothing.
		_ = j.member.Records.Remove()

		return none, fmt.Errorf("%w: %w", ErrNotKept, err)
	}

	joined := Joined{
		WorkerID:    worker.Part(),
		Address:     invited.address,
		TrustDomain: invited.domain,
		Missing:     nil,
	}
	joined.Missing = j.confirm(ctx, invited.address, bundle, certificate, worker)

	return joined, nil
}

// confirm asks the server over a new connection who the certificate is.
func (j *Joiner) confirm(
	ctx context.Context, address string, bundle spiffe.Bundle,
	certificate *tls.Certificate, worker spiffe.ID,
) error {
	link, err := j.member.Connect(address, spiffe.ClientConfig(
		func() spiffe.Bundle { return bundle }, shows(certificate),
	))
	if err != nil {
		return err
	}

	defer link.Close()

	id, err := link.Whoami(ctx)

	switch {
	case err != nil:
		return fmt.Errorf("the server didn't confirm the worker: %w", timed(err, j.member.now()))
	case id != worker.Part():
		return fmt.Errorf("%w than %s", errOtherWorker, worker.Part())
	default:
		return nil
	}
}

func shows(certificate *tls.Certificate) spiffe.CertificateSource {
	return func() (*tls.Certificate, error) { return certificate, nil }
}

// newerBundle returns the server's bundle, unless it's older than the present
// one or can't be read.
func newerBundle(
	present spiffe.Bundle, text, answered jsontext.Value,
) (spiffe.Bundle, jsontext.Value) {
	next, err := spiffe.ParseBundle(present.TrustDomain(), answered)
	if err != nil || next.Sequence() < present.Sequence() {
		return present, text
	}

	return next, answered
}

// workerCertificate reads the certificate of the server's answer, which has to
// name this worker and to have the key of the request.
func workerCertificate(chain string, worker spiffe.ID, key spiffe.Key) (*tls.Certificate, error) {
	certificate := new(tls.Certificate)

	for block, rest := pem.Decode([]byte(chain)); block != nil; block, rest = pem.Decode(rest) {
		certificate.Certificate = append(certificate.Certificate, block.Bytes)
	}

	private, signs := key.Reveal().(crypto.Signer)
	if len(certificate.Certificate) == 0 || !signs {
		return nil, errNotOurs
	}

	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotOurs, err)
	}

	public, equals := private.Public().(interface {
		Equal(other crypto.PublicKey) bool
	})
	if !equals || !public.Equal(leaf.PublicKey) ||
		len(leaf.URIs) != 1 || leaf.URIs[0].String() != worker.String() {
		return nil, errNotOurs
	}

	certificate.PrivateKey, certificate.Leaf = private, leaf

	return certificate, nil
}

var (
	errNotOurs     = errors.New("the certificate in the server's answer isn't this worker's")
	errOtherWorker = errors.New("the server confirmed another worker")
)
