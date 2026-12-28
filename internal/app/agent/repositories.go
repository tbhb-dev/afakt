// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// ErrNoRepository is for a launch that has no repository, or none anymore.
var ErrNoRepository = errors.New("the launch has no repository")

// repositoryLimit is how long a worker can ask for a repository: the hour in which a
// launch can start, and some time for the start itself.
const repositoryLimit = time.Hour + 2*time.Minute

// Git reads the repositories on this computer.
type Git interface {
	// Check says why the repository in folder can't give the commit.
	Check(ctx context.Context, folder, commit string) error
	// Bundle makes a bundle of the commit. The caller closes it.
	Bundle(ctx context.Context, folder, commit string) (workload.BundleInfo, io.ReadCloser, error)
}

// Repositories has the repositories of the launches that a worker hasn't started yet.
// Each one goes out once.
type Repositories struct {
	git     Git
	mutex   sync.Mutex
	waiting map[string]*waiting // By the launch's ID.
}

type waiting struct {
	folder, commit string
	end            *time.Timer
}

// NewRepositories returns an empty list whose repositories git reads.
func NewRepositories(git Git) *Repositories {
	return &Repositories{git: git, mutex: sync.Mutex{}, waiting: map[string]*waiting{}}
}

// Bundle makes the bundle of a launch. The first call takes the repository off the
// list, whatever comes of it. So two callers never get the same one.
func (r *Repositories) Bundle(
	ctx context.Context, launchID string,
) (workload.BundleInfo, io.ReadCloser, error) {
	found := r.take(launchID)
	if found == nil {
		return workload.BundleInfo{}, nil, ErrNoRepository
	}

	return r.git.Bundle(ctx, found.folder, found.commit)
}

// add lets the worker of a new launch get a commit of the repository in folder.
func (r *Repositories) add(launchID, folder, commit string) {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	r.waiting[launchID] = &waiting{
		folder: folder, commit: commit,
		end: time.AfterFunc(repositoryLimit, func() { r.take(launchID) }),
	}
}

func (r *Repositories) take(launchID string) *waiting {
	r.mutex.Lock()
	defer r.mutex.Unlock()

	found := r.waiting[launchID]
	if found != nil {
		found.end.Stop()
		delete(r.waiting, launchID)
	}

	return found
}
