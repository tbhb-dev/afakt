// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const redactedToken = "[secret]"

// ImageToken is a token that reads afakt's private image. Formatting, logging,
// and encoding one never show it.
type ImageToken struct {
	// A function, because fmt prints what a pointer or a slice field holds.
	reveal func() []byte
}

// NewImageToken holds a copy of value.
func NewImageToken(value []byte) ImageToken {
	kept := slices.Clone(value)

	return ImageToken{reveal: func() []byte { return slices.Clone(kept) }}
}

// Reveal returns a copy of the token.
func (t ImageToken) Reveal() []byte {
	if t.reveal == nil {
		return nil
	}

	return t.reveal()
}

// Format covers every verb of fmt.
func (ImageToken) Format(state fmt.State, _ rune) { _, _ = io.WriteString(state, redactedToken) }

// String implements fmt.Stringer.
func (ImageToken) String() string { return redactedToken }

// MarshalText covers encoding/json and other text encodings.
func (ImageToken) MarshalText() ([]byte, error) { return []byte(redactedToken), nil }

// LogValue implements slog.LogValuer.
func (ImageToken) LogValue() slog.Value { return slog.StringValue(redactedToken) }

// Secrets is what workloads ask of the module of secrets.
type Secrets interface {
	// GrantImagePull grants one pull of afakt's private image with the project's
	// packages token, with an audit entry before it returns. It fails with
	// [workloads.ErrNoImageToken] without a token that can read the image.
	GrantImagePull(ctx context.Context, projectID string) (ImageToken, error)
}

// Cache is the folder with the images that every workload on this computer shares.
type Cache interface {
	// Use keeps its cleanup away from dir until the caller calls release.
	Use(ctx context.Context, dir string) (release func(), err error)
	// Clean removes what's over the cache's size limit, unless somebody uses the cache.
	Clean(dir string) error
}

// Images downloads afakt's private image.
type Images interface {
	// Fetch puts the image that reference names, a tag or a digest, for the CPU type arch into
	// the folder cache, after it has checked who signed it. It returns the signed digest that
	// the reference stands for, and the image's files. watch gets what says how many bytes are
	// there.
	Fetch(
		ctx context.Context, token ImageToken, cache, reference, arch string,
		watch func(done func() int64),
	) (workloads.SignedImage, error)
	// Open opens a file of an image in the folder cache. part is a checked digest.
	Open(cache, part string) (io.ReadSeekCloser, error)
	// Processors asks the registry for which CPU types the image with digest has a linux
	// build, without its layers. It fails with [workloads.ErrImageUnreachable] without an
	// answer before the end of ctx.
	Processors(ctx context.Context, token ImageToken, cache, digest string) ([]string, error)
	// Cached returns the CPU types for which the folder cache has the whole image with digest.
	Cached(ctx context.Context, cache, digest string) []string
}

// Pull downloads afakt's private image with a project's packages token.
type Pull struct {
	Cache  Cache
	Images Images
	// Unsupported says why this computer can't run local workloads, which need the image.
	Unsupported error
}

// staleAfter is how long the result of a pull waits for somebody to ask for it. A later one
// pulls again, so that the signature that counts is a fresh one.
const staleAfter = 30 * time.Second

// lookupLimit is how long a new workload waits for the registry. It's below the time that
// the server gives a request, which is 5 seconds.
const lookupLimit = 4 * time.Second

// SignedImages pulls afakt's private image, and gives out the files of the images whose
// signature it has checked. It keeps that list in memory only.
type SignedImages struct {
	pull           Pull
	secrets        Secrets
	log            *slog.Logger
	project, cache string

	closed chan struct{} // Every pull ends once it's closed.
	end    func()        // Closes it.
	work   sync.WaitGroup

	mu sync.Mutex
	// parts has the files of an image, by the digest that the signature covers.
	parts map[string]map[string]bool
	pulls map[pullKey]*pulling
}

// pullKey names one pull: a digest for one CPU type.
type pullKey struct{ digest, arch string }

// pulling is one pull in the background. image, err and finished are set before done closes.
type pulling struct {
	done     chan struct{}
	progress atomic.Pointer[func() int64]

	image    workloads.SignedImage
	err      error
	finished time.Time
}

func (p *pulling) there() int64 {
	if count := p.progress.Load(); count != nil {
		return (*count)()
	}

	return 0
}

// Signed returns what pulls into the folder cache, or nil if this server can't pull.
func (p Pull) Signed(secrets Secrets, log *slog.Logger, project, cache string) *SignedImages {
	if p.Unsupported != nil || cache == "" {
		return nil
	}

	closed := make(chan struct{})

	return &SignedImages{
		pull: p, secrets: secrets, log: log, project: project, cache: cache,
		closed: closed, end: sync.OnceFunc(func() { close(closed) }), work: sync.WaitGroup{},
		mu: sync.Mutex{}, parts: map[string]map[string]bool{}, pulls: map[pullKey]*pulling{},
	}
}

// Poll starts the pull of the image with digest for the CPU type arch, unless one runs, and
// waits for it for at most hold. Callers that ask for the same one share it. It goes on after
// ctx ends, and ends with [SignedImages.Close]. A failed pull gives its error to the next
// caller that asks, and the one after that starts another.
func (s *SignedImages) Poll(
	ctx context.Context, digest, arch string, hold time.Duration,
) (workloads.ImagePull, error) {
	key := pullKey{digest, arch}

	current, err := s.join(ctx, key)
	if err != nil {
		return workloads.ImagePull{}, err
	}

	wait := time.NewTimer(hold)
	defer wait.Stop()

	select {
	case <-ctx.Done():
		return workloads.ImagePull{}, errors.Join(ctx.Err())
	case <-s.closed:
		return workloads.ImagePull{}, errors.Join(context.Canceled)
	case <-wait.C:
		return workloads.ImagePull{Done: false, Progress: current.there(), Files: nil}, nil
	case <-current.done:
	}

	s.mu.Lock()
	if s.pulls[key] == current {
		delete(s.pulls, key)
	}
	s.mu.Unlock()

	if current.err != nil {
		return workloads.ImagePull{}, current.err
	}

	return workloads.ImagePull{
		Done:     true,
		Progress: current.there(),
		Files:    current.image.Parts,
	}, nil
}

func (p *pulling) stale() bool {
	select {
	case <-p.done:
		return time.Since(p.finished) > staleAfter
	default:
		return false
	}
}

// Close ends every pull, and waits for them.
func (s *SignedImages) Close() {
	s.mu.Lock()
	s.end()
	s.mu.Unlock()

	s.work.Wait()
}

// Fetch puts the image that reference names, a tag or a digest, for the CPU type arch into the
// cache, and returns the signed digest with the image's files. Each call takes a grant of its
// own, with an audit entry before the download. After the end of ctx, a failure is that end.
//
// An image without a good signature leaves the list, if reference is its digest. A refused tag
// removes nothing, because a failed pull returns no digest. An image also stays if the refusal
// comes while an older pull of its digest still cleans up. An instance is refused in both cases
// anyway, because each one pulls again.
func (s *SignedImages) Fetch(
	ctx context.Context, reference, arch string, watch func(done func() int64),
) (workloads.SignedImage, error) {
	var none workloads.SignedImage

	token, err := s.secrets.GrantImagePull(ctx, s.project)
	if err != nil {
		return none, errors.Join(err)
	}

	image, err := s.download(ctx, token, reference, arch, watch)
	// Before the end of ctx can take the refusal's place.
	if errors.Is(err, workloads.ErrImageUnsigned) {
		s.mu.Lock()
		delete(s.parts, reference)
		s.mu.Unlock()
	}

	if err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}

		return none, errors.Join(err)
	}

	// Outside the lock, because a cleanup can take long. Nothing else cleans the cache of a
	// server that never starts a workload of its own.
	err = s.pull.Cache.Clean(s.cache)
	if err != nil {
		s.log.WarnContext(ctx, "image cache not cleaned", "reason", err)
	}

	s.mu.Lock()
	if s.parts[image.Digest] == nil {
		s.parts[image.Digest] = map[string]bool{}
	}

	for _, part := range image.Parts {
		s.parts[image.Digest][part.Digest] = true
	}
	s.mu.Unlock()

	return image, nil
}

// Check says whether a new workload can start from the image with digest on a worker with
// one of processors, and without any worker it only checks the image. It takes a grant, with
// an audit entry, asks the registry, and downloads no layer. It fails with a
// [workloads.ImageError] or a [workloads.ProcessorError]. A registry that doesn't answer in
// time fails it only if the cache doesn't have the image for such a worker. After the end of
// ctx, a failure is that end.
func (s *SignedImages) Check(ctx context.Context, digest string, processors []string) error {
	limited, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()

	var has []string

	token, err := s.secrets.GrantImagePull(limited, s.project)
	if err == nil {
		has, err = s.pull.Images.Processors(limited, token, s.cache, digest)
	}

	switch {
	case ctx.Err() != nil:
		return errors.Join(ctx.Err())
	case errors.Is(err, workloads.ErrImageUnreachable):
		cached := s.pull.Images.Cached(ctx, s.cache, digest)
		if len(cached) > 0 && runsOn(cached, processors) {
			return nil
		}

		return errors.Join(err)
	case err != nil:
		return errors.Join(err)
	case !runsOn(has, processors):
		return &workloads.ProcessorError{Image: has, Workers: processors}
	default:
		return nil
	}
}

// runsOn says whether an image for the CPU types image can run on a worker with one of
// processors. Without a worker, nothing says that it can't.
func runsOn(image, processors []string) bool {
	return len(processors) == 0 || slices.ContainsFunc(processors, func(processor string) bool {
		return slices.Contains(image, processor)
	})
}

// Open opens a file of the image with the digest image, if a pull has listed it. Any other
// file is as unknown as one that the cache doesn't have.
func (s *SignedImages) Open(image, part string) (io.ReadSeekCloser, error) {
	if !s.listed(image, part) {
		return nil, &workloads.ImageError{Kind: workloads.ErrImageNotFound, Reason: ""}
	}

	file, err := s.pull.Images.Open(s.cache, part)

	return file, errors.Join(err)
}

func (s *SignedImages) listed(image, part string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.parts[image][part]
}

// join returns the pull of key, and starts one if there's none to join. A new one has the
// values of ctx, and not its end.
func (s *SignedImages) join(ctx context.Context, key pullKey) (*pulling, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Under the lock, so that nothing starts after Close has begun to wait.
	select {
	case <-s.closed:
		return nil, errors.Join(context.Canceled)
	default:
	}

	// The result of a pull that nobody came back for goes now.
	maps.DeleteFunc(s.pulls, func(_ pullKey, old *pulling) bool { return old.stale() })

	if current := s.pulls[key]; current != nil {
		return current, nil
	}

	current := new(pulling)
	current.done = make(chan struct{})
	s.pulls[key] = current

	s.run(ctx, key, current)

	return current, nil
}

// run pulls in the background, until the pull has ended or [SignedImages.Close] ends it.
func (s *SignedImages) run(ctx context.Context, key pullKey, current *pulling) {
	own, cancel := context.WithCancel(context.WithoutCancel(ctx))

	s.work.Go(func() {
		select {
		case <-s.closed:
			cancel()
		case <-current.done:
		}
	})
	s.work.Go(func() {
		defer cancel()
		defer close(current.done)

		current.image, current.err = s.Fetch(own, key.digest, key.arch, func(done func() int64) {
			current.progress.Store(&done)
		})
		current.finished = time.Now()

		if current.err != nil {
			// The error has only fixed words.
			s.log.WarnContext(own, "private image not pulled", "image", key.digest,
				"reason", current.err)
		}
	})
}

// download fetches the image while the cache's cleanup stays away.
func (s *SignedImages) download(
	ctx context.Context, token ImageToken, reference, arch string,
	watch func(done func() int64),
) (workloads.SignedImage, error) {
	var none workloads.SignedImage

	release, err := s.pull.Cache.Use(ctx, s.cache)
	if err != nil {
		return none, errors.Join(err)
	}
	defer release()

	image, err := s.pull.Images.Fetch(ctx, token, s.cache, reference, arch, watch)

	return image, errors.Join(err)
}
